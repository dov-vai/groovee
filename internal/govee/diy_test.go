package govee

import (
	"bytes"
	"testing"
)

func styles(t *testing.T, names ...string) []DIYStyle {
	t.Helper()
	var out []DIYStyle
	for _, n := range names {
		found := false
		for _, s := range FeaturesFor("H6046").DIYStyles {
			if s.Name == n {
				out = append(out, s)
				found = true
			}
		}
		if !found {
			t.Fatalf("H6046 has no DIY style %q", n)
		}
	}
	return out
}

// The four-effect combo exactly as the Govee app's DIY editor sent it.
func TestDIYCombo(t *testing.T) {
	got := diyFrames(DIYEffect{Format: FeaturesFor("H6046").DIY, Styles: styles(t, "fade", "crossing", "breathe", "snowFlake"), Colors: rainbow, Speed: 50})
	checkFrames(t, got, frames(
		[]byte{0xa3, 0x00, 0x01, 0x03, 0x04, 0xff, 0x00, 0x32, 0x15, 0xff, 0x00, 0x00, 0xff, 0x7f, 0x00, 0xff, 0xff, 0x00, 0x00},
		[]byte{0xa3, 0x01, 0xff, 0x00, 0x00, 0x00, 0xff, 0x00, 0xff, 0xff, 0x8b, 0x00, 0xff, 0x08, 0x00, 0x00, 0x0a, 0x00, 0x05},
		[]byte{0xa3, 0xff, 0x00, 0x0b, 0x00},
		[]byte{0x33, 0x05, 0x0a, 0xe0},
	))
}

func TestDIYSimple(t *testing.T) {
	e := DIYEffect{Format: FeaturesFor("H6046").DIY, Styles: styles(t, "jumping"), Colors: rainbow, Speed: 50}
	want := []byte{0x04, 0x01, 0x00, 0x32, 0x15,
		0xff, 0x00, 0x00, 0xff, 0x7f, 0x00, 0xff, 0xff, 0x00, 0x00, 0xff, 0x00,
		0x00, 0x00, 0xff, 0x00, 0xff, 0xff, 0x8b, 0x00, 0xff, 0x00}
	if got := diyData(e); !bytes.Equal(got, want) {
		t.Errorf("data\n got % x\nwant % x", got, want)
	}
	f := diyFrames(e)
	if last := f[len(f)-1]; !bytes.Equal(last, finishFrame([]byte{0x33, 0x05, 0x0a, 0xe0})) {
		t.Errorf("last frame %s, want 33 05 0a e0", frameHex(last))
	}
}

// The H6022 takes a style's variant byte, no combo list, and 0a 3d to play:
// these frames played Breathe on a real lamp (2026-11-28).
func TestDIYLamp(t *testing.T) {
	f := FeaturesFor("H6022")
	var breathe DIYStyle
	for _, s := range f.DIYStyles {
		if s.Name == "breathe" {
			breathe = s
		}
	}
	got := diyFrames(DIYEffect{Format: f.DIY, Styles: []DIYStyle{breathe}, Colors: rainbow, Speed: 35})
	checkFrames(t, got, frames(
		[]byte{0xa3, 0x00, 0x01, 0x02, 0x04, 0x05, 0x00, 0x23, 0x15, 0xff, 0x00, 0x00, 0xff, 0x7f, 0x00, 0xff, 0xff, 0x00, 0x00},
		[]byte{0xa3, 0xff, 0xff, 0x00, 0x00, 0x00, 0xff, 0x00, 0xff, 0xff, 0x8b, 0x00, 0xff},
		[]byte{0x33, 0x05, 0x0a, 0x3d},
	))
}

// A combo on a model without them plays only its first style.
func TestDIYLampOneStyle(t *testing.T) {
	f := FeaturesFor("H6022")
	data := diyData(DIYEffect{Format: f.DIY, Styles: f.DIYStyles[4:6], Colors: rainbow[:1], Speed: 50})
	want := []byte{0x04, 0x0e, 0x0d, 0x32, 0x03, 0xff, 0x00, 0x00}
	if !bytes.Equal(data, want) {
		t.Errorf("data\n got % x\nwant % x", data, want)
	}
}
