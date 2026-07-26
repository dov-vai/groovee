package screen

import (
	"math"
	"time"

	"github.com/dov-vai/govee-sync/internal/govee"
)

// BarEdge assigns one physical bar to a screen edge and orientation.
type BarEdge struct {
	Right bool // sample the right screen edge instead of the left
	Flip  bool // reverse segment order (top->bottom instead of bottom->top)
}

// EdgeSource turns the latest captured frame into per-segment colors: each bar
// samples a vertical screen edge, split into as many zones as the bar has
// segments. It implements ledsync.Source.
//
// By default (empty Mapping) the first bar is the LEFT screen edge, later bars
// the RIGHT edge, with segment indices running bottom->top (screen Y inverted).
// Mapping overrides that per bar to match a different physical placement.
type EdgeSource struct {
	Cap *Capturer

	// EdgeFrac is the fraction of screen width sampled inward from each side
	// (e.g. 0.15 = outer 15%). 0 uses a sensible default.
	EdgeFrac float64
	// Smoothing is the settling time in milliseconds when a channel brightens:
	// higher = smoother, 0 = instant. Time-based so the feel is independent of
	// the capture frame rate.
	Smoothing float64
	// FadeOut is the settling time in milliseconds when a channel dims. Higher
	// than Smoothing makes colors track quickly but fade out slowly (afterglow).
	// 0 falls back to Smoothing (symmetric).
	FadeOut float64
	// Saturation scales color vividness (>1 pops, 1 = untouched).
	Saturation float64
	// GammaCorrect averages edge pixels in linear light instead of gamma space,
	// so a bright region next to a dark one doesn't read too dim.
	GammaCorrect bool
	// Mapping optionally assigns each bar (by index) to a screen edge and
	// orientation. If nil or shorter than the layout, unmapped bars fall back to
	// the default (bar 0 = left, others = right, bottom->top).
	Mapping []BarEdge

	prev       []govee.RGB
	lastRender time.Time // for frame-rate-independent, time-based smoothing
}

// edgeFor returns the edge/orientation for bar index bi, honoring Mapping when
// present and otherwise the default placement.
func (s *EdgeSource) edgeFor(bi int) BarEdge {
	if bi < len(s.Mapping) {
		return s.Mapping[bi]
	}
	return BarEdge{Right: bi > 0}
}

func (s *EdgeSource) Render(dst []govee.RGB, layout govee.Layout) {
	frame := s.Cap.Latest()
	if frame == nil {
		return // no capture yet; leave dst as-is
	}

	edgeFrac := s.EdgeFrac
	if edgeFrac <= 0 {
		edgeFrac = 0.15
	}
	// Time-based smoothing: derive the blend factors from the actual elapsed time
	// so a settling time in ms means the same regardless of the capture frame rate.
	now := time.Now()
	dtMs := 33.0 // nominal for the first frame
	if !s.lastRender.IsZero() {
		dtMs = float64(now.Sub(s.lastRender).Microseconds()) / 1000
	}
	s.lastRender = now
	dtMs = math.Max(1, math.Min(dtMs, 1000)) // clamp; don't over-smooth after a pause

	fadeMs := s.FadeOut
	if fadeMs <= 0 {
		fadeMs = s.Smoothing // symmetric
	}
	riseAlpha := alphaFromSettle(s.Smoothing, dtMs)
	fallAlpha := alphaFromSettle(fadeMs, dtMs)
	sat := s.Saturation
	if sat == 0 {
		sat = 1
	}

	edgeCols := max(1, int(edgeFrac*float64(frame.W)))
	if s.prev == nil || len(s.prev) != len(dst) {
		s.prev = make([]govee.RGB, len(dst))
	}

	for bi, bar := range layout.Bars {
		edge := s.edgeFor(bi)
		// Left or right edge columns.
		x0, x1 := 0, edgeCols
		if edge.Right {
			x0, x1 = frame.W-edgeCols, frame.W
		}
		for z := range bar.Count {
			// Segment z sits at vertical fraction z/Count from the bar's start.
			// Default order is bottom->top; screen rows run top->down, so invert.
			// Flip reverses this so the bar's start maps to the top instead.
			pos := z
			if edge.Flip {
				pos = bar.Count - 1 - z
			}
			yTop := frame.H * (bar.Count - 1 - pos) / bar.Count
			yBot := frame.H * (bar.Count - pos) / bar.Count
			raw := averageRegion(frame, x0, x1, yTop, yBot, s.GammaCorrect)
			raw = saturate(raw, sat)

			idx := bar.Start + z
			s.prev[idx] = ema(s.prev[idx], raw, riseAlpha, fallAlpha)
			dst[idx] = s.prev[idx]
		}
	}
}

// averageRegion returns the mean RGB over the pixel box [x0,x1) x [y0,y1).
// When gamma is true the average is computed in linear light (perceptually
// correct); otherwise it's a plain average in gamma space.
func averageRegion(f *Frame, x0, x1, y0, y1 int, gamma bool) govee.RGB {
	if gamma {
		return averageRegionLinear(f, x0, x1, y0, y1)
	}
	var sr, sg, sb, n int
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			r, g, b := f.At(x, y)
			sr += int(r)
			sg += int(g)
			sb += int(b)
			n++
		}
	}
	if n == 0 {
		return govee.RGB{}
	}
	return govee.RGB{R: uint8(sr / n), G: uint8(sg / n), B: uint8(sb / n)}
}

// averageRegionLinear averages in linear light: sRGB → linear, mean, → sRGB.
func averageRegionLinear(f *Frame, x0, x1, y0, y1 int) govee.RGB {
	var sr, sg, sb float64
	var n int
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			r, g, b := f.At(x, y)
			sr += srgbToLinear[r]
			sg += srgbToLinear[g]
			sb += srgbToLinear[b]
			n++
		}
	}
	if n == 0 {
		return govee.RGB{}
	}
	fn := float64(n)
	return govee.RGB{
		R: linearToSRGB(sr / fn),
		G: linearToSRGB(sg / fn),
		B: linearToSRGB(sb / fn),
	}
}

// alphaFromSettle converts a settling time (ms) and the elapsed frame time (ms)
// into a per-frame EMA factor. settleMs is treated as a ~95% settle time, so the
// color reaches most of the way to a new target after roughly that long,
// independent of the frame rate. 0 (or less) means instant.
func alphaFromSettle(settleMs, dtMs float64) float64 {
	if settleMs <= 0 {
		return 1
	}
	tau := settleMs / 3 // 3 time constants ≈ 95% settled at settleMs
	a := 1 - math.Exp(-dtMs/tau)
	return math.Max(0, math.Min(a, 1))
}

// ema blends each channel toward target: rise when the channel brightens, fall
// when it dims. Equal factors give a plain symmetric EMA; a smaller fall makes
// colors track quickly but fade out slowly (afterglow).
func ema(prev, target govee.RGB, rise, fall float64) govee.RGB {
	blend := func(p, t uint8) uint8 {
		a := rise
		if t < p {
			a = fall
		}
		return uint8(float64(p)*(1-a) + float64(t)*a)
	}
	return govee.RGB{
		R: blend(prev.R, target.R),
		G: blend(prev.G, target.G),
		B: blend(prev.B, target.B),
	}
}

// saturate scales a color's distance from its luma by s.
func saturate(c govee.RGB, s float64) govee.RGB {
	if s == 1 {
		return c
	}
	luma := 0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)
	adj := func(v uint8) uint8 {
		nv := luma + (float64(v)-luma)*s
		if nv < 0 {
			nv = 0
		}
		if nv > 255 {
			nv = 255
		}
		return uint8(nv)
	}
	return govee.RGB{R: adj(c.R), G: adj(c.G), B: adj(c.B)}
}
