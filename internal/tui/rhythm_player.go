package tui

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/kuzhienterprises/AppleMusicTUI/internal/player"
)

type rhythmTick uint

func rhythmFrame(epoch uint) tea.Cmd {
	return tea.Tick(25*time.Millisecond, func(time.Time) tea.Msg { return rhythmTick(epoch) })
}

func (m playerModel) rhythmFits() bool { return m.width >= 42 && m.height >= 16 }

func (m playerModel) rhythmFrozen() bool {
	return !m.rhythmFits() || m.status.Paused || (m.game.practiceBPM == 0 && (m.engine == nil || m.status.Finished))
}

func (m playerModel) stepRhythm(now time.Time) {
	g := m.game
	frozen := m.rhythmFrozen()
	g.advance(now, frozen)
	if frozen || g.done() {
		return
	}
	if m.monitor != nil && len(g.taps) == 0 && (g.source == "" || g.source == "AUTO") {
		g.listen(m.monitor.Bands())
	}
}

// Engine polls must keep running behind the game. Follow the real pause
// state and discard the old song's timing after a skip or a seek.
func (m *playerModel) rhythmStatus(previous player.Status, now time.Time) {
	next := m.status
	if next.Index != previous.Index || next.Position < previous.Position-1 || next.Position > previous.Position+3 {
		m.game = newRhythm(m.currentTrack().Label(), 0, now)
	} else if next.Paused != previous.Paused || previous.Finished {
		m.game.last = now
		m.game.detector = beatDetector{}
	}
}

func (m playerModel) openRhythm() (tea.Model, tea.Cmd) {
	// One sampler owns the monitor at a time, even across rapid g/esc.
	m.spectrumEpoch++
	m.resetSpectrum()
	m.game = newRhythm(m.currentTrack().Label(), 0, time.Now())
	return m, tea.Batch(tea.ClearScreen, rhythmFrame(m.spectrumEpoch))
}

func (m playerModel) rhythmKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := strings.ToLower(msg.String())
	g := m.game
	switch key {
	case "esc", "g", "q":
		if g.practiceBPM > 0 {
			return m, tea.Quit
		}
		m.game = nil
		m.spectrumEpoch++
		if m.showSpectrum && m.monitor != nil {
			return m, tea.Batch(tea.ClearScreen, sampleSpectrum(m.spectrumEpoch))
		}
		return m, tea.ClearScreen
	case "ctrl+c":
		return m, tea.Quit
	case " ", "n", "p", "up", "down", "left", "right":
		if g.practiceBPM == 0 {
			// Reuse the player's skip guards and asynchronous controls.
			if key == " " && m.engine != nil {
				g.advance(time.Now(), m.rhythmFrozen())
				m.status.Paused = !m.status.Paused
			}
			return m.transportKey(msg)
		}
		if key == " " && g.period > 0 && !g.done() {
			g.advance(time.Now(), m.rhythmFrozen())
			m.status.Paused = !m.status.Paused
		}
	default:
		if !m.rhythmFrozen() && !msg.Paste {
			g.advance(time.Now(), false)
			g.key(key)
		}
	}
	return m, nil
}
