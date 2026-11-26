package audio

import (
	"math"

	"github.com/dov-vai/groovee/internal/govee"
	"github.com/dov-vai/groovee/internal/palette"
)

// bandPos maps lows/mids/highs to where each samples the theme gradient.
var bandPos = [3]float64{0.0, 0.5, 1.0}

// BandSplit divides each bar into three zones — lows at the bottom, mids in the
// middle, highs at the top — and lights each zone by that band's level, colored
// from the theme. It's a compact spectrum display: bass thumps the bottom while
// hi-hats shimmer the top. Inspired by LedFx's band-power effects and WLED's GEQ.
type BandSplit struct {
	Meter BandMeter
	Theme palette.Palette // nil → palette.VU
}

// bandPunch is a power curve on each band level so quiet content stays dim and
// only strong bands light their zone (same idea as the bass Contrast knob).
const bandPunch = 1.5

func (bs *BandSplit) Render(dst []govee.RGB, layout govee.Layout) {
	theme := bs.Theme
	if theme == nil {
		theme = palette.VU
	}
	bands := bs.Meter.Bands()
	for c := range layout.Cols() {
		col := layout.Column(c)
		for i, seg := range col {
			zone := min(i*3/len(col), 2) // 0=lows (bottom), 1=mids, 2=highs (top)
			level := math.Pow(bands[zone], bandPunch)
			dst[seg] = scale(theme.Color(bandPos[zone]), level)
		}
	}
}
