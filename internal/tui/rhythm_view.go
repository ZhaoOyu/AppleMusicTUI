package tui

import (
	"fmt"
	"strings"
	"time"
)

func (m playerModel) rhythmView() string {
	if !m.rhythmFits() {
		return m.centre(fitLine("Enlarge to 42x16 · Esc back", max(1, m.width)))
	}
	g := m.game
	width := min(maxContentWidth, m.width-6)
	height := min(26, m.height-frameChrome)
	tint := m.accentStyle().Bold(true)
	title := m.currentTrack().Label()
	mode := "LIVE"
	if g.practiceBPM > 0 {
		mode = fmt.Sprintf("PRACTICE   %d BPM", g.practiceBPM)
		title = "Offline practice  ·  Visual only"
		if g.click.active() {
			title = "Offline practice  ·  Metronome"
		}
	} else if g.period > 0 {
		mode = fmt.Sprintf("%s   %d BPM", g.source, (time.Minute+g.period/2)/g.period)
	}
	pulse := ""
	if g.period > 0 && !g.done() {
		// Use the beat position, independent of how early a key was hit.
		step := int(g.roundTime()/g.period) % 4
		dots := []string{"○", "○", "○", "○"}
		dots[(step+4)%4] = "●"
		pulse = tint.Render(strings.Join(dots, " "))
	}
	header, _ := spread(tint.Render("♫  RHYTHM"), pulse, valueStyle.Render(mode), width)
	combo := fmt.Sprintf("Combo %dx", g.combo)
	if width < 40 {
		combo = fmt.Sprintf("%dx", g.combo)
	}
	score, _ := spread(titleStyle.Render(fmt.Sprintf("Score %04d", g.score())),
		tint.Render(combo), valueStyle.Render(fmt.Sprintf("%d%%   %02d/%d", g.accuracy(), g.judged(), roundNotes)), width)
	lines := []string{header, artistStyle.Render(clip(title, width)), score}
	if height >= 16 {
		filled := g.judged() * width / roundNotes
		lines = append(lines, tint.Render(strings.Repeat("━", filled))+dimStyle.Render(strings.Repeat("─", width-filled)))
	}
	if height >= 20 {
		lines = append(lines, "")
	}

	hints := "t tempo   space pause   r retry   esc back"
	if width < cellWidth(hints) {
		hints = "t tap  space pause  r retry  esc"
	}
	if g.practiceBPM > 0 {
		hints = "space pause   r retry   esc quit"
	}
	rows := height - len(lines) - 3
	var board []string
	var feedback string
	switch {
	case g.done():
		board = []string{
			"ROUND COMPLETE   ·   " + g.grade(),
			fmt.Sprintf("Perfect %d   Good %d   Miss %d", g.perfect, g.good, g.missed),
			fmt.Sprintf("Best combo %dx   Accuracy %d%%", g.best, g.accuracy()),
		}
		feedback = "Press r to play again"
	case g.practiceBPM == 0 && (m.engine == nil || m.status.Finished):
		board = []string{"Waiting for playback"}
		feedback = "Esc to return to the player"
	case m.status.Paused:
		board = []string{"PAUSED", "Press space to resume"}
	case g.period == 0:
		switch {
		case g.practiceBPM > 0:
			board = []string{"FOUR LANES   ·   32 NOTES", "Press D F J K as each note lands", "Enter to start"}
			feedback = "Four beats to count in"
		case len(g.taps) > 0:
			prompt := fmt.Sprintf("Keep a steady beat   %d/4", len(g.taps))
			if len(g.taps) == 4 {
				prompt = "Uneven timing · keep tapping"
			}
			board = []string{"TAP TEMPO", prompt, "r to reset"}
			feedback = "Tap t in time with the song"
		default:
			listening := "Listening for a steady beat" + strings.Repeat(".", int(g.elapsed/(350*time.Millisecond))%4)
			if m.monitor == nil {
				listening = "No audio monitor"
			} else if c, ok := m.monitor.(interface{ Captured() bool }); ok && g.elapsed > time.Second && !c.Captured() {
				listening = "Waiting for audio"
			}
			board = []string{listening, "Tap t four times with the music", fmt.Sprintf("Enter for a fixed %d BPM", defaultBPM)}
			feedback = "Press D F J K as each note lands"
		}
	default:
		if g.feedback != "" && g.elapsed-g.feedbackAt < min(420*time.Millisecond, g.period*3/4) {
			feedback = g.feedback
		} else if g.judged() == 0 {
			left := (g.due - g.elapsed + g.period - 1) / g.period
			feedback = fmt.Sprintf("Get ready   ·   %d", left)
			if left <= 0 {
				feedback = "HIT"
			}
		} else {
			feedback = fmt.Sprintf("Combo %dx    Best %dx", g.combo, g.best)
		}
	}

	if board != nil {
		top := (rows - len(board)) / 2
		for row := 0; row < rows; row++ {
			line := ""
			if i := row - top; i >= 0 && i < len(board) {
				style := valueStyle
				if i == 0 {
					style = titleStyle
				} else if i == len(board)-1 {
					style = tint
				}
				line = style.Render(centreIn(board[i], width))
			}
			lines = append(lines, line)
		}
	} else {
		for row := 0; row < rows; row++ {
			lines = append(lines, m.laneRow(width, rows, row))
		}
	}
	style := tint
	if feedback == "MISS" {
		style = errorStyle
	}
	lines = append(lines, m.laneRow(width, rows, rows), style.Render(centreIn(feedback, width)), helpStyle.Render(centreIn(hints, width)))
	return m.centre(m.frame(lines, width))
}

// The same time-to-hit drives the chart and judgement. Four beats are
// visible, regardless of the terminal's height or the selected tempo.
func (m playerModel) laneRow(width, rows, row int) string {
	g := m.game
	laneWidth := min(13, (width-1)/4)
	var out strings.Builder
	out.WriteString(strings.Repeat(" ", (width-4*laneWidth-1)/2))
	var note byte
	if g.period > 0 && !g.done() && !m.rhythmFrozen() {
		for i := g.judged(); i < roundNotes; i++ {
			until := g.due - g.elapsed + time.Duration(i-g.judged())*g.period
			if until > countIn*g.period {
				break
			}
			distance := 0
			if until > perfectWindow {
				distance = max(1, int((until*time.Duration(rows)+2*g.period)/(countIn*g.period)))
			}
			if row == rows-distance {
				note = g.chart[i]
				break
			}
		}
	}
	for i := range len(rhythmKeys) {
		style := m.columnStyle(i, len(rhythmKeys)-1).Bold(true)
		key := strings.ToUpper(rhythmKeys[i : i+1])
		rail, text := "│", dimStyle.Render(centreIn("·", laneWidth-1))
		if row == rows {
			rail = "┼"
			flash := g.combo > 0 && !g.done() && g.feedback != "EARLY" && g.elapsed-g.feedbackAt < 125*time.Millisecond
			if flash && g.chart[g.judged()-1] == rhythmKeys[i] {
				style = style.Reverse(true)
			}
			text = style.Render(centreIn("─[ "+key+" ]─", laneWidth-1))
		}
		if rhythmKeys[i] == note {
			symbol := " ▰ " + key + " ▰ "
			if row == rows {
				symbol = "▶ " + key + " ◀"
			}
			pad := (laneWidth - 1 - cellWidth(symbol)) / 2
			text = strings.Repeat(" ", pad) + style.Reverse(true).Render(symbol)
		}
		out.WriteString(dimStyle.Render(rail))
		out.WriteString(padRight(text, laneWidth-1))
	}
	out.WriteString(dimStyle.Render("│"))
	return out.String()
}
