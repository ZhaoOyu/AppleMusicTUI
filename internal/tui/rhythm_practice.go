package tui

import (
	"context"
	"encoding/binary"
	"math"
	"os/exec"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// RhythmPractice runs the same chart, input and scoring loop with a local
// metronome. It needs neither a playback session nor an audio monitor.
func RhythmPractice(ctx context.Context, bpm int, silent bool) error {
	g := newRhythm("Practice", bpm, time.Now())
	if !silent {
		g.click = openMetronome(ctx)
		if g.click != nil {
			defer g.click.close()
		}
	}
	m := playerModel{game: g, width: 80, height: 24}
	_, err := tea.NewProgram(m, tea.WithAltScreen(), tea.WithContext(ctx)).Run()
	return err
}

// Send short PCM chunks to one optional paplay process. A slow or missing
// audio device must never hold up keypresses or play a backlog of old beats.
type metronome struct {
	chunks chan []byte
	done   chan struct{}
	cancel context.CancelFunc
}

func openMetronome(parent context.Context) *metronome {
	ctx, cancel := context.WithCancel(parent)
	cmd := exec.CommandContext(ctx, "paplay", "--raw", "--format=s16le", "--rate=24000",
		"--channels=1", "--latency-msec=35", "--client-name=am-rhythm")
	in, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil
	}
	if err := cmd.Start(); err != nil {
		in.Close()
		cancel()
		return nil
	}
	c := &metronome{make(chan []byte, 2), make(chan struct{}), cancel}
	go func() {
		defer close(c.done)
		defer cancel()
		_ = cmd.Wait()
	}()
	go func() {
		defer in.Close()
		for {
			select {
			case <-ctx.Done():
				return
			case chunk := <-c.chunks:
				if _, err := in.Write(chunk); err != nil {
					cancel()
					return
				}
			}
		}
	}()
	return c
}

func (c *metronome) close() {
	c.cancel()
	<-c.done
}

func (c *metronome) active() bool {
	if c == nil {
		return false
	}
	select {
	case <-c.done:
		return false
	default:
		return true
	}
}

func (c *metronome) play(from, dt, period time.Duration) {
	if !c.active() || dt > 100*time.Millisecond {
		return
	}
	select {
	case c.chunks <- clickPCM(from, dt, period):
	default:
	}
}

const clickLength = 45 * time.Millisecond

// A short, softly decaying tone with a higher pitch on each downbeat.
func clickPCM(from, dt, period time.Duration) []byte {
	const rate = 24000
	start := from.Nanoseconds() * rate / int64(time.Second)
	end := (from + dt).Nanoseconds() * rate / int64(time.Second)
	data := make([]byte, 2*(end-start))
	for i := start; i < end; i++ {
		t := time.Duration(i * int64(time.Second) / rate)
		age := t % period
		if age >= clickLength {
			continue
		}
		hz := 720.0
		if t/period%4 == 0 {
			hz = 1080
		}
		seconds := age.Seconds()
		sample := 4500 * math.Sin(2*math.Pi*hz*seconds) * math.Exp(-110*seconds)
		binary.LittleEndian.PutUint16(data[2*(i-start):], uint16(int16(sample)))
	}
	return data
}
