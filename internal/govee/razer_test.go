package govee

import (
	"encoding/base64"
	"testing"
)

func TestRazerFramesMatchReference(t *testing.T) {
	seg := base64.StdEncoding.EncodeToString(
		razerSegmentFrame([]RGB{{255, 0, 0}, {0, 255, 0}, {0, 0, 255}}, true),
	)
	if want := "uwALsAED/wAAAP8AAAD//Q=="; seg != want {
		t.Errorf("segment frame = %q, want %q", seg, want)
	}

	// Same frame without the gradient flag: byte 4 and the checksum change.
	crisp := razerSegmentFrame([]RGB{{255, 0, 0}, {0, 255, 0}, {0, 0, 255}}, false)
	if crisp[4] != 0x00 {
		t.Errorf("gradient byte = %#x, want 0", crisp[4])
	}
	if got, want := crisp[len(crisp)-1], xorChecksum(crisp[:len(crisp)-1]); got != want {
		t.Errorf("checksum = %#x, want %#x", got, want)
	}

	mode := base64.StdEncoding.EncodeToString(razerModeFrame(true))
	if want := "uwABsQEK"; mode != want {
		t.Errorf("mode-on frame = %q, want %q", mode, want)
	}
}

func TestFitColorsCyclesAndPads(t *testing.T) {
	got := fitColors([]RGB{{1, 0, 0}, {0, 2, 0}}, 5)
	want := []RGB{{1, 0, 0}, {0, 2, 0}, {1, 0, 0}, {0, 2, 0}, {1, 0, 0}}
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("[%d] = %v, want %v", i, got[i], want[i])
		}
	}

	if empty := fitColors(nil, 3); len(empty) != 3 || empty[0] != (RGB{}) {
		t.Errorf("empty input should pad with black, got %v", empty)
	}
}

func TestParseStreamState(t *testing.T) {
	packet := func(b ...byte) string {
		return base64.StdEncoding.EncodeToString(append(b, xorChecksum(b)))
	}
	cases := []struct {
		name string
		pt   string
		want StreamState
	}{
		{"armed", packet(0xBB, 0x00, 0x01, 0xB2, 0x01), StreamState{Supported: true, Active: true}},
		{"idle", packet(0xBB, 0x00, 0x01, 0xB2, 0x00), StreamState{Supported: true}},
		{"absent", "", StreamState{}},
		{"not base64", "%%%", StreamState{}},
		{"wrong subcommand", packet(0xBB, 0x00, 0x01, 0xB1, 0x01), StreamState{}},
		{"bad state byte", packet(0xBB, 0x00, 0x01, 0xB2, 0x02), StreamState{}},
		{"bad checksum", base64.StdEncoding.EncodeToString([]byte{0xBB, 0x00, 0x01, 0xB2, 0x01, 0x00}), StreamState{}},
	}
	for _, tc := range cases {
		if got := parseStreamState(tc.pt); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

// The lamp gets a color per ring when each row is one color, and every
// segment's color otherwise.
func TestRingColors(t *testing.T) {
	l := LayoutFor("H6022", 0)
	frame := make([]RGB, l.Segments)
	for r := range l.Rows() {
		for col := range l.Cols() {
			frame[l.At(col, r)] = RGB{R: uint8(r)}
		}
	}
	rings, ok := ringColors("H6022", frame)
	if !ok || len(rings) != 11 {
		t.Fatalf("got %d rings, ok %v; want 11", len(rings), ok)
	}
	for r, c := range rings {
		if c != (RGB{R: uint8(r)}) {
			t.Errorf("ring %d = %v, want R %d", r, c, r)
		}
	}

	frame[l.At(5, 3)] = RGB{G: 1} // one column differs
	if _, ok := ringColors("H6022", frame); ok {
		t.Error("a row of two colors was sent as rings")
	}
	if _, ok := ringColors("H6046", make([]RGB, 20)); ok {
		t.Error("the bars were sent as rings")
	}
}
