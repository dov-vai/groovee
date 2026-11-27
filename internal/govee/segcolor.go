package govee

import "slices"

// Static color, set per segment: the device keeps showing it by itself.
//
//	33 05 15 01 R G B <Kelvin hi lo> <R G B of the Kelvin> <mask lo hi>
//	33 05 15 02 <brightness 1..100> <mask lo hi>
//
// The mask holds one bit per segment as the Govee app numbers them (ten on the
// H6046: Bar 1 bottom to top, then Bar 2), so segments sharing a color go out
// as one packet. A white temperature is sent as white, the Kelvin and the
// temperature's own color.

// SegmentColor is one segment's color, white temperature (Kelvin > 0, taking
// over from Color) and brightness (1-100).
type SegmentColor struct {
	Color      RGB
	Kelvin     int
	Brightness int
}

// MaxSegmentColors is how many segments a mask can name.
const MaxSegmentColors = 16

// segmentColorFrames sets n segments from segs: one entry colors them all, n
// entries one each.
func segmentColorFrames(n int, segs []SegmentColor) [][]byte {
	at := func(i int) SegmentColor {
		if len(segs) == 1 {
			return segs[0]
		}
		return segs[i]
	}
	type paint struct {
		color  RGB
		kelvin int
	}
	var paints []paint
	var paintMasks []uint16
	var levels []int
	var levelMasks []uint16
	for i := range min(n, MaxSegmentColors) {
		s := at(i)
		p := paint{s.Color, s.Kelvin}
		if p.kelvin > 0 {
			p.color = RGB{0xff, 0xff, 0xff}
		}
		if j := slices.Index(paints, p); j >= 0 {
			paintMasks[j] |= 1 << i
		} else {
			paints = append(paints, p)
			paintMasks = append(paintMasks, 1<<i)
		}
		level := min(max(s.Brightness, 1), 100)
		if j := slices.Index(levels, level); j >= 0 {
			levelMasks[j] |= 1 << i
		} else {
			levels = append(levels, level)
			levelMasks = append(levelMasks, 1<<i)
		}
	}

	var frames [][]byte
	for j, p := range paints {
		var k RGB
		if p.kelvin > 0 {
			k = KelvinToRGB(p.kelvin)
		}
		m := paintMasks[j]
		frames = append(frames, finishFrame([]byte{
			0x33, 0x05, 0x15, 0x01, p.color.R, p.color.G, p.color.B,
			byte(p.kelvin >> 8), byte(p.kelvin), k.R, k.G, k.B, byte(m), byte(m >> 8),
		}))
	}
	for j, level := range levels {
		m := levelMasks[j]
		frames = append(frames, finishFrame([]byte{0x33, 0x05, 0x15, 0x02, byte(level), byte(m), byte(m >> 8)}))
	}
	return frames
}

// SetSegmentColors shows a static color on n segments (see segmentColorFrames).
func (c *LANController) SetSegmentColors(n int, segs []SegmentColor) error {
	return c.sendFrames(segmentColorFrames(n, segs))
}
