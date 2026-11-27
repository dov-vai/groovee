package app

import (
	"encoding/base64"
	"fmt"

	"github.com/dov-vai/groovee/internal/config"
	"github.com/dov-vai/groovee/internal/govee"
)

// The device modes: effects the device plays by itself once told to.

// playDevice sends cfg's device effect.
func playDevice(cfg config.Config, c *govee.LANController) error {
	switch cfg.Mode {
	case "scene":
		param, err := base64.StdEncoding.DecodeString(cfg.Scene.Param)
		if err != nil {
			return err
		}
		return c.SetScene(cfg.Scene.Code, param)
	case "music":
		e, err := musicEffect(cfg)
		if err != nil {
			return err
		}
		return c.SetMusic(e)
	}
	return fmt.Errorf("mode %q isn't a device effect", cfg.Mode)
}

// musicEffect builds the music effect cfg asks for on its device.
func musicEffect(cfg config.Config) (govee.MusicEffect, error) {
	m := cfg.Music
	var preset *govee.MusicPreset
	for _, p := range govee.FeaturesFor(cfg.Device.Model).MusicPresets {
		if p.Name == m.Preset {
			preset = &p
			break
		}
	}
	if preset == nil {
		return govee.MusicEffect{}, fmt.Errorf("%s has no music mode %q", cfg.Device.Model, m.Preset)
	}
	e := govee.MusicEffect{Preset: *preset, Sensitivity: m.Sensitivity, Soft: m.Soft}
	for _, s := range m.Colors {
		if c, ok := govee.ParseHex(s); ok {
			e.Colors = append(e.Colors, c)
		}
	}
	if m.FixedColor && !preset.ColorList {
		e.Fixed = pieceColors(cfg, m.PieceColors)
	}
	return e, nil
}

// pieceColors gives each piece that can be addressed on its own (a PowerBit)
// its color from colors, in piece order (a missing one is red), merging pieces
// that share a color into one mask.
func pieceColors(cfg config.Config, colors []string) []govee.PieceColor {
	var out []govee.PieceColor
	for i, p := range govee.PiecesFor(cfg.Device.Model, nil) {
		if p.PowerBit == 0 {
			continue
		}
		c := govee.RGB{R: 0xff}
		if i < len(colors) {
			if parsed, ok := govee.ParseHex(colors[i]); ok {
				c = parsed
			}
		}
		merged := false
		for j := range out {
			if out[j].Color == c {
				out[j].Mask |= p.PowerBit
				merged = true
			}
		}
		if !merged {
			out = append(out, govee.PieceColor{Mask: p.PowerBit, Color: c})
		}
	}
	return out
}
