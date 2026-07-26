package audio

import (
	"github.com/dov-vai/govee-sync/internal/govee"
	"github.com/dov-vai/govee-sync/internal/palette"
)

// Scroll is a port of WLED's Matripix. Every scroll tick it injects a new pixel
// at the bottom of each bar and shifts everything up, so the bars show a rising
// waterfall of the music's recent history. The injected pixel's brightness is
// the current level and its color tracks the spectral balance (bass low in the
// palette, treble high), so beats climb the bar as bright bands of color.
type Scroll struct {
	Meter BandMeter
	Theme palette.Palette // nil → palette.VU

	frame   []govee.RGB
	counter int
}

// scrollEvery injects/scrolls once every N render frames; larger is slower and
// keeps each beat visible on the bar longer.
const scrollEvery = 2

func (s *Scroll) Render(dst []govee.RGB, layout govee.Layout) {
	theme := s.Theme
	if theme == nil {
		theme = palette.VU
	}
	if len(s.frame) != len(dst) {
		s.frame = make([]govee.RGB, len(dst))
	}

	if s.counter++; s.counter%scrollEvery != 0 {
		copy(dst, s.frame) // hold between scroll ticks
		return
	}

	level := s.Meter.Bass()
	newPix := scale(theme.Color(centroid(s.Meter.Bands())), level)
	for _, bar := range layout.Bars {
		for i := bar.Count - 1; i > 0; i-- { // shift up
			s.frame[bar.Start+i] = s.frame[bar.Start+i-1]
		}
		s.frame[bar.Start] = newPix // inject at the bottom
	}
	copy(dst, s.frame)
}

// centroid returns the spectral balance in [0,1] (0 = all bass, 1 = all treble).
func centroid(bands [3]float64) float64 {
	sum := bands[0] + bands[1] + bands[2]
	if sum <= 1e-9 {
		return 0
	}
	return (bands[1]*0.5 + bands[2]) / sum
}
