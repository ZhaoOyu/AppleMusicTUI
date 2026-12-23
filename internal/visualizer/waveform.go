package visualizer

// Waveform holds a short signed time-domain trace from the same mono samples
// as the FFT. Returning it by value keeps the capture buffer private.
type Waveform [160]float64

// Waveform selects about 13 ms of the most recent audio. Start on a rising
// zero crossing when available so a sustained tone stays still on screen.
func (s *Spectrum) Waveform() Waveform {
	var out Waveform
	stride := min(fftSize/(2*len(out)), max(1, s.sampleRate/12000))
	span := len(out) * stride
	start := s.write + fftSize - span
	for i := start; i > start-span; i-- {
		if s.ring[(i-1)%fftSize] <= 0 && s.ring[i%fftSize] > 0 {
			start = i
			break
		}
	}
	for i := range out {
		for j := 0; j < stride; j++ {
			out[i] += s.ring[(start+i*stride+j)%fftSize]
		}
		out[i] /= float64(stride)
	}
	return out
}
