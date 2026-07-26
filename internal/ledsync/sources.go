package ledsync

import "github.com/dov-vai/govee-sync/internal/govee"

// RainbowFlow is a demo Source: a rainbow that flows along each bar and
// animates over time. It renders per bar using the layout, so on a two-bar
// device both bars show the same bottom->top rainbow instead of one gradient
// smeared unevenly across the pair — a visual check that geometry is respected.
type RainbowFlow struct {
	// Speed is hue cycles advanced per frame (e.g. 0.02 ≈ a full cycle every
	// ~1.6s at 30 fps). Zero uses a gentle default.
	Speed float64

	phase float64
}

func (r *RainbowFlow) Render(dst []govee.RGB, layout govee.Layout) {
	speed := r.Speed
	if speed == 0 {
		speed = 0.02
	}
	r.phase += speed

	for _, bar := range layout.Bars {
		for i := range bar.Count {
			pos := float64(i) / float64(bar.Count) // 0 at bottom, →1 at top
			dst[bar.Start+i] = govee.HSV(pos + r.phase)
		}
	}
}
