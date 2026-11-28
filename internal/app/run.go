// Package app turns a device's config into a running sync pipeline. It is the
// one place that maps configuration to concrete effects, capture sources, and
// themes, so both the daemon and the CLI can share identical behavior.
package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/dov-vai/groovee/internal/albumart"
	"github.com/dov-vai/groovee/internal/audio"
	"github.com/dov-vai/groovee/internal/capture"
	"github.com/dov-vai/groovee/internal/config"
	"github.com/dov-vai/groovee/internal/govee"
	"github.com/dov-vai/groovee/internal/ledsync"
	"github.com/dov-vai/groovee/internal/palette"
	"github.com/dov-vai/groovee/internal/screen"
)

// Captures lends out the screen cast and audio recording that every device's
// pipeline shares. *capture.Hub is one.
type Captures interface {
	Screen(ctx context.Context, fps int) (*capture.ScreenLease, error)
	Audio(ctx context.Context) (*capture.AudioLease, error)
}

// Pipeline is the sync pipeline for one device. Run streams it; Apply takes a
// changed config into it, retuning the running stream in place where it can, so
// adjusting a slider doesn't cost a restart — which for video means reopening
// the screen cast, a visible pause.
type Pipeline struct {
	caps Captures

	mu  sync.Mutex
	cfg config.DeviceConfig // the latest config adopted; what Run builds from
	// retune asks the running stream to catch up with cfg, or is nil while
	// nothing is streaming (not started yet, between retries, or a mode with no
	// stream).
	retune func()
	// send delivers any update to the running stream (nil when not streaming),
	// waiting for room rather than dropping it, unlike retune.
	send func(ledsync.Update) bool
}

// New prepares the pipeline for dev, borrowing its captures from caps. Nothing
// runs until Run.
func New(dev config.DeviceConfig, caps Captures) *Pipeline {
	return &Pipeline{cfg: dev, caps: caps}
}

// Apply takes next into the pipeline, reporting false when only a restart can
// apply it; the pipeline is then left as it was. Otherwise next is adopted —
// the next Run builds from it — and a running stream is retuned to match
// between frames. Safe to call from any goroutine, running or not.
func (p *Pipeline) Apply(next config.DeviceConfig) bool {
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
func (p *Pipeline) config() config.DeviceConfig {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.cfg
}

// Run builds the pipeline from its config and streams it until ctx is
// cancelled, then tears everything down, giving back the captures it borrowed. Returns nil on a clean cancel. It may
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
	case "scene", "music", "color", "diy":
		return runDevice(ctx, cfg, c)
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
func newController(dev config.DeviceConfig, layout govee.Layout) (*govee.LANController, error) {
	return govee.NewLANController(
		govee.Device{IP: dev.IP, Model: dev.Model},
		govee.WithListenPort(0), govee.WithLayout(layout),
	)
}

func (p *Pipeline) runVideo(ctx context.Context, cfg config.DeviceConfig, c govee.SyncTarget, pieces []screen.PlacedPiece) error {
	v := cfg.Video

	// The capture is shared with the other devices and runs at least at this
	// rate, which is why a change to it restarts.
	lease, err := p.caps.Screen(ctx, v.FPS)
	if err != nil {
		return err
	}
	defer lease.Release()

	src := &screen.EdgeSource{Cap: lease, EdgeSettings: edgeSettings(v, pieces)}
	tune := func(st *ledsync.State, next config.DeviceConfig) {
		layout, pieces := Arrange(next)
		st.Layout = layout
		src.Configure(edgeSettings(next.Video, pieces))
	}
	return p.streamWhile(ctx, lease.Done(), errScreenEnded, c, src, ledsync.Options{FPS: v.FPS, DeltaThreshold: 4}, tune)
}

// The shared capture died under a running pipeline. Returned as a failure so
// the daemon retries, which takes a fresh lease and with it a fresh capture.
var (
	errScreenEnded    = errors.New("the screen capture ended")
	errRecordingEnded = errors.New("the audio recording ended")
)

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

func (p *Pipeline) runAudio(ctx context.Context, cfg config.DeviceConfig, c govee.SyncTarget) error {
	a := cfg.Audio

	// Every audio effect reads the same bass meter, so analyze the shared
	// recording once and let the effect choose how to render it.
	lease, err := p.caps.Audio(ctx)
	if err != nil {
		return err
	}
	defer lease.Release()
	meter := audio.Analyze(lease.Chunks(), tuning(a.BassBounce))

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
	src, err := newEffect(a.Effect, meter, theme)
	if err != nil {
		return err
	}
	cur := a // what the effect and theme were built from
	tune := func(st *ledsync.State, next config.DeviceConfig) {
		n := next.Audio
		meter.Tune(tuning(n.BassBounce))
		st.FPS = n.FPS
		st.Layout, _ = Arrange(next)

		// A new theme means a new palette; either that or a new effect means a
		// fresh effect drawing with it.
		themeChanged := !reflect.DeepEqual(n.BassBounce.Theme, cur.BassBounce.Theme)
		if themeChanged {
			theme = setTheme(n.BassBounce.Theme)
		}
		if themeChanged || n.Effect != cur.Effect {
			if src, err := newEffect(n.Effect, meter, theme); err == nil {
				st.Source = src
			} else {
				log.Printf("audio: keeping the current effect: %v", err)
			}
		}
		cur = n
	}
	return p.streamWhile(ctx, meter.Done(), errRecordingEnded, c, src, ledsync.Options{FPS: a.FPS, DeltaThreshold: 2}, tune)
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

// runDevice starts one of the device's own effects (a scene, music) once and
// then holds: the device plays it on its own, so there's nothing to stream.
// Restarting (a config save, an unlock, a resume) sends it again.
func runDevice(ctx context.Context, cfg config.DeviceConfig, c *govee.LANController) error {
	if err := playDevice(cfg, c); err != nil {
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
func (p *Pipeline) stream(ctx context.Context, c govee.SyncTarget, src ledsync.Source, opts ledsync.Options, tune func(*ledsync.State, config.DeviceConfig)) error {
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

// streamWhile is stream for as long as the capture it reads lasts: when ended
// closes first, the stream stops and it returns lost.
func (p *Pipeline) streamWhile(ctx context.Context, ended <-chan struct{}, lost error, c govee.SyncTarget, src ledsync.Source, opts ledsync.Options, tune func(*ledsync.State, config.DeviceConfig)) error {
	sctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	go func() {
		select {
		case <-ended:
			cancel(lost)
		case <-sctx.Done():
		}
	}()
	err := p.stream(sctx, c, src, opts, tune)
	if ctx.Err() == nil && errors.Is(context.Cause(sctx), lost) {
		return lost
	}
	return err
}

// buildTheme resolves a theme config to a palette. A custom gradient wins over a
// preset; unknown or empty presets fall back to VU. ctx bounds any live palette
// (album art) that runs a background watcher for the effect's lifetime.
func buildTheme(ctx context.Context, t config.Theme) palette.Palette {
	if len(t.Gradient) > 0 {
		stops := make([]govee.RGB, 0, len(t.Gradient))
		for _, hex := range t.Gradient {
			if c, ok := govee.ParseHex(hex); ok {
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
