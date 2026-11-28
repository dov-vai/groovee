package app

import (
	"encoding/base64"
	"fmt"
	"slices"

	"github.com/dov-vai/groovee/internal/config"
	"github.com/dov-vai/groovee/internal/govee"
)

// The device modes: effects the device plays by itself once told to.

// PlayDevice sends dev's device effect once, straight to the device, without a
// daemon.
func PlayDevice(dev config.DeviceConfig) error {
	layout, _ := Arrange(dev)
	c, err := newController(dev, layout)
	if err != nil {
		return err
	}
	defer c.Close()
	return playDevice(dev, c)
}

// playDevice sends cfg's device effect.
func playDevice(cfg config.DeviceConfig, c *govee.LANController) error {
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
	case "diy":
		e, err := diyEffect(cfg)
		if err != nil {
			return err
		}
		return c.SetDIY(e)
	case "color":
		n, segs, err := colorEffect(cfg)
		if err != nil {
			return err
		}
		if n > 0 {
			return c.SetSegmentColors(n, segs)
		}
		// One color for the whole device, through the LAN API every model
		// takes. Streaming would cover it, so that ends first.
		if err := c.EndStream(); err != nil {
			return err
		}
		if s := segs[0]; s.Kelvin > 0 {
			return c.SetColorTemperature(s.Kelvin)
		} else {
			return c.SetColor(s.Color)
		}
	}
	return fmt.Errorf("mode %q isn't a device effect", cfg.Mode)
}

// musicEffect builds the music effect cfg asks for on its device.
func musicEffect(cfg config.DeviceConfig) (govee.MusicEffect, error) {
	m := cfg.Music
	var preset *govee.MusicPreset
	for _, p := range govee.FeaturesFor(cfg.Model).MusicPresets {
		if p.Name == m.Preset {
			preset = &p
			break
		}
	}
	if preset == nil {
		return govee.MusicEffect{}, fmt.Errorf("%s has no music mode %q", cfg.Model, m.Preset)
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
func pieceColors(cfg config.DeviceConfig, colors []string) []govee.PieceColor {
	var out []govee.PieceColor
	for i, p := range govee.PiecesFor(cfg.Model, nil) {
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

// colorEffect is the static color cfg asks for: n segments to color (0 = the
// model only takes one color for the whole device) and their colors, one entry
// for all of them or one each.
func colorEffect(cfg config.DeviceConfig) (n int, segs []govee.SegmentColor, err error) {
	n = govee.FeaturesFor(cfg.Model).SegmentColors
	entries := cfg.Color.Segments
	if len(entries) != 1 && len(entries) != n {
		return 0, nil, fmt.Errorf("%s takes 1 color or %d, not %d", cfg.Model, n, len(entries))
	}
	for _, e := range entries {
		c, _ := govee.ParseHex(e.Color)
		segs = append(segs, govee.SegmentColor{Color: c, Kelvin: e.Kelvin, Brightness: e.Brightness})
	}
	return n, segs, nil
}

// diyEffect builds the DIY effect cfg asks for on its device.
func diyEffect(cfg config.DeviceConfig) (govee.DIYEffect, error) {
	f := govee.FeaturesFor(cfg.Model)
	known := f.DIYStyles
	if len(cfg.DIY.Effects) > 1 && !f.DIY.Combos {
		return govee.DIYEffect{}, fmt.Errorf("%s plays one DIY style at a time", cfg.Model)
	}
	e := govee.DIYEffect{Format: f.DIY, Speed: cfg.DIY.Speed}
	for _, name := range cfg.DIY.Effects {
		i := slices.IndexFunc(known, func(s govee.DIYStyle) bool { return s.Name == name })
		if i < 0 {
			return govee.DIYEffect{}, fmt.Errorf("%s has no DIY style %q", cfg.Model, name)
		}
		e.Styles = append(e.Styles, known[i])
	}
	for _, s := range cfg.DIY.Colors {
		if c, ok := govee.ParseHex(s); ok {
			e.Colors = append(e.Colors, c)
		}
	}
	return e, nil
}
