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
	"math"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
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

// Options configures audio capture. Zero fields take defaults.
type Options struct {
	// Source is the PulseAudio source to record. "" records the default sink's
	// monitor (system output). Otherwise a specific monitor name.
	Source string
	// Tuning is the starting bass analysis; Tune changes it later.
	Tuning Tuning
}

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

// Capturer records and analyzes system audio. It implements Meter.
type Capturer struct {
	cmd *exec.Cmd

	// tuning is read by the analysis goroutine once per chunk and swapped whole
	// by Tune, so a retune never lands half-applied.
	tuning atomic.Pointer[Tuning]

	mu    sync.RWMutex
	bass  float64
	bands [3]float64
}

// Open starts capturing per opts (zero value = default sink monitor with
// default tuning). Call Close when done.
func Open(opts Options) (*Capturer, error) {
	monitor := opts.Source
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

	c := &Capturer{cmd: cmd}
	c.Tune(opts.Tuning)
	go c.analyze(bufio.NewReaderSize(stdout, chunkSamples*2*4))
	return c, nil
}

// Tune changes the bass analysis of a running capture; it applies from the next
// chunk (~10ms). Safe to call from any goroutine.
func (c *Capturer) Tune(t Tuning) {
	t = t.withDefaults()
	c.tuning.Store(&t)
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

// analyze reads mono PCM chunks and updates the bass level, the per-band levels,
// and the onset flags. The bass path is the original one-pole low-pass envelope;
// the bands come from a Hann-windowed FFT over a sliding window.
func (c *Capturer) analyze(r io.Reader) {
	var tune *Tuning // the tuning alpha was derived from
	var alpha float64

	raw := make([]byte, chunkSamples*2)
	chunk := make([]float64, chunkSamples)
	ring := make([]float64, fftSize) // sliding sample window for the FFT
	window := hann(fftSize)
	fre := make([]float64, fftSize)
	fim := make([]float64, fftSize)

	var lp float64 // low-pass filter state
	var peak = silenceFloor
	var level float64
	bandDispPeak := [3]float64{silenceFloor, silenceFloor, silenceFloor}
	var bandLevel [3]float64 // smoothed RMS band levels for Bands()

	for {
		if _, err := io.ReadFull(r, raw); err != nil {
			return // capture ended
		}
		if t := c.tuning.Load(); t != tune {
			tune = t
			// One-pole low-pass coefficient for the bass corner.
			dt := 1.0 / float64(sampleRate)
			rc := 1.0 / (2 * math.Pi * tune.BassCutoffHz)
			alpha = dt / (rc + dt)
		}

		// Decode the chunk once: feed the bass low-pass RMS and keep the raw
		// samples to slide into the FFT window.
		var sumSq float64
		for i := 0; i < len(raw); i += 2 {
			s := float64(int16(raw[i])|int16(raw[i+1])<<8) / 32768.0
			chunk[i/2] = s
			lp += alpha * (s - lp)
			sumSq += lp * lp
		}
		rms := math.Sqrt(sumSq / float64(chunkSamples))

		// Auto-gain: normalize against a slowly-decaying peak so loudness
		// changes don't just scale brightness.
		if rms > peak {
			peak = rms
		} else {
			peak *= peakDecay
		}
		norm := 0.0
		if rms > silenceFloor && peak > silenceFloor {
			norm = math.Min(rms/peak, 1)
		}

		// Asymmetric smoothing: quicker rise, slow fall → a smooth bounce
		// instead of snapping straight to each transient.
		if norm > level {
			level += tune.Attack * (norm - level)
		} else {
			level += tune.Release * (norm - level)
		}

		// Contrast (power curve) darkens the resting baseline, then manual gain
		// on top of auto-gain, clamped back into range.
		out := math.Pow(level, tune.Contrast) * tune.Gain
		if out > 1 {
			out = 1
		}

		// Slide the new hop into the FFT window and transform it.
		copy(ring, ring[chunkSamples:])
		copy(ring[fftSize-chunkSamples:], chunk)
		for i := range ring {
			fre[i] = ring[i] * window[i]
			fim[i] = 0
		}
		fft(fre, fim)

		// Per-band RMS energy over the window, for the smoothed display bands.
		var bandSumSq [3]float64
		var bandCount [3]int
		for k := 1; k < fftSize/2; k++ {
			freq := float64(k) * sampleRate / fftSize
			mag := math.Hypot(fre[k], fim[k])
			for b := range bandRanges {
				if freq >= bandRanges[b][0] && freq < bandRanges[b][1] {
					bandSumSq[b] += mag * mag
					bandCount[b]++
				}
			}
		}
		for b := range bandSumSq {
			// Normalize each band's RMS against its own decaying peak, then
			// smooth it so Bands() doesn't flicker.
			rms := 0.0
			if bandCount[b] > 0 {
				rms = math.Sqrt(bandSumSq[b] / float64(bandCount[b]))
			}
			if rms > bandDispPeak[b] {
				bandDispPeak[b] = rms
			} else {
				bandDispPeak[b] *= peakDecay
			}
			disp := 0.0
			if rms > silenceFloor && bandDispPeak[b] > silenceFloor {
				disp = math.Min(rms/bandDispPeak[b], 1)
			}
			sa := bandRelease
			if disp > bandLevel[b] {
				sa = bandAttack
			}
			bandLevel[b] += sa * (disp - bandLevel[b])
		}

		c.mu.Lock()
		c.bass = out
		c.bands = bandLevel
		c.mu.Unlock()
	}
}

// hann returns an n-point Hann window.
func hann(n int) []float64 {
	w := make([]float64, n)
	for i := range w {
		w[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(n-1))
	}
	return w
}

func (c *Capturer) Bass() float64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.bass
}

func (c *Capturer) Bands() [3]float64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.bands
}

// Close stops the capture process.
func (c *Capturer) Close() error {
	if c.cmd.Process != nil {
		c.cmd.Process.Signal(syscall.SIGTERM)
		c.cmd.Wait()
	}
	return nil
}
