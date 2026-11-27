package audio

import (
	"io"
	"math"
	"testing"
)

// bassTone writes n chunks of a steady 60 Hz tone, the way parec delivers them.
func bassTone(t *testing.T, w io.Writer, n int) {
	t.Helper()
	raw := make([]byte, chunkSamples*2)
	for i := 0; i < chunkSamples; i++ {
		s := int16(0.5 * 32767 * math.Sin(2*math.Pi*60*float64(i)/sampleRate))
		raw[2*i], raw[2*i+1] = byte(s), byte(s>>8)
	}
	for range n {
		if _, err := w.Write(raw); err != nil {
			t.Fatalf("feeding audio: %v", err)
		}
	}
}

// New tuning reaches a capture that is already running: the very next chunks
// are shaped by it, with no reopening.
func TestTuneAppliesWhileCapturing(t *testing.T) {
	r, w := io.Pipe()
	defer w.Close()
	c := &Capturer{}
	c.Tune(Tuning{Gain: 1})
	go c.analyze(r)

	// The pipe hands over a chunk only once the analyzer asks for the next one,
	// so after these writes every chunk but the last has been fully applied.
	bassTone(t, w, 100)
	if got := c.Bass(); got < 0.9 {
		t.Fatalf("steady tone at gain 1 reads %.2f, want close to 1", got)
	}

	c.Tune(Tuning{Gain: 0.25})
	bassTone(t, w, 3)
	if got := c.Bass(); math.Abs(got-0.25) > 0.05 {
		t.Errorf("after retuning to gain 0.25 the level reads %.2f, want about 0.25", got)
	}
}
