package govee

import "testing"

// recorder is a SegmentStreamer that keeps every frame it's sent.
type recorder struct {
	frames       [][]RGB
	begins, ends int
}

func (r *recorder) SegmentCount() int { return 0 }
func (r *recorder) BeginStream() error { r.begins++; return nil }
func (r *recorder) EndStream() error   { r.ends++; return nil }
func (r *recorder) SetSegments(f []RGB) error {
	r.frames = append(r.frames, append([]RGB(nil), f...))
	return nil
}

func TestBlinkSegments(t *testing.T) {
	blinkStep = 0 // don't wait in tests
	rec := &recorder{}
	if err := BlinkSegments(rec, 20, []int{10, 11}); err != nil {
		t.Fatal(err)
	}
	if rec.begins != 1 || rec.ends != 1 {
		t.Errorf("BeginStream %d times, EndStream %d times; want 1 each", rec.begins, rec.ends)
	}
	if len(rec.frames) != 12 {
		t.Fatalf("%d frames, want 12 (6 on, 6 off)", len(rec.frames))
	}
	white := RGB{255, 255, 255}
	for i, f := range rec.frames {
		if len(f) != 20 {
			t.Fatalf("frame %d has %d segments, want 20", i, len(f))
		}
		on := i%2 == 0
		if (f[10] == white) != on || (f[11] == white) != on {
			t.Errorf("frame %d: segments 10,11 = %v,%v, want white=%v", i, f[10], f[11], on)
		}
		if f[0] != (RGB{}) {
			t.Errorf("frame %d: segment 0 = %v, want black", i, f[0])
		}
	}
}
