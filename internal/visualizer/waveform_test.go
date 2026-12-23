package visualizer

import (
	"math"
	"testing"
)

func TestWaveformFromOutputSamples(t *testing.T) {
	for _, rate := range []int{44100, 48000, 96000} {
		s := NewSpectrum(rate)
		if s.Waveform() != (Waveform{}) {
			t.Fatal("no samples should give silence")
		}
		samples := make([]float64, rate/5)
		for i := range samples {
			samples[i] = .35 * math.Sin(2*math.Pi*440*float64(i)/float64(rate))
		}
		s.Push(samples)
		wave := s.Waveform()
		var lo, hi float64
		crossings := 0
		for i, v := range wave {
			lo, hi = min(lo, v), max(hi, v)
			if i > 0 && wave[i-1] <= 0 && v > 0 {
				crossings++
			}
		}
		if lo > -0.33 || hi < .33 || wave[0] < 0 || crossings < 3 || crossings > 6 {
			t.Fatalf("%d Hz: range %v..%v, %d periods", rate, lo, hi, crossings)
		}
		s.Push(make([]float64, fftSize))
		if s.Waveform() != (Waveform{}) {
			t.Fatal("retained a stale signal")
		}
	}
}
