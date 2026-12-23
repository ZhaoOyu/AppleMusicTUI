package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/kuzhienterprises/AppleMusicTUI/internal/lyrics"
	"github.com/kuzhienterprises/AppleMusicTUI/internal/player"
)

func TestCoverSpectrumAlignment(t *testing.T) {
	m := testModel(100, 30)
	m.bands = fullBands()
	for _, album := range []string{"Third row", ""} {
		m.tracks[0].Album = album
		rows := m.bodyColumn(maxContentWidth, true, artRows)
		if len(rows) != artRows || !strings.Contains(rows[artRows-1], "█") {
			t.Fatalf("bottom misaligned: %q", rows)
		}
		metadata := 2
		if album != "" {
			metadata++
		}
		first := (artRows-metadata-1-spectrumRows)/2 + metadata
		for y, row := range rows {
			if strings.Contains(row, "█") != (y >= first) {
				t.Fatalf("row %d overlaps text or leaves a gap: %q", y, row)
			}
		}
	}
	off, _ := m.Update(tea.KeyMsg{Type: tea.KeyF8})
	if off.(playerModel).showSpectrum {
		t.Fatal("F8 failed to toggle spectrum")
	}
	on, _ := off.Update(press("v"))
	if _, cmd := on.Update(spectrumTick(0)); cmd != nil {
		t.Fatal("stale frame started another sampling loop")
	}
}

func TestSpectrumClearsOldFrames(t *testing.T) {
	for _, action := range []string{"pause", "seek", "skip", "lyrics", "hide"} {
		m := testModel(100, 30)
		var msg tea.Msg
		switch action {
		case "pause", "seek", "skip":
			status := m.status
			switch action {
			case "pause":
				status.Paused = true
			case "seek":
				status.Position += 5
			case "skip":
				status.Index++
			}
			msg = statusMsg(status)
		case "lyrics":
			m.showLyrics = true
			msg = spectrumTick(0)
		case "hide":
			msg = press("v")
		}
		next, _ := m.Update(msg)
		if next.(playerModel).bands != nil {
			t.Fatalf("%s retained stale signal", action)
		}
	}
}

func TestSpectrumUsesCoverPalette(t *testing.T) {
	before := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(before)
	m := testModel(100, 30)
	m.palette = buildPalette("#123456", "#123456", paletteSteps)
	lines := m.bodyColumn(maxContentWidth, true, artRows)
	if len(lines) != artRows || !strings.Contains(lines[2], m.currentTrack().Title) {
		t.Fatal("metadata moved")
	}
	if !strings.Contains(strings.Join(lines[5:], ""), "18;52;86") {
		t.Fatal("bars did not use cover colour")
	}
}

type rejectedSkip struct{ stubEngine }

func (*rejectedSkip) Previous(context.Context) error { return errors.New("skip unavailable") }

func TestRejectedPreviousIsNotFatal(t *testing.T) {
	m := testModel(100, 30)
	m.engine = &rejectedSkip{}
	m.status.Index = 1
	_, cmd := m.handleKey(press("p"))
	if cmd == nil {
		t.Fatal("no previous command")
	}
	next, after := m.Update(cmd())
	if after != nil || next.(playerModel).err != nil {
		t.Fatal("transport error quit the TUI")
	}
}

func TestNewLyricsRequestSupersedesPendingTrack(t *testing.T) {
	m := testModel(100, 30)
	m.tracks[0].ID, m.tracks[1].ID = "one", "two"
	m.showLyrics = true
	m.lyricRequest = "one"
	m.lyricsLoading = true
	m.lyricist = func(context.Context, player.Track) (*lyrics.Doc, error) { return testLyrics(), nil }
	next, cmd := m.Update(statusMsg{Index: 1, Position: 1})
	if !containsLyricsRequest(cmd) {
		t.Fatal("stale request blocked new lyrics")
	}
	next, _ = next.Update(lyricsMsg{trackID: "one", doc: testLyrics()})
	m = next.(playerModel)
	if m.lyrics != nil || m.lyricRequest != "two" || !m.lyricsLoading {
		t.Fatal("stale response replaced current lookup")
	}
}

func TestUpcomingLyricsAndUntimedPaging(t *testing.T) {
	m := testModel(100, 30)
	before := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(before)
	m.showLyrics = true
	m.lyrics = &lyrics.Doc{Synced: true, Lines: []lyrics.Line{
		{Start: time.Second, Text: "past"},
		{Start: 2 * time.Second, Text: "current"},
		{Start: 3 * time.Second, Text: "future"},
	}}
	m.status.Position = 2.5
	rows := m.lyricsBody(18, 3)
	for i, row := range rows {
		if strings.Contains(row, "158;158;158") != (i == 2) {
			t.Fatalf("incorrect gray for %q", row)
		}
	}
	m.lyrics.Synced = false
	next, _ := m.Update(press("]"))
	m = next.(playerModel)
	if !strings.Contains(m.lyricsBody(18, 2)[0], "future") {
		t.Error("could not page untimed text")
	}
}

func TestReturningToTrackWhileLyricsPending(t *testing.T) {
	m := testModel(100, 30)
	m.tracks[0].ID, m.tracks[1].ID = "one", "two"
	m.showLyrics = true
	m.lyrics, m.lyricsTrack = testLyrics(), "one"
	m.lyricist = func(context.Context, player.Track) (*lyrics.Doc, error) { return testLyrics(), nil }
	next, _ := m.Update(statusMsg{Index: 1, Position: 1})
	next, _ = next.Update(statusMsg{Index: 0, Position: 1})
	if next.(playerModel).lyricRequest != "one" {
		t.Error("returning to a discarded document did not reload it")
	}
}
