package screen

import "math"

// srgbToLinear maps an 8-bit sRGB channel to linear light in [0,1]. Precomputed
// as a 256-entry table so gamma-correct averaging stays cheap in the hot loop.
var srgbToLinear = func() [256]float64 {
	var t [256]float64
	for i := range t {
		c := float64(i) / 255
		if c <= 0.04045 {
			t[i] = c / 12.92
		} else {
			t[i] = math.Pow((c+0.055)/1.055, 2.4)
		}
	}
	return t
}()

// linearToSRGB converts a linear-light value in [0,1] back to an 8-bit sRGB
// channel.
func linearToSRGB(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	var c float64
	if v <= 0.0031308 {
		c = v * 12.92
	} else {
		c = 1.055*math.Pow(v, 1/2.4) - 0.055
	}
	return uint8(c*255 + 0.5)
}
