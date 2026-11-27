package govee

import (
	"bytes"
	"testing"
)

var white = RGB{0xff, 0xff, 0xff}

func TestSegmentColorWhole(t *testing.T) {
	got := segmentColorFrames(10, []SegmentColor{{Color: RGB{0xff, 0x3a, 0xfd}, Brightness: 100}})
	checkFrames(t, got, frames(
		[]byte{0x33, 0x05, 0x15, 0x01, 0xff, 0x3a, 0xfd, 0, 0, 0, 0, 0, 0xff, 0x03},
		[]byte{0x33, 0x05, 0x15, 0x02, 0x64, 0xff, 0x03},
	))
}

// A white temperature: white, the Kelvin, and the temperature's own color.
func TestSegmentColorKelvin(t *testing.T) {
	got := segmentColorFrames(10, []SegmentColor{{Kelvin: 2000, Brightness: 100}})
	f := got[0]
	if !bytes.Equal(f[:9], []byte{0x33, 0x05, 0x15, 0x01, 0xff, 0xff, 0xff, 0x07, 0xd0}) {
		t.Errorf("head % x, want 33 05 15 01 ff ff ff 07 d0", f[:9])
	}
	// The app sent ff 8d 0b; our formula gives ff 89 0e. Checked on the bars.
	if k := KelvinToRGB(2000); !bytes.Equal(f[9:12], []byte{k.R, k.G, k.B}) {
		t.Errorf("temperature color % x, want %v", f[9:12], k)
	}
	if !bytes.Equal(f[12:14], []byte{0xff, 0x03}) {
		t.Errorf("mask % x, want ff 03", f[12:14])
	}
}

func TestSegmentColorPerSegment(t *testing.T) {
	segs := make([]SegmentColor, 10)
	for i := range segs {
		segs[i] = SegmentColor{Color: white, Brightness: 100}
	}
	segs[0].Color = RGB{B: 0xff}
	segs[9] = SegmentColor{Color: RGB{G: 0xff}, Brightness: 19}
	got := segmentColorFrames(10, segs)
	for _, want := range frames(
		[]byte{0x33, 0x05, 0x15, 0x01, 0x00, 0x00, 0xff, 0, 0, 0, 0, 0, 0x01, 0x00}, // blue, bit 0
		[]byte{0x33, 0x05, 0x15, 0x01, 0x00, 0xff, 0x00, 0, 0, 0, 0, 0, 0x00, 0x02}, // green, bit 9
		[]byte{0x33, 0x05, 0x15, 0x01, 0xff, 0xff, 0xff, 0, 0, 0, 0, 0, 0xfe, 0x01}, // white, bits 1-8
		[]byte{0x33, 0x05, 0x15, 0x02, 0x13, 0x00, 0x02},                            // 19% on bit 9
		[]byte{0x33, 0x05, 0x15, 0x02, 0x64, 0xff, 0x01},                            // 100% on bits 0-8
	) {
		found := false
		for _, f := range got {
			found = found || bytes.Equal(f, want)
		}
		if !found {
			t.Errorf("no frame %s in%s", frameHex(want), allHex(got))
		}
	}
	if len(got) != 5 {
		t.Errorf("%d frames, want 5 (3 colors, 2 brightnesses)", len(got))
	}
}
