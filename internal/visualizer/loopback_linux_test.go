package visualizer

import (
	"encoding/binary"
	"math"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestOutputPCMPartialReads(t *testing.T) {
	pcm := make([]byte, 4096)
	for i := 0; i < len(pcm)/2; i++ {
		v := int16(12000 * math.Sin(2*math.Pi*1000*float64(i)/pulseRate))
		binary.LittleEndian.PutUint16(pcm[i*2:], uint16(v))
	}
	m := &pulseMonitor{}
	w := &pcmWriter{monitor: m, fft: NewSpectrum(pulseRate)}
	for _, chunk := range [][]byte{pcm[:1], pcm[1:501], pcm[501:]} {
		w.Write(chunk)
	}
	if w.half || slices.Max(m.Bands()) < 0.1 || !m.Captured() || m.Waveform() == (Waveform{}) {
		t.Error("split PCM did not produce real spectrum")
	}
	m.received = time.Now().Add(-time.Second)
	if slices.Max(m.Bands()) != 0 || m.Captured() || m.Waveform() != (Waveform{}) {
		t.Error("stale samples must fade to silence")
	}
}
func TestOnlyOutputMonitorTargets(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	target := playerOutput(t.Context())
	if target.device != defaultMonitor || target.stream != "" {
		t.Fatalf("no pactl: %+v", target)
	}
	args := strings.Join((pulseTarget{"speakers.monitor", "42"}).args(), " ")
	if !strings.Contains(args, "--device=speakers.monitor") || !strings.Contains(args, "--monitor-stream=42") {
		t.Fatal(args)
	}
	m := Start()
	defer m.Close()
	if m.Live() || slices.Max(m.Bands()) != 0 {
		t.Error("missing parec must not produce simulated music")
	}
}
