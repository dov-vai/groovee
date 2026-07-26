package audio

import (
	"github.com/dov-vai/govee-sync/internal/govee"
	"github.com/dov-vai/govee-sync/internal/palette"
)

// BassBounce is an audio effect (a ledsync.Source): each bar fills from the
// bottom up in proportion to the current bass level, so it jumps on bass hits
// and falls back smoothly. The fill's colors come from Theme, so the look is
// swappable (defaults to palette.VU, green→red).
//
// It's a plain Source, so it drops into the same pipeline as screen sync and
// can be swapped for or combined with other effects later.
type BassBounce struct {
	Meter Meter
	Theme palette.Palette // nil → palette.VU
}

func (b *BassBounce) Render(dst []govee.RGB, layout govee.Layout) {
	theme := b.Theme
	if theme == nil {
		theme = palette.VU
	}

	level := b.Meter.Bass()
	for _, bar := range layout.Bars {
		fill := level * float64(bar.Count) // fractional number of lit segments
		full := int(fill)
		frac := fill - float64(full) // partial brightness of the boundary segment

		for i := range bar.Count {
			idx := bar.Start + i
			// Position within the bar picks the theme color.
			var t float64
			if bar.Count > 1 {
				t = float64(i) / float64(bar.Count-1)
			}
			color := theme.Color(t)

			switch {
			case i < full:
				dst[idx] = color
			case i == full:
				dst[idx] = scale(color, frac) // anti-aliased top edge
			default:
				dst[idx] = govee.RGB{}
			}
		}
	}
}

// scale multiplies a color's brightness by f in [0,1].
func scale(c govee.RGB, f float64) govee.RGB {
	return govee.RGB{
		R: uint8(float64(c.R) * f),
		G: uint8(float64(c.G) * f),
		B: uint8(float64(c.B) * f),
	}
}
