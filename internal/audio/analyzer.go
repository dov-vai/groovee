package audio

import (
	"math"
	"sync"
	"sync/atomic"
)

// Analyzer turns a stream of recorded chunks into the bass level and per-band
// levels. It implements BandMeter. Each Analyzer has its own tuning, so devices
// sharing one Recorder can still be shaped differently.
type Analyzer struct {
	// tuning is read by the analysis goroutine once per chunk and swapped whole
	// by Tune, so a retune never lands half-applied.
	tuning atomic.Pointer[Tuning]
	done   chan struct{} // closed when chunks has closed and analysis stopped

	mu    sync.RWMutex
	bass  float64
	bands [3]float64
}

// Analyze starts analyzing chunks (from Recorder.Subscribe) under t, running
// until chunks closes.
func Analyze(chunks <-chan []float64, t Tuning) *Analyzer {
	a := &Analyzer{done: make(chan struct{})}
	a.Tune(t)
	go a.analyze(chunks)
	return a
}

// Done closes once the chunks have run out and analysis has stopped.
func (c *Analyzer) Done() <-chan struct{} { return c.done }

// Tune changes the analysis of a running Analyzer; it applies from the next
// chunk (~10ms). Safe to call from any goroutine.
func (c *Analyzer) Tune(t Tuning) {
	t = t.withDefaults()
	c.tuning.Store(&t)
}

// analyze reads mono chunks and updates the bass level and the per-band levels.
// The bass path is the original one-pole low-pass envelope; the bands come from
// a Hann-windowed FFT over a sliding window.
func (c *Analyzer) analyze(chunks <-chan []float64) {
	defer close(c.done)
	var tune *Tuning // the tuning alpha was derived from
	var alpha float64

	ring := make([]float64, fftSize) // sliding sample window for the FFT
	window := hann(fftSize)
	fre := make([]float64, fftSize)
	fim := make([]float64, fftSize)

	var lp float64 // low-pass filter state
	var peak = silenceFloor
	var level float64
	bandDispPeak := [3]float64{silenceFloor, silenceFloor, silenceFloor}
	var bandLevel [3]float64 // smoothed RMS band levels for Bands()

	for chunk := range chunks {
		if t := c.tuning.Load(); t != tune {
			tune = t
			// One-pole low-pass coefficient for the bass corner.
			dt := 1.0 / float64(sampleRate)
			rc := 1.0 / (2 * math.Pi * tune.BassCutoffHz)
			alpha = dt / (rc + dt)
		}

		// Feed the bass low-pass RMS; the chunk itself slides into the FFT window.
		var sumSq float64
		for _, s := range chunk {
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

func (c *Analyzer) Bass() float64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.bass
}

func (c *Analyzer) Bands() [3]float64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.bands
}
