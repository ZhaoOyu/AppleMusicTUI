package tui

import (
	"context"
	"encoding/binary"
	"math"
	"os/exec"
	"sync/atomic"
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
	_, err := tea.NewProgram(m, tea.WithAltScreen(), tea.WithFPS(animationFPS), tea.WithContext(ctx)).Run()
	return err
}

// Send short PCM chunks to one optional paplay process. A slow or missing
// audio device must never hold up keypresses or play a backlog of old beats.
type metronome struct {
	run    atomic.Pointer[clickRun]
	done   chan struct{}
	cancel context.CancelFunc
}

// The UI publishes a new clock on start or resume. Only the audio writer
// advances from, so even a blocked terminal cannot interrupt the beat.
type clickRun struct {
	start        time.Time
	from, period time.Duration
}

func (g *rhythmGame) syncClick(frozen bool) {
	if g.click == nil {
		return
	}
	if frozen || g.period == 0 {
		g.click.run.Store(nil)
		return
	}
	from := g.roundTime()
	g.click.run.Store(&clickRun{start: g.last.Add(-from), from: from, period: g.period})
}

func (r *clickRun) samples(now time.Time) []byte {
	// Allow a final early hit to ring out on the results screen.
	end := (countIn+roundNotes-1)*r.period + clickLength
	to := min(now.Sub(r.start), end)
	if to <= r.from {
		return nil
	}
	from := r.from
	r.from = to
	if to-from > 100*time.Millisecond {
		return nil // Drop stale audio after a slow device write.
	}
	return clickPCM(from, to-from, r.period)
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
	c := &metronome{done: make(chan struct{}), cancel: cancel}
	go func() {
		defer close(c.done)
		defer cancel()
		_ = cmd.Wait()
	}()
	go func() {
		defer in.Close()
		tick := time.NewTicker(frameInterval)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				run := c.run.Load()
				if run == nil {
					continue
				}
				chunk := run.samples(time.Now())
				if len(chunk) == 0 {
					continue
				}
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
