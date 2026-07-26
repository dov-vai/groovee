package audio

import (
	"math"
	"testing"
)

// A 1kHz sine into a 2048-pt FFT at 48kHz should peak at bin round(1000/23.4)=~43.
func TestFFTPeakBin(t *testing.T) {
	n := fftSize
	re := make([]float64, n)
	im := make([]float64, n)
	w := hann(n)
	for i := range re {
		re[i] = math.Sin(2*math.Pi*1000*float64(i)/sampleRate) * w[i]
	}
	fft(re, im)
	peak, peakMag := 0, 0.0
	for k := 1; k < n/2; k++ {
		if m := math.Hypot(re[k], im[k]); m > peakMag {
			peakMag, peak = m, k
		}
	}
	freq := float64(peak) * sampleRate / float64(n)
	if math.Abs(freq-1000) > 30 {
		t.Fatalf("peak at bin %d (%.0f Hz), want ~1000 Hz", peak, freq)
	}
}

func TestValueNoiseRange(t *testing.T) {
	for i := 0; i < 10000; i++ {
		v := valueNoise(float64(i)*0.37, float64(i)*0.11+5000)
		if v < 0 || v > 1 {
			t.Fatalf("valueNoise out of range: %v", v)
		}
	}
}
