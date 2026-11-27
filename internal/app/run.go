// Package app turns a config.Config into a running sync pipeline. It is the one
// place that maps configuration to concrete devices, effects, capture sources,
// and themes, so both the daemon and the CLI can share identical behavior.
package app

import (
	"context"
	"encoding/base64"
	"fmt"
	"log"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/dov-vai/groovee/internal/albumart"
	"github.com/dov-vai/groovee/internal/audio"
	"github.com/dov-vai/groovee/internal/config"
	"github.com/dov-vai/groovee/internal/govee"
	"github.com/dov-vai/groovee/internal/ledsync"
	"github.com/dov-vai/groovee/internal/palette"
	"github.com/dov-vai/groovee/internal/screen"
)

// Hooks lets the caller observe state the pipeline discovers at runtime. All
// fields are optional; a nil hook is simply not called.
type Hooks struct {
	// OnRestoreToken reports the portal restore token issued when video mode
	// opens its screen-cast session. The daemon persists it to the config so the
	// next start skips the picker. It fires once per session start, on the
	// pipeline's goroutine, and may report the same token as last time.
	OnRestoreToken func(token string)
}

// Pipeline is the sync pipeline for one config. Run streams it; Apply takes a
// changed config into it, retuning the running stream in place where it can, so
// adjusting a slider doesn't cost a restart — which for video means reopening
// the screen cast, a visible pause.
type Pipeline struct {
	hooks Hooks

	mu  sync.Mutex
	cfg config.Config // the latest config adopted; what Run builds from
	// retune asks the running stream to catch up with cfg, or is nil while
	// nothing is streaming (not started yet, between retries, or a mode with no
	// stream).
	retune func()
	// send delivers any update to the running stream (nil when not streaming),
	// waiting for room rather than dropping it, unlike retune.
	send func(ledsync.Update) bool
}

// New prepares the pipeline for cfg. Nothing runs until Run.
func New(cfg config.Config, hooks Hooks) *Pipeline {
	return &Pipeline{cfg: cfg, hooks: hooks}
}

// Apply takes next into the pipeline, reporting false when only a restart can
// apply it; the pipeline is then left as it was. Otherwise next is adopted —
// the next Run builds from it — and a running stream is retuned to match
// between frames. Safe to call from any goroutine, running or not.
func (p *Pipeline) Apply(next config.Config) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	c := classify(p.cfg, next)
	if c == restart {
		return false
	}
	p.cfg = next
	if c == live && p.retune != nil {
		p.retune()
	}
	return true
}

// Blink flashes segments in the running stream without stopping it, reporting
// false when nothing is streaming (a scene, off, or between retries), in which
// case the caller blinks the device directly.
func (p *Pipeline) Blink(segments []int) bool {
	p.mu.Lock()
	send := p.send
	p.mu.Unlock()
	return send != nil && send(ledsync.Blink(segments))
}

// config returns the latest config adopted.
func (p *Pipeline) config() config.Config {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.cfg
}

// Run builds the pipeline from its config and streams it until ctx is
// cancelled, then tears everything down. Returns nil on a clean cancel. It may
// be called again after it returns, as the daemon does to retry a failure.
//
// For "off" it holds without touching the device until cancelled, so the daemon
// can treat every mode (including off) as a cancellable runner.
func (p *Pipeline) Run(ctx context.Context) error {
	cfg := p.config()
	if cfg.Mode == "off" {
		<-ctx.Done()
		return nil
	}

	layout, pieces := Arrange(cfg)
	c, err := newController(cfg, layout)
	if err != nil {
		return err
	}
	defer c.Close()

	switch cfg.Mode {
	case "video":
		return p.runVideo(ctx, cfg, c, pieces)
	case "audio":
		return p.runAudio(ctx, cfg, c)
	case "scene":
		return runScene(ctx, cfg, c)
	default:
		return fmt.Errorf("unknown mode %q", cfg.Mode)
	}
}

// newController builds a LAN controller for the daemon's sync loop. It binds an
// ephemeral local port instead of :4002 because syncing only sends frames (it
// never reads status), so the daemon doesn't need to own :4002 — leaving it free
// for the GUI to run discovery while a sync is active.
//
// It always drives the arranged layout (see Arrange), so reversed pieces reach
// audio effects as well as video.
func newController(cfg config.Config, layout govee.Layout) (*govee.LANController, error) {
	return govee.NewLANController(
		govee.Device{IP: cfg.Device.IP, Model: cfg.Device.Model},
		govee.WithListenPort(0), govee.WithLayout(layout),
	)
}

func (p *Pipeline) runVideo(ctx context.Context, cfg config.Config, c govee.SyncTarget, pieces []screen.PlacedPiece) error {
	v := cfg.Video

	sess, err := screen.Open(v.RestoreToken)
	if err != nil {
		return err
	}
	defer sess.Close()

	// Keep the token the portal just issued (it reissues one per start), so a
	// later restart restores this monitor instead of prompting: here, for a
	// retry, and via the hook in the config file.
	if sess.RestoreToken != "" {
		p.mu.Lock()
		p.cfg.Video.RestoreToken = sess.RestoreToken
		p.mu.Unlock()
		if p.hooks.OnRestoreToken != nil {
			p.hooks.OnRestoreToken(sess.RestoreToken)
		}
	}

	// The capture's rate is fixed here, which is why a change to it restarts.
	cap, err := screen.NewCapturer(sess.FD, sess.NodeID, v.FPS)
	if err != nil {
		return err
	}
	defer cap.Close()

	src := &screen.EdgeSource{Cap: cap, EdgeSettings: edgeSettings(v, pieces)}
	tune := func(st *ledsync.State, next config.Config) {
		layout, pieces := Arrange(next)
		st.Layout = layout
		src.Configure(edgeSettings(next.Video, pieces))
	}
	return p.stream(ctx, c, src, ledsync.Options{FPS: v.FPS, DeltaThreshold: 4}, tune)
}

func edgeSettings(v config.Video, pieces []screen.PlacedPiece) screen.EdgeSettings {
	return screen.EdgeSettings{
		EdgeFrac:     v.EdgeFrac,
		Smoothing:    v.Smoothing,
		FadeOut:      v.FadeOut,
		Saturation:   v.Saturation,
		GammaCorrect: v.GammaCorrect,
		Pieces:       pieces,
	}
}

func (p *Pipeline) runAudio(ctx context.Context, cfg config.Config, c govee.SyncTarget) error {
	a := cfg.Audio

	// Every audio effect reads the same bass meter, so open capture once and let
	// the effect choose how to render it. The source it records is fixed here,
	// which is why a change to it restarts.
	cap, err := audio.Open(audio.Options{Source: a.Source, Tuning: tuning(a.BassBounce)})
	if err != nil {
		return err
	}
	defer cap.Close()

	// The album theme watches the media player in the background, so each
	// palette gets a context of its own, ended when it's replaced or the stream
	// stops.
	stopTheme := func() {}
	defer func() { stopTheme() }()
	setTheme := func(t config.Theme) palette.Palette {
		stopTheme()
		var tctx context.Context
		tctx, stopTheme = context.WithCancel(ctx)
		return buildTheme(tctx, t)
	}

	theme := setTheme(a.BassBounce.Theme)
	src, err := newEffect(a.Effect, cap, theme)
	if err != nil {
		return err
	}
	cur := a // what the effect and theme were built from
	tune := func(st *ledsync.State, next config.Config) {
		n := next.Audio
		cap.Tune(tuning(n.BassBounce))
		st.FPS = n.FPS
		st.Layout, _ = Arrange(next)

		// A new theme means a new palette; either that or a new effect means a
		// fresh effect drawing with it.
		themeChanged := !reflect.DeepEqual(n.BassBounce.Theme, cur.BassBounce.Theme)
		if themeChanged {
			theme = setTheme(n.BassBounce.Theme)
		}
		if themeChanged || n.Effect != cur.Effect {
			if src, err := newEffect(n.Effect, cap, theme); err == nil {
				st.Source = src
			} else {
				log.Printf("audio: keeping the current effect: %v", err)
			}
		}
		cur = n
	}
	return p.stream(ctx, c, src, ledsync.Options{FPS: a.FPS, DeltaThreshold: 2}, tune)
}

// newEffect builds the named audio effect, drawing from meter in theme's colors.
func newEffect(name string, meter audio.BandMeter, theme palette.Palette) (ledsync.Source, error) {
	switch name {
	case "bassBounce":
		return &audio.BassBounce{Meter: meter, Theme: theme}, nil
	case "gravity":
		return &audio.Gravity{Meter: meter, Theme: theme}, nil
	case "scroll":
		return &audio.Scroll{Meter: meter, Theme: theme}, nil
	case "bandSplit":
		return &audio.BandSplit{Meter: meter, Theme: theme}, nil
	default:
		return nil, fmt.Errorf("unknown audio effect %q", name)
	}
}

// tuning is the bass analysis described by the audio settings.
func tuning(bb config.BassBounce) audio.Tuning {
	return audio.Tuning{
		BassCutoffHz: bb.BassCutoffHz,
		Attack:       bb.Attack,
		Release:      bb.Release,
		Gain:         bb.Gain,
		Contrast:     bb.Contrast,
	}
}

// runScene starts the device's built-in scene once and then holds: the device
// plays it on its own, so there's nothing to stream. Restarting (a config save,
// an unlock, a resume) sends it again.
func runScene(ctx context.Context, cfg config.Config, c *govee.LANController) error {
	param, err := base64.StdEncoding.DecodeString(cfg.Scene.Param)
	if err != nil {
		return err
	}
	if err := c.SetScene(cfg.Scene.Code, param); err != nil {
		return err
	}
	<-ctx.Done()
	return nil
}

// stream runs ledsync until ctx is cancelled, treating cancellation as success.
// While it runs, a change Apply adopts reaches tune on the render goroutine,
// between frames, with the latest config; tune brings the stream's State and
// whatever its Source reads in line with it, so it must cope with being handed
// a config that changes nothing.
func (p *Pipeline) stream(ctx context.Context, c govee.SyncTarget, src ledsync.Source, opts ledsync.Options, tune func(*ledsync.State, config.Config)) error {
	// One pending update is enough however many changes pile up, since it reads
	// the config when it runs rather than when it was sent.
	updates := make(chan ledsync.Update, 1)
	update := func(st *ledsync.State) { tune(st, p.config()) }
	opts.Updates = updates

	p.mu.Lock()
	p.retune = func() {
		select {
		case updates <- update:
		default: // one is already pending
		}
	}
	p.send = func(u ledsync.Update) bool {
		select {
		case updates <- u:
			return true
		case <-ctx.Done():
			return false
		case <-time.After(time.Second): // the render loop takes one per frame
			return false
		}
	}
	// Catch up with anything adopted while the stream was being built (say,
	// while the screen-share picker was open).
	p.retune()
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		p.retune, p.send = nil, nil
		p.mu.Unlock()
	}()

	if err := ledsync.Run(ctx, c, src, opts); err != nil && err != context.Canceled {
		return err
	}
	return nil
}

// buildTheme resolves a theme config to a palette. A custom gradient wins over a
// preset; unknown or empty presets fall back to VU. ctx bounds any live palette
// (album art) that runs a background watcher for the effect's lifetime.
func buildTheme(ctx context.Context, t config.Theme) palette.Palette {
	if len(t.Gradient) > 0 {
		stops := make([]govee.RGB, 0, len(t.Gradient))
		for _, hex := range t.Gradient {
			if c, ok := parseHex(hex); ok {
				stops = append(stops, c)
			}
		}
		if len(stops) > 0 {
			return palette.Gradient{Stops: stops}
		}
	}
	switch strings.ToLower(strings.TrimSpace(t.Preset)) {
	case "fire":
		return palette.Fire
	case "ocean":
		return palette.Ocean
	case "rainbow":
		return palette.Rainbow
	case "groovee":
		return palette.Groovee
	case "nebula":
		return palette.Nebula
	case "dusk":
		return palette.Dusk
	case "vapor":
		return palette.Vapor
	case "gem":
		return palette.Gem
	case "white":
		return palette.White
	case "album":
		return albumart.New(ctx)
	default: // "vu" and anything unrecognized
		return palette.VU
	}
}

// parseHex parses "#rrggbb" or "rrggbb" into an RGB color.
func parseHex(s string) (govee.RGB, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 {
		return govee.RGB{}, false
	}
	var v [3]uint8
	for i := 0; i < 3; i++ {
		hi, ok1 := hexNibble(s[i*2])
		lo, ok2 := hexNibble(s[i*2+1])
		if !ok1 || !ok2 {
			return govee.RGB{}, false
		}
		v[i] = hi<<4 | lo
	}
	return govee.RGB{R: v[0], G: v[1], B: v[2]}, true
}

func hexNibble(b byte) (uint8, bool) {
	switch {
	case b >= '0' && b <= '9':
		return b - '0', true
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10, true
	case b >= 'A' && b <= 'F':
		return b - 'A' + 10, true
	}
	return 0, false
}
