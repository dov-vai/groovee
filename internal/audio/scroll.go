package audio

import (
	"time"

	"github.com/dov-vai/groovee/internal/govee"
	"github.com/dov-vai/groovee/internal/palette"
)

// Scroll is a port of WLED's Matripix. Every scroll step it injects a new pixel
// at the bottom of each bar and shifts everything up, so the bars show a rising
// waterfall of the music's recent history. The injected pixel's brightness is
// the current level and its color tracks the spectral balance (bass low in the
// palette, treble high), so beats climb the bar as bright bands of color.
//
// Unlike WLED, the climb is paced by a wall clock rather than by frames, and
// intermediate frames render the pixel part-way between two positions. Raising
// the render rate therefore buys smoother motion, not a faster scroll — the
// same way the level-driven effects keep their decay time when fps changes.
type Scroll struct {
	Meter BandMeter
	Theme palette.Palette // nil → palette.VU
	// StepsPerSec is how many segments per second the waterfall climbs.
	// 0 → scrollStepsPerSec.
	StepsPerSec float64

	frame []govee.RGB // discrete state as of the most recent step
	prev  []govee.RGB // state one step earlier; we render between the two
	acc   float64     // progress toward the next step, in [0,1)
	last  time.Time   // when Render last ran, for the elapsed time
}

// scrollStepsPerSec is the default climb rate. At the usual 10 segments per bar
// a beat crosses a whole bar in about a third of a second; slower than this and
// the steps start to read as judder rather than motion.
const scrollStepsPerSec = 30

func (s *Scroll) Render(dst []govee.RGB, layout govee.Layout) {
	theme := s.Theme
	if theme == nil {
		theme = palette.VU
	}
	rate := s.StepsPerSec
	if rate <= 0 {
		rate = scrollStepsPerSec
	}
	if len(s.frame) != len(dst) {
		s.frame = make([]govee.RGB, len(dst))
		s.prev = make([]govee.RGB, len(dst))
		s.acc, s.last = 0, time.Time{}
	}

	// Elapsed time since the last frame drives the climb. The first frame has
	// no predecessor, so it advances nothing and just renders black.
	now := time.Now()
	if !s.last.IsZero() {
		s.acc += now.Sub(s.last).Seconds() * rate
	}
	s.last = now

	steps := int(s.acc)
	s.acc -= float64(steps)
	// A stall (suspend, a slow first capture) can leave many steps owed, but
	// scrolling by more than a bar's length only pushes history off the end.
	// Cap the catch-up so a resume costs one frame's work, not thousands.
	if steps > len(dst) {
		steps = len(dst)
	}

	if steps > 0 {
		level := s.Meter.Bass()
		newPix := scale(theme.Color(centroid(s.Meter.Bands())), level)
		for n := 0; n < steps; n++ {
			copy(s.prev, s.frame)
			for c := range layout.Cols() {
				col := layout.Column(c)
				if len(col) == 0 {
					continue
				}
				for i := len(col) - 1; i > 0; i-- { // shift up
					s.frame[col[i]] = s.frame[col[i-1]]
				}
				s.frame[col[0]] = newPix // inject at the bottom
			}
		}
	}

	// Render the waterfall part-way between the last two positions, so motion
	// is continuous even when the render rate outruns the step rate.
	for i := range dst {
		dst[i] = lerp(s.prev[i], s.frame[i], s.acc)
	}
}

// lerp blends a toward b by f in [0,1].
func lerp(a, b govee.RGB, f float64) govee.RGB {
	mix := func(x, y uint8) uint8 {
		return uint8(float64(x) + (float64(y)-float64(x))*f)
	}
	return govee.RGB{R: mix(a.R, b.R), G: mix(a.G, b.G), B: mix(a.B, b.B)}
}

// centroid returns the spectral balance in [0,1] (0 = all bass, 1 = all treble).
func centroid(bands [3]float64) float64 {
	sum := bands[0] + bands[1] + bands[2]
	if sum <= 1e-9 {
		return 0
	}
	return (bands[1]*0.5 + bands[2]) / sum
}
