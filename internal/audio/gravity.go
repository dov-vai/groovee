package audio

import (
	"math"
	"time"

	"github.com/dov-vai/groovee/internal/govee"
	"github.com/dov-vai/groovee/internal/palette"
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
//
// WLED ties all of that to its frame counter. Here the counter is a wall clock
// scaled to gravityRefFPS instead, so the tuning constants above keep their
// original meaning while the descent, the fade and the drift all run at the same
// wall-clock speed whatever the render rate is.
type Gravity struct {
	Meter Meter
	Theme palette.Palette // nil → palette.VU

	frame   []govee.RGB // persistent buffer, faded each frame for trails
	tops    []int       // per-bar peak segment (WLED topLED); grows with the layout
	clock   float64     // virtual frame counter: drives the shimmer/peak drift
	dropAcc float64     // whole peak drops owed, accumulated across renders
	last    time.Time   // when Render last ran, for the elapsed time
}

const (
	// gravityRefFPS is the frame rate WLED's per-frame constants were tuned at.
	// The virtual clock advances at this rate regardless of the real one.
	gravityRefFPS = 30.0

	// framesPerDrop is WLED's gravity (8 - speed/32) at the default speed 128,
	// in virtual frames — the peak descends a segment every 4/30 s.
	framesPerDrop = 4
	// trailKeep is WLED fade_out(249): each virtual frame fades a quarter
	// toward black.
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
		g.clock, g.dropAcc, g.last = 0, 0, time.Time{}
	}
	if len(g.tops) != layout.Cols() {
		g.tops = make([]int, layout.Cols())
	}

	// Elapsed time, expressed in virtual frames at the reference rate. The
	// first frame has no predecessor, so nothing advances.
	now := time.Now()
	var elapsed float64
	if !g.last.IsZero() {
		elapsed = now.Sub(g.last).Seconds() * gravityRefFPS
	}
	g.last = now
	g.clock += elapsed

	// fade_out: pull the whole frame a fixed fraction toward black → trails.
	// Compounding per virtual frame keeps a trail the same length in seconds
	// at any render rate (a long stall just fades it out entirely).
	keep := math.Pow(trailKeep, elapsed)
	for i := range g.frame {
		g.frame[i] = scale(g.frame[i], keep)
	}

	// Whole segments of peak descent owed since the last render. Capped so a
	// resume from suspend costs one frame's work rather than thousands.
	g.dropAcc += elapsed / framesPerDrop
	drops := int(g.dropAcc)
	g.dropAcc -= float64(drops)
	if drops > len(dst) {
		drops = len(dst)
	}

	level := g.Meter.Bass()
	// Fill brightness tracks loudness (WLED blends palette over black by volume).
	blend := math.Min(1, level*2)
	// The peak color slowly cycles through the palette over time.
	peakColor := theme.Color(math.Mod(g.clock*0.02, 1))

	for c := range layout.Cols() {
		col := layout.Column(c)
		fill := level * float64(len(col))
		tempsamp := int(fill)
		if tempsamp > len(col)-1 { // reserve the top segment for the floating peak
			tempsamp = len(col) - 1
		}

		// Perlin-shimmered, loudness-blended fill.
		for i := 0; i < tempsamp; i++ {
			coord := float64(i) * shimmerSpread * (0.5 + level)
			t := valueNoise(coord+g.clock*shimmerDrift, coord+5000)
			g.frame[col[i]] = scale(theme.Color(t), blend)
		}

		// Peak: snap up to the fill top on a rise, else step down at the
		// constant drop rate (WLED topLED / gravityCounter).
		top := &g.tops[c]
		if tempsamp >= *top {
			*top = tempsamp
		} else if *top > 0 {
			*top = max(*top-drops, 0)
		}
		if *top > 0 && *top < len(col) {
			g.frame[col[*top]] = peakColor
		}
	}

	copy(dst, g.frame)
}
