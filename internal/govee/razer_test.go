package govee

import (
	"encoding/base64"
	"testing"
)

func TestRazerFramesMatchReference(t *testing.T) {
	seg := base64.StdEncoding.EncodeToString(
		razerSegmentFrame([]RGB{{255, 0, 0}, {0, 255, 0}, {0, 0, 255}}),
	)
	if want := "uwALsAED/wAAAP8AAAD//Q=="; seg != want {
		t.Errorf("segment frame = %q, want %q", seg, want)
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
