package audio

import (
	"io"
	"math"
	"testing"
	"time"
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

// New tuning reaches an analysis that is already running: the very next chunks
// are shaped by it, with no restarting.
func TestTuneAppliesWhileAnalyzing(t *testing.T) {
	chunks := make(chan []float64)
	a := Analyze(chunks, Tuning{Gain: 1})
	defer close(chunks)

	// The channel hands over a chunk only once the analyzer asks for the next
	// one, so after these sends every chunk but the last has been fully applied.
	feedTone(chunks, 100)
	if got := a.Bass(); got < 0.9 {
		t.Fatalf("steady tone at gain 1 reads %.2f, want close to 1", got)
	}

	a.Tune(Tuning{Gain: 0.25})
	feedTone(chunks, 3)
	if got := a.Bass(); math.Abs(got-0.25) > 0.05 {
		t.Errorf("after retuning to gain 0.25 the level reads %.2f, want about 0.25", got)
	}
}

// feedTone sends n chunks of the steady 60 Hz tone.
func feedTone(w chan<- []float64, n int) {
	for range n {
		chunk := make([]float64, chunkSamples)
		for i := range chunk {
			chunk[i] = 0.5 * math.Sin(2*math.Pi*60*float64(i)/sampleRate)
		}
		w <- chunk
	}
}

// recording starts a recorder over a pipe, so a test can subscribe before any
// audio flows.
func recording(t *testing.T) (*Recorder, io.WriteCloser) {
	t.Helper()
	r, w := io.Pipe()
	rec := newRecorder(r, func() error { return w.Close() })
	t.Cleanup(func() { rec.Close() })
	return rec, w
}

// collect counts the chunks from ch until it closes.
func collect(ch <-chan []float64) <-chan []int {
	out := make(chan []int, 1)
	go func() {
		var lens []int
		for c := range ch {
			lens = append(lens, len(c))
		}
		out <- lens
	}()
	return out
}

func TestRecorderFansOutChunks(t *testing.T) {
	rec, w := recording(t)
	a, cancelA := rec.Subscribe()
	b, cancelB := rec.Subscribe()
	defer cancelA()
	defer cancelB()
	gotA, gotB := collect(a), collect(b)

	bassTone(t, w, 4)
	w.Close()

	for name, got := range map[string]<-chan []int{"first": gotA, "second": gotB} {
		lens := <-got
		if len(lens) != 4 {
			t.Fatalf("%s subscriber got %d chunks, want 4", name, len(lens))
		}
		for _, n := range lens {
			if n != chunkSamples {
				t.Errorf("%s subscriber got a chunk of %d samples, want %d", name, n, chunkSamples)
			}
		}
	}
}

func TestRecorderSlowSubscriberDoesNotBlock(t *testing.T) {
	rec, w := recording(t)
	_, cancelSlow := rec.Subscribe() // never read, and its buffer fills after 8
	fast, cancelFast := rec.Subscribe()
	defer cancelSlow()
	defer cancelFast()

	// One chunk at a time, so the reading subscriber is never the one behind.
	for i := range 100 {
		bassTone(t, w, 1)
		select {
		case <-fast:
		case <-time.After(2 * time.Second):
			t.Fatalf("the reading subscriber is stuck after %d chunks", i)
		}
	}
}

// Two analyses on one recording keep their own tuning.
func TestAnalyzersTuneIndependently(t *testing.T) {
	rec, w := recording(t)
	ca, cancelA := rec.Subscribe()
	cb, cancelB := rec.Subscribe()
	defer cancelA()
	defer cancelB()
	a := Analyze(ca, Tuning{Gain: 1})
	b := Analyze(cb, Tuning{Gain: 0.25, Contrast: 1})

	bassTone(t, w, 60)
	w.Close()
	<-a.done
	<-b.done

	if a.Bass() <= 0.5 {
		t.Errorf("the gain 1 analysis reads %.2f, want above 0.5", a.Bass())
	}
	if b.Bass() > a.Bass()*0.3 {
		t.Errorf("the gain 0.25 analysis reads %.2f against %.2f, want at most 30%% of it", b.Bass(), a.Bass())
	}
}
