package audio

import "math"

// valueNoise is a small 2D value-noise function in [0,1], used for the shimmer in
// the Gravity fill. WLED's Gravimeter indexes its palette with FastLED's inoise8;
// this isn't bit-identical to that Perlin implementation, but it gives the same
// effect: a smooth, coherent, slowly-drifting texture rather than random static.
func valueNoise(x, y float64) float64 {
	xi, yi := math.Floor(x), math.Floor(y)
	xf, yf := x-xi, y-yi
	u, v := smooth(xf), smooth(yf)

	x0, y0 := int64(xi), int64(yi)
	n00 := corner(x0, y0)
	n10 := corner(x0+1, y0)
	n01 := corner(x0, y0+1)
	n11 := corner(x0+1, y0+1)

	nx0 := n00 + u*(n10-n00)
	nx1 := n01 + u*(n11-n01)
	return nx0 + v*(nx1-nx0)
}

// smooth is the classic 6t^5-15t^4+10t^3 smoothstep for noise interpolation.
func smooth(t float64) float64 { return t * t * t * (t*(t*6-15) + 10) }

// corner hashes integer lattice coordinates to a value in [0,1].
func corner(x, y int64) float64 {
	h := uint64(x)*0x9E3779B185EBCA87 + uint64(y)*0xC2B2AE3D27D4EB4F
	h ^= h >> 29
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 32
	return float64(h&0xFFFFFF) / float64(0xFFFFFF)
}
