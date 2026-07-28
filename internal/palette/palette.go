// Package palette defines swappable color themes for effects. An effect asks a
// Palette for the color at a normalized position instead of hardcoding hues, so
// the look (a "theme") can be chosen or configured independently of the effect.
package palette

import (
	"github.com/dov-vai/groovee/internal/govee"
	"github.com/dov-vai/groovee/internal/mathx"
)

// Palette maps a position t in [0,1] to a color. For a VU-style effect t is the
// height along a bar; other effects may map t to level, frequency, etc.
type Palette interface {
	Color(t float64) govee.RGB
}

// HueRange is an HSV hue ramp from From to To (full saturation and value).
type HueRange struct{ From, To float64 }

func (h HueRange) Color(t float64) govee.RGB {
	return govee.HSV(h.From + (h.To-h.From)*clamp01(t))
}

// Solid is one color regardless of position.
type Solid struct{ C govee.RGB }

func (s Solid) Color(float64) govee.RGB { return s.C }

// Gradient interpolates linearly between color stops spread evenly over [0,1].
type Gradient struct{ Stops []govee.RGB }

func (g Gradient) Color(t float64) govee.RGB {
	n := len(g.Stops)
	switch {
	case n == 0:
		return govee.RGB{}
	case n == 1:
		return g.Stops[0]
	}
	x := clamp01(t) * float64(n-1)
	i := int(x)
	if i >= n-1 {
		return g.Stops[n-1]
	}
	return lerp(g.Stops[i], g.Stops[i+1], x-float64(i))
}

// Preset themes. VU is the default green→red meter ramp. The HueRange presets
// sweep a hue band up the bar; the Gradient presets blend richer multi-color
// stops. White is a plain white pulse whose brightness comes from the effect's
// level, not the palette.
var (
	VU      = HueRange{From: 1.0 / 3, To: 0}   // green → red
	Fire    = HueRange{From: 0, To: 1.0 / 6}   // red → yellow
	Ocean   = HueRange{From: 0.5, To: 2.0 / 3} // cyan → blue
	Rainbow = HueRange{From: 0, To: 1}         // full spectrum

	Groovee = Gradient{Stops: rgb(0x3ebeff, 0xfc32d6, 0xeeaa23)} // blue → magenta → gold

	Nebula = Gradient{Stops: rgb(0x10b981, 0x22d3ee, 0x8b5cf6, 0xf472b6)} // emerald → cyan → violet → rose
	Dusk   = Gradient{Stops: rgb(0x7e2268, 0xec4899, 0xf97316, 0xfde047)} // magenta → pink → orange → gold
	Vapor  = Gradient{Stops: rgb(0xec4899, 0x22d3ee, 0xa855f7, 0xf97316)} // pink → cyan → violet → orange
	Gem    = Gradient{Stops: rgb(0x059669, 0x2563eb, 0x9333ea, 0xe11d48)} // emerald → sapphire → amethyst → ruby

	White = Solid{C: govee.RGB{R: 255, G: 255, B: 255}}
)

// rgb builds a stop list from packed 0xRRGGBB hex values.
func rgb(hexes ...uint32) []govee.RGB {
	out := make([]govee.RGB, len(hexes))
	for i, h := range hexes {
		out[i] = govee.RGB{R: uint8(h >> 16), G: uint8(h >> 8), B: uint8(h)}
	}
	return out
}

func clamp01(t float64) float64 { return mathx.Clamp(t, 0, 1) }

func lerp(a, b govee.RGB, f float64) govee.RGB {
	mix := func(x, y uint8) uint8 {
		return uint8(float64(x) + (float64(y)-float64(x))*f)
	}
	return govee.RGB{R: mix(a.R, b.R), G: mix(a.G, b.G), B: mix(a.B, b.B)}
}
