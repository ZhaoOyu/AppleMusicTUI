package tui

import (
	"bytes"
	"math"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/kuzhienterprises/AppleMusicTUI/internal/visualizer"
)

func TestRhythmJudgement(t *testing.T) {
	start := time.Unix(0, 0)
	g := newRhythm("", 120, start)
	g.key("enter")
	first := g.due
	g.key("d")
	if g.judged() != 0 || g.feedback != "EARLY" {
		t.Fatal("the count-in consumed a note")
	}
	g.advance(start.Add(first-perfectWindow), false)
	g.key("d")
	g.key("d")
	g.advance(start.Add(first+g.period+hitWindow), false)
	g.key("f")
	if g.perfect != 1 || g.good != 1 || g.score() != 160 || g.accuracy() != 80 || g.combo != 2 {
		t.Fatalf("bad window, duplicate input or score: %+v", g)
	}
	g.advance(start.Add(g.due), false)
	g.key("k") // J was due.
	g.key("j")
	if g.combo != 0 || g.best != 2 || g.missed != 1 || g.judged() != 3 {
		t.Fatalf("wrong key did not break the combo exactly once: %+v", g)
	}
	g.advance(start.Add(g.due+2*g.period+hitWindow+1), false)
	if g.missed != 4 {
		t.Fatalf("missed %d after a slow frame, want 4", g.missed)
	}
}

func TestRhythmFullRoundAndRetry(t *testing.T) {
	for _, bpm := range []int{60, 110, 200} {
		start := time.Unix(0, 0)
		g := newRhythm("song", bpm, start)
		g.key("enter")
		if len(g.chart) != roundNotes || g.period != time.Minute/time.Duration(bpm) {
			t.Fatal("wrong chart size or BPM")
		}
		for _, key := range g.chart {
			g.advance(start.Add(g.due), false)
			g.key(string(key))
		}
		g.advance(start.Add(time.Minute), false)
		g.key("k")
		if !g.done() || g.score() != 3200 || g.best != 32 || g.grade() != "S" || g.accuracy() != 100 {
			t.Fatalf("perfect round: %+v", g)
		}
		g.key("r")
		if g.judged() != 0 || g.best != 0 || g.due-g.elapsed != 4*g.period {
			t.Fatalf("retry: %+v", g)
		}
	}
}

func TestRhythmTapSetsTempoAndPhase(t *testing.T) {
	start := time.Unix(0, 0)
	g := newRhythm("song", 0, start)
	g.key("enter")
	if g.source != "FIXED" {
		t.Fatal("fixed-tempo play unavailable")
	}
	for _, ms := range []int{0, 500, 800, 1400} {
		g.advance(start.Add(time.Duration(ms)*time.Millisecond), false)
		g.key("t")
	}
	if g.period != 0 {
		t.Fatal("irregular taps started a round")
	}
	for _, ms := range []int{2000, 2600} {
		g.advance(start.Add(time.Duration(ms)*time.Millisecond), false)
		g.key("t")
	}
	if g.source != "TAP" || g.period != 600*time.Millisecond || g.due != 5*time.Second {
		t.Fatalf("tap timing: %+v", g)
	}
	g.advance(start.Add(3333*time.Millisecond), false)
	g.key("r")
	if (g.due-5*time.Second)%g.period != 0 {
		t.Fatal("replaying moved the beat")
	}
}

func TestRhythmAutoTempoFromPCM(t *testing.T) {
	// Pass actual samples through the player's FFT and include silent
	// preroll. No live output device, microphone or credentials are needed.
	start := time.Unix(0, 0)
	m := testModel(80, 24)
	m.game = newRhythm("", 0, start)
	m.showSpectrum = false
	fft := visualizer.NewSpectrum(48000)
	for frame := 0; frame < 4*animationFPS; frame++ {
		var chunk [48000 / animationFPS]float64
		if frame >= animationFPS && frame%(animationFPS/2) < 5 {
			for i := range chunk {
				t := float64(i+frame*len(chunk)) / 48000
				chunk[i] = .65 * math.Sin(2*math.Pi*80*t)
			}
		}
		fft.Push(chunk[:])
		m.monitor = fixedMonitor{bands: append([]float64(nil), fft.Levels()...)}
		m.stepRhythm(start.Add(time.Duration(frame+1) * frameInterval))
		if frame < 5*animationFPS/2 && m.game.period != 0 {
			t.Fatal("silence or fewer than four attacks started the game")
		}
	}
	if m.game.source != "AUTO" || (m.game.period-500*time.Millisecond).Abs() > 10*time.Millisecond {
		t.Fatalf("120 BPM audio: %+v", m.game)
	}
}

func TestRhythmOverlayPreservesPlayer(t *testing.T) {
	m := testModel(90, 30)
	m.showLyrics = true
	before := m.status
	oldEpoch := m.spectrumEpoch
	updated, cmd := m.Update(press("g"))
	m = updated.(playerModel)
	if m.game == nil || cmd == nil || !strings.Contains(m.View(), "RHYTHM") {
		t.Fatal("g did not open the game")
	}
	if _, cmd = m.Update(spectrumTick(oldEpoch)); cmd != nil {
		t.Fatal("spectrum still sampling beside the game")
	}
	gameEpoch := m.spectrumEpoch
	updated, cmd = m.Update(statusMsg(before))
	m = updated.(playerModel)
	if cmd == nil {
		t.Fatal("engine polling stopped in the game")
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(playerModel)
	if m.game != nil || !m.showLyrics || !m.showSpectrum || m.status != before || m.engine.(*stubEngine).closed {
		t.Fatal("Esc changed the underlying player state")
	}
	if _, cmd = m.Update(rhythmTick(gameEpoch)); cmd != nil {
		t.Fatal("a closed game restarted its tick")
	}
	updated, _ = searchingModel(80, 24).Update(press("g"))
	if updated.(playerModel).game != nil {
		t.Fatal("search text opened the game")
	}
}

func TestRhythmFollowsPlayer(t *testing.T) {
	m := testModel(80, 24)
	m.monitor = nil
	updated, _ := m.Update(press("g"))
	m = updated.(playerModel)
	if !strings.Contains(m.View(), "No audio monitor") {
		t.Fatal("the waiting screen promised automatic timing without a monitor")
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(playerModel)
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeySpace})
	m = updated.(playerModel)
	if cmd == nil || cmd() != nil || !m.status.Paused {
		t.Fatal("space did not pause the player")
	}
	elapsed := m.game.elapsed
	m.stepRhythm(m.game.last.Add(time.Minute))
	if m.game.elapsed != elapsed || m.game.judged() > 0 {
		t.Fatal("paused time counted against the player")
	}
	next := m.status
	next.Paused = false
	updated, _ = m.Update(statusMsg(next))
	m = updated.(playerModel)
	m.stepRhythm(m.game.last.Add(m.game.due - m.game.elapsed))
	updated, _ = m.Update(press("D"))
	m = updated.(playerModel)
	if m.game.perfect != 1 {
		t.Fatal("the first note after resume was lost")
	}
	next.Position += 5
	updated, _ = m.Update(statusMsg(next))
	m = updated.(playerModel)
	if m.game.period != 0 {
		t.Fatal("seeking kept a stale beat")
	}
	m.game.key("enter")
	next.Index++
	updated, _ = m.Update(statusMsg(next))
	m = updated.(playerModel)
	if m.game.period != 0 || !strings.Contains(m.View(), "Karma Police") {
		t.Fatal("the game did not follow the new track")
	}
}

func TestRhythmFitsAndFreezesWhenTooSmall(t *testing.T) {
	for _, size := range [][2]int{{1, 1}, {30, 10}, {42, 16}, {47, 19}, {60, 18}, {80, 24}, {130, 42}} {
		m := testModel(size[0], size[1])
		m.tracks[0].Title = strings.Repeat("未竟之歌", 20)
		m.game = newRhythm("a", 0, time.Now())
		check := func() {
			lines := viewLines(m.View())
			if len(lines) > m.height {
				t.Fatalf("%v: %d rows", size, len(lines))
			}
			for _, line := range lines {
				if cellWidth(line) > m.width {
					t.Fatalf("%v: line wraps: %q", size, line)
				}
			}
		}
		check()
		m.game.key("enter")
		check()
		m.stepRhythm(m.game.last.Add(m.game.due))
		check()
		m.stepRhythm(m.game.last.Add(time.Minute))
		check()
		if !m.rhythmFits() && m.game.judged() != 0 {
			t.Fatal("small terminal lost notes")
		}
		if m.rhythmFits() && !strings.Contains(m.View(), "ROUND COMPLETE") {
			t.Fatal("missing results")
		}
	}
}

func TestRhythmMetronome(t *testing.T) {
	dt := 25 * time.Millisecond
	period := 500 * time.Millisecond
	silence := make([]byte, 1200)
	downbeat := clickPCM(0, dt, period)
	beat := clickPCM(period, dt, period)
	if bytes.Equal(downbeat, silence) || bytes.Equal(beat, silence) || bytes.Equal(beat, downbeat) {
		t.Fatal("missing metronome accents")
	}
	if !bytes.Equal(clickPCM(100*time.Millisecond, dt, period), silence) {
		t.Fatal("sound leaked between beats")
	}
}

func TestPracticeClockWithoutRedraws(t *testing.T) {
	start := time.Unix(0, 0)
	g := newRhythm("Practice", 160, start)
	g.click = &metronome{}
	g.key("enter")
	// Deliver only audio ticks. The UI could be waiting for the terminal.
	run := g.click.run.Load()
	var pcm []byte
	for t := frameInterval; t < 2*g.period; t += frameInterval {
		pcm = append(pcm, run.samples(start.Add(t))...)
	}
	now := start.Add(2 * g.period)
	pcm = append(pcm, run.samples(now)...)
	if !bytes.Equal(pcm, clickPCM(0, 2*g.period, g.period)) {
		t.Fatal("redraw delay interrupted the metronome")
	}
	g.advance(now, false)
	g.syncClick(true)
	if g.click.run.Load() != nil {
		t.Fatal("metronome kept running during a pause")
	}
	now = now.Add(time.Second)
	g.advance(now, true)
	g.syncClick(false)
	run = g.click.run.Load()
	if !bytes.Equal(run.samples(now.Add(frameInterval)), clickPCM(2*g.period, frameInterval, g.period)) {
		t.Fatal("resume shifted the next beat")
	}
	if len(run.samples(now.Add(time.Second))) != 0 {
		t.Fatal("slow audio device replayed stale beats")
	}
	g.key("r")
	if !bytes.Equal(g.click.run.Load().samples(now.Add(frameInterval)), clickPCM(0, frameInterval, g.period)) {
		t.Fatal("restart missed the downbeat")
	}
}
