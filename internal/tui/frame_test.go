package tui

import (
	"testing"
	"time"
)

func TestFrameTiming(t *testing.T) {
	if frameInterval != time.Second/60 || lyricInterval != 100*time.Millisecond || pollInterval != 500*time.Millisecond {
		t.Fatal("unexpected animation, local lyric or backend interval")
	}
	for _, elapsed := range []time.Duration{0, 5 * time.Millisecond, frameInterval / 2, 19 * time.Millisecond, 3 * time.Second} {
		next := frameDelay(elapsed)
		if next <= 0 || next > frameInterval || (elapsed+next)%frameInterval != frameInterval/2 {
			t.Fatalf("after %s, next frame is %s away", elapsed, next)
		}
	}
}

func TestLocalLyricClock(t *testing.T) {
	m := testModel(80, 24)
	m.lyrics = testLyrics()
	m.showLyrics = true
	m.status.Position = 9.875
	m.statusAt = time.Unix(5, 0)
	now := m.statusAt.Add(150 * time.Millisecond)
	if active := m.lyrics.LineAt(m.playheadAt(now)); active != 1 {
		t.Fatalf("did not advance to next lyric between polls: %d", active)
	}
	if m.playheadAt(m.statusAt.Add(time.Minute)) != 10375*time.Millisecond {
		t.Fatal("estimated past the next poll")
	}
	m.status.Duration = 10
	if m.playheadAt(now) != 10*time.Second {
		t.Fatal("estimated past the end of the song")
	}
	m.status.Paused = true
	if m.playheadAt(now) != 9875*time.Millisecond {
		t.Fatal("paused lyrics drifted")
	}
	m.status.Paused = false
	next, _ := m.Update(statusMsg(m.status))
	if next.(playerModel).playheadAt(time.Now().Add(time.Second)) != 9875*time.Millisecond {
		t.Fatal("stalled playhead kept advancing")
	}
}

func TestRhythmNoteMotion(t *testing.T) {
	const rows = 12
	const beat = 500 * time.Millisecond
	travel := countIn * beat
	if notePosition(travel, beat, rows) != 0 || notePosition(perfectWindow, beat, rows) != 8*rows {
		t.Fatal("note did not travel from the top to the pad")
	}
	// Align the keys with the nearest row while allowing sub-row movement.
	last := 0
	for left := travel; left > perfectWindow; left -= frameInterval {
		pos := notePosition(left, beat, rows)
		if pos < last || pos-last > 1 || pos > (rows-1)*8 {
			t.Fatalf("jumped from %d to %d before the judgement window", last, pos)
		}
		last = pos
	}
}
