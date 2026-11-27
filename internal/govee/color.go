package govee

import (
	"math"
	"strings"

	"github.com/dov-vai/groovee/internal/mathx"
)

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

// KelvinToRGB approximates an sRGB color for a white color temperature in
// Kelvin, using Tanner Helland's widely-used piecewise fit. Govee's colorwc
// carries this RGB alongside the Kelvin value so firmware that reads the RGB
// renders the right white.
func KelvinToRGB(kelvin int) RGB {
	temp := float64(mathx.Clamp(kelvin, 1000, 40000)) / 100.0

	var r, g, b float64
	if temp <= 66 {
		r = 255
		g = 99.4708025861*math.Log(temp) - 161.1195681661
	} else {
		r = 329.698727446 * math.Pow(temp-60, -0.1332047592)
		g = 288.1221695283 * math.Pow(temp-60, -0.0755148492)
	}
	switch {
	case temp >= 66:
		b = 255
	case temp <= 19:
		b = 0
	default:
		b = 138.5177312231*math.Log(temp-10) - 305.0447927307
	}

	return RGB{R: clampByte(r), G: clampByte(g), B: clampByte(b)}
}

func clampByte(v float64) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v + 0.5)
}

// ParseHex parses "#rrggbb" (or "rrggbb") into a color.
func ParseHex(s string) (RGB, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 {
		return RGB{}, false
	}
	var v [3]uint8
	for i := range 3 {
		hi, ok1 := hexNibble(s[i*2])
		lo, ok2 := hexNibble(s[i*2+1])
		if !ok1 || !ok2 {
			return RGB{}, false
		}
		v[i] = hi<<4 | lo
	}
	return RGB{R: v[0], G: v[1], B: v[2]}, true
}

func hexNibble(b byte) (uint8, bool) {
	switch {
	case b >= '0' && b <= '9':
		return b - '0', true
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10, true
	case b >= 'A' && b <= 'F':
		return b - 'A' + 10, true
	}
	return 0, false
}
