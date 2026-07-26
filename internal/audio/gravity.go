package audio

import (
	"math"

	"github.com/dov-vai/govee-sync/internal/govee"
	"github.com/dov-vai/govee-sync/internal/palette"
)

// Gravity is a faithful port of WLED's Gravimeter (by Andrew Tuline). Each bar
// fills from the bottom with the bass level; the fill is a loudness-blended,
// perlin-shimmered wash of the theme's palette, and a peak marker floats one
// segment above the fill, snapping up to every hit then descending at a constant
// rate. The whole frame fades a quarter of the way to black each render, so the
// fill and the falling peak leave trailing comets.
//
// Correspondence to WLED mode_gravcenter_base(mode 2):
//   - fade_out(249)                      → trailKeep = 0.75
//   - gravity = 8 - speed/32 (speed 128) → framesPerDrop = 4
//   - topLED = tempsamp on a rise, else topLED-- every `gravity` frames
//   - fill color = color_from_palette(perlin8(...)) blended over black by volume
//   - peak color = color_from_palette(strip.now)  → theme color, cycling in time
type Gravity struct {
	Meter Meter
	Theme palette.Palette // nil → palette.VU

	frame   []govee.RGB // persistent buffer, faded each frame for trails
	tops    []int       // per-bar peak segment (WLED topLED); grows with the layout
	counter int         // frame counter: drives the descent and the shimmer/peak drift
}

const (
	// framesPerDrop is WLED's gravity (8 - speed/32) at the default speed 128.
	framesPerDrop = 4
	// trailKeep is WLED fade_out(249): each frame fades a quarter toward black.
	trailKeep = 0.75

	// Shimmer tuning for the perlin fill: how fast the noise varies along the bar
	// and drifts over time. Not from WLED's exact inoise8 scale, tuned by feel.
	shimmerSpread = 0.30
	shimmerDrift  = 0.04
)

func (g *Gravity) Render(dst []govee.RGB, layout govee.Layout) {
	theme := g.Theme
	if theme == nil {
		theme = palette.VU
	}
	if len(g.frame) != len(dst) {
		g.frame = make([]govee.RGB, len(dst))
	}
	if len(g.tops) != len(layout.Bars) {
		g.tops = make([]int, len(layout.Bars))
	}

	// fade_out: pull the whole frame a fixed fraction toward black → trails.
	for i := range g.frame {
		g.frame[i] = scale(g.frame[i], trailKeep)
	}

	drop := g.counter%framesPerDrop == 0
	now := float64(g.counter)
	level := g.Meter.Bass()
	// Fill brightness tracks loudness (WLED blends palette over black by volume).
	blend := math.Min(1, level*2)
	// The peak color slowly cycles through the palette over time.
	peakColor := theme.Color(math.Mod(now*0.02, 1))

	for bi, bar := range layout.Bars {
		fill := level * float64(bar.Count)
		tempsamp := int(fill)
		if tempsamp > bar.Count-1 { // reserve the top segment for the floating peak
			tempsamp = bar.Count - 1
		}

		// Perlin-shimmered, loudness-blended fill.
		for i := 0; i < tempsamp; i++ {
			coord := float64(i) * shimmerSpread * (0.5 + level)
			t := valueNoise(coord+now*shimmerDrift, coord+5000)
			g.frame[bar.Start+i] = scale(theme.Color(t), blend)
		}

		// Peak: snap up to the fill top on a rise, else step down one segment at
		// the constant drop rate (WLED topLED / gravityCounter).
		top := &g.tops[bi]
		if tempsamp >= *top {
			*top = tempsamp
		} else if drop && *top > 0 {
			*top--
		}
		if *top > 0 && *top < bar.Count {
			g.frame[bar.Start+*top] = peakColor
		}
	}
	g.counter++

	copy(dst, g.frame)
}
