package govee

import "math"

// HSV maps a hue in [0,1) (saturation and value fixed at 1) to an RGB color.
// Handy for effects and diagnostics that sweep across the spectrum.
func HSV(h float64) RGB {
	h = math.Mod(h, 1)
	if h < 0 {
		h++
	}
	r, g, b := 0.0, 0.0, 0.0
	switch int(h * 6) {
	case 0:
		r, g, b = 1, h*6, 0
	case 1:
		r, g, b = 2-h*6, 1, 0
	case 2:
		r, g, b = 0, 1, h*6-2
	case 3:
		r, g, b = 0, 4-h*6, 1
	case 4:
		r, g, b = h*6-4, 0, 1
	default:
		r, g, b = 1, 0, 6-h*6
	}
	return RGB{R: uint8(r * 255), G: uint8(g * 255), B: uint8(b * 255)}
}
