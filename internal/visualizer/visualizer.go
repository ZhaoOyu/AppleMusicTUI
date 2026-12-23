// Package visualizer turns audio output into spectrum frames.
package visualizer

// FrameRate is shared by audio capture, the offline generator and the TUI.
const FrameRate = 60

// Monitor yields spectrum frames. Each call to Bands returns an owned slice.
type Monitor interface {
	Bands() []float64
	Live() bool
	Close() error
}

// StartLoopback prefers the player stream when the backend supports it.
func StartLoopback() (Monitor, error) { return startCapture(false) }

func Start() Monitor {
	if m, err := StartLoopback(); err == nil {
		return m
	}
	return silent{}
}

// StartMixed follows the entire output instead of selecting a player stream.
func StartMixed() Monitor {
	if m, err := startCapture(true); err == nil {
		return m
	}
	return silent{}
}

// A missing device must never produce fake music.
type silent struct{}

func (silent) Bands() []float64 { return make([]float64, BandCount) }
func (silent) Live() bool       { return false }
func (silent) Close() error     { return nil }
