// Package audio captures system audio and analyzes it into simple, effect-ready
// signals (currently a bass level). It records the default sink's monitor via
// PulseAudio's `parec`, which works on both PulseAudio and PipeWire (through
// pipewire-pulse), so one path covers both. Audio effects are ledsync.Sources
// that read a Meter.
package audio

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Meter exposes the bass level to level-driven effects (BassBounce, Gravity).
type Meter interface {
	// Bass returns the current bass level in [0,1], auto-gained with a fast
	// attack and slow decay so it bounces up on hits and falls smoothly.
	Bass() float64
}

// BandMeter adds the per-band spectrum for effects that react to separate
// frequency bands (Scroll, Band split). The three bands are lows / mids / highs.
type BandMeter interface {
	Meter
	// Bands returns the normalized per-band level in [0,1] (lows, mids, highs).
	Bands() [3]float64
}

const (
	sampleRate   = 48000
	chunkSamples = 512    // ~10.7ms capture hop
	fftSize      = 2048   // ~42.7ms spectral window (23Hz bins), slid by one hop
	peakDecay    = 0.9975 // per-chunk auto-gain reference decay (~slow)
	silenceFloor = 0.001  // RMS below this is treated as silence

	// Defaults for the tunable knobs, used when an Options field is zero.
	defaultBassCutoffHz = 150.0 // low-pass corner for "bass"
	// Envelope smoothing per chunk (~10.7ms). Asymmetric: a moderate attack
	// keeps punch without snapping, a slow release makes the fall smooth.
	defaultAttack   = 0.28
	defaultRelease  = 0.05
	defaultGain     = 1.0
	defaultContrast = 1.0 // linear; the app's config default raises this
)

// Band analysis: three frequency ranges (lows / mids / highs), from LedFx.
var bandRanges = [3][2]float64{{20, 350}, {350, 2000}, {2000, 20000}}

// Display smoothing for Bands(): tames the per-chunk spectral flicker without
// lagging the music. Asymmetric: quicker rise than fall.
const (
	bandAttack  = 0.35
	bandRelease = 0.10
)

// Tuning shapes the bass analysis. Unlike the source, it can change while
// capturing (see Tune). Zero fields take defaults.
type Tuning struct {
	// BassCutoffHz is the low-pass corner isolating the bass band.
	BassCutoffHz float64
	// Attack/Release are the envelope smoothing factors (0,1]: Attack is the
	// rise, Release the fall (the visible "bounce").
	Attack, Release float64
	// Gain multiplies the auto-gained level (result clamped to [0,1]).
	Gain float64
	// Contrast is a power curve on the level (>=1). 1 is linear; higher values
	// push the resting baseline toward 0 so only stronger hits fill the bar,
	// countering the auto-gain floor that otherwise keeps the bottom lit.
	Contrast float64
}

func (t Tuning) withDefaults() Tuning {
	if t.BassCutoffHz <= 0 {
		t.BassCutoffHz = defaultBassCutoffHz
	}
	if t.Attack <= 0 || t.Attack > 1 {
		t.Attack = defaultAttack
	}
	if t.Release <= 0 || t.Release > 1 {
		t.Release = defaultRelease
	}
	if t.Gain <= 0 {
		t.Gain = defaultGain
	}
	if t.Contrast < 1 {
		t.Contrast = defaultContrast
	}
	return t
}

// subscriberBuffer is how many chunks (~85ms) a subscriber may fall behind
// before it starts losing them.
const subscriberBuffer = 8

// Recorder records system audio and fans each decoded chunk out to any number
// of subscribers, so several analyses can share one parec process.
type Recorder struct {
	stop func() error  // ends the source of the audio; nil for none
	done chan struct{} // closed once the reader has finished

	mu     sync.Mutex
	subs   map[chan []float64]struct{}
	ended  bool
	closed sync.Once
}

// Record starts recording source ("" = the default sink's monitor, i.e. system
// output). Call Close when done.
func Record(source string) (*Recorder, error) {
	monitor := source
	if monitor == "" {
		monitor = defaultMonitorSource()
	}

	args := []string{
		"--format=s16le",
		fmt.Sprintf("--rate=%d", sampleRate),
		"--channels=1", // parec down-mixes to mono for us
		"--latency-msec=20",
	}
	if monitor != "" {
		args = append(args, "-d", monitor)
	}

	cmd := exec.Command("parec", args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start parec (is pulseaudio/pipewire-pulse running?): %w", err)
	}

	return newRecorder(stdout, func() error {
		cmd.Process.Signal(syscall.SIGTERM)
		cmd.Wait()
		return nil
	}), nil
}

// newRecorder reads s16le mono PCM from r until it ends. stop is called by
// Close to end the source of r.
func newRecorder(r io.Reader, stop func() error) *Recorder {
	rec := &Recorder{
		stop: stop,
		done: make(chan struct{}),
		subs: make(map[chan []float64]struct{}),
	}
	go rec.read(bufio.NewReaderSize(r, chunkSamples*2*4))
	return rec
}

// read decodes chunks and hands each to every subscriber until the input ends,
// then closes them all.
func (r *Recorder) read(in io.Reader) {
	defer close(r.done)
	raw := make([]byte, chunkSamples*2)
	for {
		if _, err := io.ReadFull(in, raw); err != nil {
			break // capture ended
		}
		// Subscribers share this slice read-only, so each chunk gets a fresh one.
		chunk := make([]float64, chunkSamples)
		for i := range chunk {
			chunk[i] = float64(int16(raw[2*i])|int16(raw[2*i+1])<<8) / 32768.0
		}
		r.mu.Lock()
		for ch := range r.subs {
			select {
			case ch <- chunk:
			default: // this subscriber is behind: it loses the chunk, the rest don't wait
			}
		}
		r.mu.Unlock()
	}

	r.mu.Lock()
	r.ended = true
	for ch := range r.subs {
		close(ch)
		delete(r.subs, ch)
	}
	r.mu.Unlock()
}

// Subscribe returns a channel of the chunks recorded from now on, each
// chunkSamples long and shared between subscribers, so read-only. It closes when
// the recording ends or cancel is called. A subscriber that falls more than a few
// chunks behind loses chunks rather than stalling the others.
func (r *Recorder) Subscribe() (chunks <-chan []float64, cancel func()) {
	ch := make(chan []float64, subscriberBuffer)
	r.mu.Lock()
	if r.ended {
		close(ch)
	} else {
		r.subs[ch] = struct{}{}
	}
	r.mu.Unlock()

	return ch, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if _, ok := r.subs[ch]; ok {
			delete(r.subs, ch)
			close(ch)
		}
	}
}

// Done closes once the recording has stopped, whether closed or because parec
// exited on its own; every subscriber's channel has closed by then.
func (r *Recorder) Done() <-chan struct{} { return r.done }

// Close stops the recording; subscribers' channels close.
func (r *Recorder) Close() error {
	r.closed.Do(func() {
		if r.stop != nil {
			r.stop()
		}
	})
	<-r.done
	return nil
}

// pactlTimeout bounds the default-sink lookup. It's a local IPC call that
// normally answers in single-digit milliseconds.
const pactlTimeout = 2 * time.Second

// defaultMonitorSource returns "<default-sink>.monitor", or "" to let parec
// pick its default source.
func defaultMonitorSource() string {
	// Bounded, because a wedged pipewire-pulse leaves pactl hanging forever
	// rather than failing. This runs on the pipeline's startup path, and the
	// daemon blocks its whole event loop waiting for a pipeline to unwind — so
	// an unbounded wait here freezes the tray, config reloads and shutdown along
	// with it. Falling back to parec's own default beats hanging.
	ctx, cancel := context.WithTimeout(context.Background(), pactlTimeout)
	defer cancel()

	out, err := exec.CommandContext(ctx, "pactl", "get-default-sink").Output()
	if err != nil {
		log.Printf("audio: reading the default sink (%v); letting parec pick one", err)
		return ""
	}
	sink := strings.TrimSpace(string(out))
	if sink == "" {
		return ""
	}
	return sink + ".monitor"
}
