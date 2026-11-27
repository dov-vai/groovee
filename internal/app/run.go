// Package app turns a config.Config into a running sync pipeline. It is the one
// place that maps configuration to concrete devices, effects, capture sources,
// and themes, so both the daemon and the CLI can share identical behavior.
package app

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"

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

// Run builds the pipeline described by cfg and streams it until ctx is
// cancelled, then tears everything down. Returns nil on a clean cancel.
//
// For "off" it holds without touching the device until cancelled, so the daemon
// can treat every mode (including off) as a cancellable runner.
func Run(ctx context.Context, cfg config.Config, hooks Hooks) error {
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
		return runVideo(ctx, cfg, c, pieces, hooks)
	case "audio":
		return runAudio(ctx, cfg, c)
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

func runVideo(ctx context.Context, cfg config.Config, c govee.SyncTarget, pieces []screen.PlacedPiece, hooks Hooks) error {
	v := cfg.Video

	sess, err := screen.Open(v.RestoreToken)
	if err != nil {
		return err
	}
	defer sess.Close()

	// Persist the token the portal just issued (it reissues one per start), so a
	// later restart restores this monitor instead of prompting.
	if hooks.OnRestoreToken != nil && sess.RestoreToken != "" {
		hooks.OnRestoreToken(sess.RestoreToken)
	}

	cap, err := screen.NewCapturer(sess.FD, sess.NodeID, v.FPS)
	if err != nil {
		return err
	}
	defer cap.Close()

	src := &screen.EdgeSource{
		Cap:          cap,
		EdgeFrac:     v.EdgeFrac,
		Smoothing:    v.Smoothing,
		FadeOut:      v.FadeOut,
		Saturation:   v.Saturation,
		GammaCorrect: v.GammaCorrect,
		Pieces:       pieces,
	}
	return stream(ctx, c, src, ledsync.Options{FPS: v.FPS, DeltaThreshold: 4})
}

func runAudio(ctx context.Context, cfg config.Config, c govee.SyncTarget) error {
	a := cfg.Audio
	bb := a.BassBounce // shared bass-analysis tuning + theme

	// Every audio effect reads the same bass meter, so open capture once and let
	// the effect choose how to render it.
	cap, err := audio.Open(audio.Options{
		Source: a.Source,
		Tuning: audio.Tuning{
			BassCutoffHz: bb.BassCutoffHz,
			Attack:       bb.Attack,
			Release:      bb.Release,
			Gain:         bb.Gain,
			Contrast:     bb.Contrast,
		},
	})
	if err != nil {
		return err
	}
	defer cap.Close()

	theme := buildTheme(ctx, bb.Theme)
	var src ledsync.Source
	switch a.Effect {
	case "bassBounce":
		src = &audio.BassBounce{Meter: cap, Theme: theme}
	case "gravity":
		src = &audio.Gravity{Meter: cap, Theme: theme}
	case "scroll":
		src = &audio.Scroll{Meter: cap, Theme: theme}
	case "bandSplit":
		src = &audio.BandSplit{Meter: cap, Theme: theme}
	default:
		return fmt.Errorf("unknown audio effect %q", a.Effect)
	}
	return stream(ctx, c, src, ledsync.Options{FPS: a.FPS, DeltaThreshold: 2})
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
func stream(ctx context.Context, c govee.SyncTarget, src ledsync.Source, opts ledsync.Options) error {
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
