package visualizer

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"sync"
	"time"
)

// Capture only output monitors. An empty device would select the default input.
const defaultMonitor = "@DEFAULT_MONITOR@"
const pulseRate = 48000

type pulseTarget struct {
	device string
	stream string
}

func (t pulseTarget) args() []string {
	// Request one frame of mono s16le at a time, in bytes to avoid
	// rounding the frame interval to a whole number of milliseconds.
	frameBytes := strconv.Itoa(2 * pulseRate / FrameRate)
	args := []string{"--raw", "--format=s16le", "--channels=1", "--rate=" + strconv.Itoa(pulseRate),
		"--latency=" + frameBytes, "--process-time=" + frameBytes, "--client-name=am",
		"--stream-name=Apple Music Spectrum", "--device=" + t.device}
	if t.stream != "" {
		args = append(args, "--monitor-stream="+t.stream)
	}
	return args
}

func pulseList(ctx context.Context, kind string, dest any) bool {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, "pactl", "-f", "json", "list", kind).Output()
	return err == nil && json.Unmarshal(data, dest) == nil
}

func playerOutput(ctx context.Context) pulseTarget {
	var inputs []struct {
		Index, Sink int
		Corked      bool
		Properties  map[string]any
	}
	var sinks []struct {
		Index int
		Name  string
	}
	if pulseList(ctx, "sink-inputs", &inputs) {
		for _, input := range inputs {
			if input.Corked || input.Properties["amq.player"] != "1" {
				continue
			}
			if !pulseList(ctx, "sinks", &sinks) {
				break
			}
			for _, sink := range sinks {
				if sink.Index == input.Sink && sink.Name != "" {
					return pulseTarget{sink.Name + ".monitor", strconv.Itoa(input.Index)}
				}
			}
		}
	}
	return pulseTarget{device: defaultMonitor}
}

type pulseMonitor struct {
	cancel   context.CancelFunc
	done     chan struct{}
	wake     chan struct{}
	mu       sync.Mutex
	levels   [BandCount]float64
	wave     Waveform
	received time.Time
}

func startCapture(mix bool) (Monitor, error) {
	path, err := exec.LookPath("parec")
	if err != nil {
		return nil, fmt.Errorf("install pulseaudio-utils for output capture: %w", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	m := &pulseMonitor{cancel: cancel, done: make(chan struct{}), wake: make(chan struct{}, 1)}
	go m.run(ctx, path, mix)
	return m, nil
}

func (m *pulseMonitor) Close() error {
	m.cancel()
	<-m.done
	return nil
}

func (m *pulseMonitor) Live() bool { return true }
func (m *pulseMonitor) Captured() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return time.Since(m.received) < 600*time.Millisecond
}

func (m *pulseMonitor) Waveform() Waveform {
	m.mu.Lock()
	defer m.mu.Unlock()
	if time.Since(m.received) >= 600*time.Millisecond {
		return Waveform{}
	}
	return m.wave
}

func (m *pulseMonitor) Bands() []float64 {
	// Stop parec when the TUI stops requesting frames, including hidden panels.
	select {
	case m.wake <- struct{}{}:
	default:
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	levels := make([]float64, BandCount)
	if time.Since(m.received) < 600*time.Millisecond {
		copy(levels, m.levels[:])
	}
	return levels
}

func (m *pulseMonitor) run(ctx context.Context, path string, mix bool) {
	defer close(m.done)
	var useMixUntil time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-m.wake:
		}
		target := pulseTarget{device: defaultMonitor}
		if !mix && time.Now().After(useMixUntil) {
			target = playerOutput(ctx)
		}
		failed := m.record(ctx, path, target, mix)
		if failed {
			// Some servers expose streams but do not support per-stream capture.
			if target.stream != "" {
				useMixUntil = time.Now().Add(12 * time.Second)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(800 * time.Millisecond):
			}
		}
	}
}

func (m *pulseMonitor) record(parent context.Context, path string, target pulseTarget, mix bool) bool {
	ctx, cancel := context.WithCancel(parent)
	cmd := exec.CommandContext(ctx, path, target.args()...)
	cmd.Stdout = &pcmWriter{monitor: m, fft: NewSpectrum(pulseRate)}
	cmd.WaitDelay = 500 * time.Millisecond
	exited := make(chan struct{})
	go func() { _ = cmd.Run(); close(exited) }()
	defer func() { cancel(); <-exited }()
	idle := time.NewTimer(800 * time.Millisecond)
	defer idle.Stop()
	check := time.NewTicker(3 * time.Second)
	defer check.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-exited:
			return true
		case <-idle.C:
			return false
		case <-m.wake:
			idle.Reset(800 * time.Millisecond)
		case <-check.C:
			if target.stream != "" && !m.Captured() {
				return true
			}
			if !mix && playerOutput(ctx) != target {
				return false
			}
		}
	}
}

// os/exec can split a 16-bit sample between writes.
type pcmWriter struct {
	monitor *pulseMonitor
	fft     *Spectrum
	low     byte
	half    bool
}

func (w *pcmWriter) Write(p []byte) (int, error) {
	n := len(p)
	var samples [1024]float64
	count := 0
	add := func(v int16) {
		samples[count] = float64(v) / 32768
		count++
		if count == len(samples) {
			w.fft.Push(samples[:])
			count = 0
		}
	}
	if w.half && len(p) > 0 {
		add(int16(w.low) | int16(p[0])<<8)
		p = p[1:]
		w.half = false
	}
	for len(p) >= 2 {
		add(int16(binary.LittleEndian.Uint16(p)))
		p = p[2:]
	}
	if len(p) > 0 {
		w.half = true
		w.low = p[0]
	}
	w.fft.Push(samples[:count])
	levels := w.fft.Levels()
	wave := w.fft.Waveform()
	w.monitor.mu.Lock()
	w.monitor.wave = wave
	copy(w.monitor.levels[:], levels)
	w.monitor.received = time.Now()
	w.monitor.mu.Unlock()
	return n, nil
}
