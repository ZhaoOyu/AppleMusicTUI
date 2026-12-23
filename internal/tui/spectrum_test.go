package tui

import (
	"math"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/kuzhienterprises/AppleMusicTUI/internal/visualizer"
)

type scopeMonitor struct {
	fixedMonitor
	samples visualizer.Waveform
}

func (s scopeMonitor) Waveform() visualizer.Waveform { return s.samples }

func spectrumModel() playerModel {
	m := testModel(100, 30)
	monitor := scopeMonitor{fixedMonitor: fixedMonitor{bands: m.bands}}
	for i := range monitor.samples {
		monitor.samples[i] = .3 * math.Sin(float64(i)*.2)
	}
	m.monitor = monitor
	for i := 0; i < historyFrames+3; i++ {
		m.updateSpectrum(testBands(), monitor)
	}
	return m
}

func TestSpectrumStyleKeysKeepOneClock(t *testing.T) {
	m := spectrumModel()
	for _, step := range []struct {
		key   string
		style SpectrumStyle
	}{{",", scope}, {".", bars}, {"V", wings}, {"4", peaks}, {"5", trace}, {"6", waterfall}, {"3", mirror}, {"7", scope}, {"1", bars}} {
		next, cmd := m.Update(press(step.key))
		got := next.(playerModel)
		if got.style != step.style || cmd != nil || got.spectrumEpoch != m.spectrumEpoch || got.history != m.history || got.status != m.status {
			t.Fatalf("key %q changed playback or restarted sampling (style %s)", step.key, got.style)
		}
		if !strings.Contains(got.headerLine(72), step.style.label()) {
			t.Fatalf("no label for %q", step.key)
		}
		m = got
	}
	off, _ := m.Update(press("v"))
	restored, cmd := off.Update(press("6"))
	m = restored.(playerModel)
	if cmd == nil || !m.showSpectrum || m.style != waterfall || m.history != nil {
		t.Fatal("selecting a style from hidden did not restart cleanly")
	}
	if _, cmd = m.Update(spectrumTick(0)); cmd != nil {
		t.Fatal("a stale tick started a second sampling loop")
	}
	again, _ := m.Update(tea.KeyMsg{Type: tea.KeyF8})
	on, _ := again.Update(press("v"))
	if on.(playerModel).style != waterfall {
		t.Fatal("show/hide lost the selected style")
	}
}

func TestSpectrumKeysRespectOtherPanels(t *testing.T) {
	m := testModel(80, 24)
	m.search = searchState{open: true, editing: true}
	for _, key := range []string{"7", ",", ".", "V"} {
		next, _ := m.Update(press(key))
		m = next.(playerModel)
	}
	if m.style != bars || m.search.query != "7,.V" {
		t.Fatalf("search keys were intercepted: %q", m.search.query)
	}
	m.search = searchState{}
	game, _ := m.Update(press("g"))
	game, _ = game.Update(press("3"))
	if game.(playerModel).style != bars || game.(playerModel).game == nil {
		t.Fatal("game keys changed the spectrum")
	}
	m.monitor, m.showSpectrum = nil, false
	for _, key := range []string{"v", "7", "."} {
		next, cmd := m.Update(press(key))
		m = next.(playerModel)
		if cmd != nil || m.showSpectrum || m.style != bars {
			t.Fatal("disabled capture was re-enabled")
		}
	}
}

func TestSpectrumModesAreDistinctAndFit(t *testing.T) {
	m := spectrumModel()
	seen := map[string]string{}
	for i, name := range spectrumNames {
		m.style = SpectrumStyle(i)
		shape := strings.Join(m.spectrumGrid(50, 5, 2), "\n")
		if strings.TrimSpace(shape) == "" || seen[shape] != "" {
			t.Fatalf("%s was blank or duplicated %s", name, seen[shape])
		}
		seen[shape] = name
		for _, size := range [][2]int{{1, 1}, {32, 2}, {37, 5}, {48, 6}, {72, 2}} {
			rows := m.spectrumGrid(size[0], size[1], 2)
			if len(rows) != size[1] {
				t.Fatalf("%s height: %v", name, size)
			}
			for _, row := range rows {
				if cellWidth(row) != size[0] {
					t.Fatalf("%s width: %v %q", name, size, row)
				}
			}
		}
		for _, size := range [][2]int{{100, 30}, {80, 24}, {70, 20}, {60, 18}, {46, 14}, {40, 14}} {
			m.width, m.height = size[0], size[1]
			lines := viewLines(m.View())
			if len(lines) > m.height {
				t.Fatalf("%s overflowed %v", name, size)
			}
			for _, line := range lines {
				if cellWidth(line) > m.width {
					t.Fatalf("%s wrapped at %v: %q", name, size, line)
				}
			}
		}
	}
}

func TestSpectrumHistoryAndSymmetry(t *testing.T) {
	m := testModel(100, 30)
	for i := 0; i < int((waterfallColumn+frameInterval/2)/frameInterval); i++ {
		m.updateSpectrum([]float64{1, 0}, nil)
	}
	m.updateSpectrum([]float64{0, 1}, nil)
	m.style = waterfall
	rows := m.spectrumGrid(3, 2, 1)
	if rows[0] != "  █" || rows[1] != " █ " {
		t.Fatalf("time must increase to the right, frequency upwards: %q", rows)
	}
	if got := m.peakLevels(); got[0] != 1 || got[1] != 1 {
		t.Fatalf("peaks not held: %v", got)
	}
	m.style = wings
	m.updateSpectrum([]float64{1, 0}, nil)
	if got := m.spectrumGrid(4, 1, 1)[0]; got != " ██ " {
		t.Fatalf("expected centre bass: %q", got)
	}
	m.style = mirror
	m.updateSpectrum([]float64{.5}, nil)
	if got := strings.Join(m.spectrumGrid(1, 2, 1), ""); got != "▄▀" {
		t.Fatalf("expected vertical mirror: %q", got)
	}
	for i := 0; i < historyFrames; i++ {
		m.updateSpectrum([]float64{0, 0}, nil)
	}
	for i, name := range spectrumNames {
		m.style = SpectrumStyle(i)
		if got := strings.TrimSpace(strings.Join(m.spectrumGrid(50, 5, 2), "")); got != "" {
			t.Fatalf("%s drew a signal after silence: %s", name, got)
		}
	}
}

func TestSpectrumClearsOldFrames(t *testing.T) {
	for _, action := range []string{"pause", "seek", "skip", "game", "lyrics", "hide"} {
		m := spectrumModel()
		m.style = waterfall
		var msg tea.Msg
		switch action {
		case "pause", "seek", "skip":
			status := m.status
			if action == "pause" {
				status.Paused = true
			}
			if action == "seek" {
				status.Position += 5
			}
			if action == "skip" {
				status.Index++
			}
			msg = statusMsg(status)
		case "game":
			msg = press("g")
		case "lyrics":
			m.showLyrics = true
			msg = spectrumTick(0)
		case "hide":
			msg = press("v")
		}
		next, _ := m.Update(msg)
		m = next.(playerModel)
		if m.style != waterfall || m.history != nil || m.wave != nil || m.bands != nil {
			t.Fatalf("%s lost the style or retained stale signal", action)
		}
	}
}

func TestSpectrumAllStylesUseCoverPalette(t *testing.T) {
	before := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(before)
	m := spectrumModel()
	m.palette = buildPalette("#123456", "#123456", paletteSteps)
	for i, name := range spectrumNames {
		m.style = SpectrumStyle(i)
		lines := m.bodyColumn(maxContentWidth, true, artRows)
		if len(lines) != artRows || !strings.Contains(lines[2], m.currentTrack().Title) {
			t.Fatalf("metadata moved with %s", name)
		}
		if !strings.Contains(strings.Join(lines[5:], ""), "18;52;86") {
			t.Fatalf("%s did not use cover colour", name)
		}
	}
}

func TestSpectrumStyleFlags(t *testing.T) {
	var style SpectrumStyle
	for i, name := range spectrumNames {
		for _, key := range []string{strings.ToUpper(name), itoa(i + 1)} {
			if err := style.Set(key); err != nil || style != SpectrumStyle(i) || style.String() != strings.ToLower(name) {
				t.Fatalf("style %q: %v", key, err)
			}
		}
	}
	for _, bad := range []string{"0", "8", "off", "fake", ""} {
		if style.Set(bad) == nil {
			t.Fatalf("accepted invalid style %q", bad)
		}
	}
}

func TestSmallSpectrumChangesRemainVisible(t *testing.T) {
	// Neither change crosses a whole row. The terminal should still have
	// a new edge or peak to draw instead of repeating the previous frame.
	for _, style := range []SpectrumStyle{mirror, peaks} {
		m := testModel(80, 24)
		m.style = style
		m.updateSpectrum([]float64{.26}, nil)
		before := strings.Join(m.spectrumGrid(1, 4, 1), "")
		m.updateSpectrum([]float64{.35}, nil)
		if after := strings.Join(m.spectrumGrid(1, 4, 1), ""); before == after {
			t.Fatalf("%s lost sub-row motion: %q", style, before)
		}
	}
}
