package govee

import (
	"bytes"
	"testing"
)

// Expected frames are the Govee app's, from the 2026-11-27 capture
// (docs/research/h6046-ble-protocol.md), padded and checksummed.

func frames(packets ...[]byte) [][]byte {
	out := make([][]byte, len(packets))
	for i, p := range packets {
		out[i] = finishFrame(p)
	}
	return out
}

func checkFrames(t *testing.T, got, want [][]byte) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%d frames, want %d:\n got %s", len(got), len(want), allHex(got))
	}
	for i := range want {
		if !bytes.Equal(got[i], want[i]) {
			t.Errorf("frame %d:\n got %s\nwant %s", i, frameHex(got[i]), frameHex(want[i]))
		}
	}
}

func allHex(fs [][]byte) string {
	var b bytes.Buffer
	for _, f := range fs {
		b.WriteString("\n  " + frameHex(f))
	}
	return b.String()
}

func preset(t *testing.T, name string) MusicPreset {
	t.Helper()
	for _, p := range FeaturesFor("H6046").MusicPresets {
		if p.Name == name {
			return p
		}
	}
	t.Fatalf("H6046 has no music preset %q", name)
	return MusicPreset{}
}

var (
	red    = RGB{R: 0xff}
	green  = RGB{G: 0xff}
	blue   = RGB{B: 0xff}
	orange = RGB{R: 0xff, G: 0x7f}

	rainbow = []RGB{red, orange, {0xff, 0xff, 0}, green, blue, {0, 0xff, 0xff}, {0x8b, 0, 0xff}}
)

func TestMusicVividAuto(t *testing.T) {
	got := musicFrames(MusicEffect{Preset: preset(t, "vivid"), Sensitivity: 0x29})
	checkFrames(t, got, frames([]byte{0x33, 0x05, 0x13, 0x05, 0x29, 0x00}))
}

func TestMusicFixedBoth(t *testing.T) {
	got := musicFrames(MusicEffect{Preset: preset(t, "vivid"), Sensitivity: 0x29,
		Fixed: []PieceColor{{Mask: 0x11, Color: red}}})
	checkFrames(t, got, frames([]byte{0x33, 0x05, 0x13, 0x05, 0x29, 0x01, 0x11, 0xff, 0x00, 0x00}))
}

func TestMusicFixedEach(t *testing.T) {
	got := musicFrames(MusicEffect{Preset: preset(t, "vivid"), Sensitivity: 0x29,
		Fixed: []PieceColor{{Mask: 0x01, Color: orange}, {Mask: 0x10, Color: blue}}})
	checkFrames(t, got, frames(
		[]byte{0x33, 0x05, 0x13, 0x05, 0x29, 0x01, 0x01, 0xff, 0x7f, 0x00},
		[]byte{0x33, 0x05, 0x13, 0x05, 0x29, 0x01, 0x10, 0x00, 0x00, 0xff},
	))
}

func TestMusicRhythm(t *testing.T) {
	soft := musicFrames(MusicEffect{Preset: preset(t, "rhythm"), Sensitivity: 0x29, Soft: true,
		Fixed: []PieceColor{{Mask: 0x11, Color: red}}})
	checkFrames(t, soft, frames([]byte{0x33, 0x05, 0x13, 0x03, 0x29, 0x01, 0x01, 0x11, 0xff, 0x00, 0x00}))

	dynamic := musicFrames(MusicEffect{Preset: preset(t, "rhythm"), Sensitivity: 0x29})
	checkFrames(t, dynamic, frames([]byte{0x33, 0x05, 0x13, 0x03, 0x29, 0x00}))
}

func TestMusicTorchDefault(t *testing.T) {
	got := musicFrames(MusicEffect{Preset: preset(t, "torch"), Sensitivity: 0x63, Colors: rainbow})
	checkFrames(t, got, frames(
		[]byte{0xa3, 0x00, 0x01, 0x02, 0x41, 0x50, 0x07, 0xff, 0x00, 0x00, 0xff, 0x7f, 0x00, 0xff, 0xff, 0x00, 0x00, 0xff, 0x00},
		[]byte{0xa3, 0xff, 0x00, 0x00, 0xff, 0x00, 0xff, 0xff, 0x8b, 0x00, 0xff, 0x00},
		[]byte{0x33, 0x05, 0x13, 0x50, 0x63},
	))
}

// Data that fits in the first line still gets an (empty) last line.
func TestMusicBeatThree(t *testing.T) {
	got := musicFrames(MusicEffect{Preset: preset(t, "beat"), Sensitivity: 0x63, Colors: []RGB{red, green, blue}})
	checkFrames(t, got, frames(
		[]byte{0xa3, 0x00, 0x01, 0x02, 0x41, 0x49, 0x03, 0xff, 0x00, 0x00, 0x00, 0xff, 0x00, 0x00, 0x00, 0xff, 0x00},
		[]byte{0xa3, 0xff},
		[]byte{0x33, 0x05, 0x13, 0x49, 0x63},
	))
}

func TestMusicBeatEight(t *testing.T) {
	colors := []RGB{red, green, blue, {0x37, 0x2d, 0xff}, {0xff, 0x2e, 0x35}, {0xff, 0x2b, 0xfe}, {0x3d, 0xff, 0x4b}, {0x28, 0xff, 0xff}}
	got := musicFrames(MusicEffect{Preset: preset(t, "beat"), Sensitivity: 0x63, Colors: colors})
	checkFrames(t, got, frames(
		[]byte{0xa3, 0x00, 0x01, 0x02, 0x41, 0x49, 0x08, 0xff, 0x00, 0x00, 0x00, 0xff, 0x00, 0x00, 0x00, 0xff, 0x37, 0x2d, 0xff},
		[]byte{0xa3, 0xff, 0xff, 0x2e, 0x35, 0xff, 0x2b, 0xfe, 0x3d, 0xff, 0x4b, 0x28, 0xff, 0xff, 0x00},
		[]byte{0x33, 0x05, 0x13, 0x49, 0x63},
	))
}

func TestParseHex(t *testing.T) {
	if c, ok := ParseHex("#ff7f00"); !ok || c != orange {
		t.Errorf("ParseHex(#ff7f00) = %v, %v", c, ok)
	}
	if c, ok := ParseHex("ff7f00"); !ok || c != orange { // themes may be saved without the #
		t.Errorf("ParseHex(ff7f00) = %v, %v", c, ok)
	}
	for _, bad := range []string{"", "#ff7f0", "#gg0000"} {
		if _, ok := ParseHex(bad); ok {
			t.Errorf("ParseHex(%q) ok, want not", bad)
		}
	}
}

// The table lamp's music modes take a color list too, ended by a flag byte of
// their own; these frames played Rhythm in red and blue on a real H6022
// (2026-11-28).
func TestMusicLampRhythm(t *testing.T) {
	var rhythm MusicPreset
	for _, p := range FeaturesFor("H6022").MusicPresets {
		if p.Name == "rhythm" {
			rhythm = p
		}
	}
	got := musicFrames(MusicEffect{Preset: rhythm, Sensitivity: 0x63, Colors: []RGB{red, blue}})
	checkFrames(t, got, frames(
		[]byte{0xa3, 0x00, 0x01, 0x02, 0x41, 0x38, 0x02, 0xff, 0x00, 0x00, 0x00, 0x00, 0xff, 0x01},
		[]byte{0xa3, 0xff},
		[]byte{0x33, 0x05, 0x13, 0x38, 0x63},
	))
}
