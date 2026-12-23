package tui

import (
	"fmt"
	"hash/crc32"
	"strings"
	"time"
)

const (
	rhythmKeys    = "dfjk"
	roundNotes    = 32
	countIn       = 4
	perfectWindow = 65 * time.Millisecond
	hitWindow     = 145 * time.Millisecond
	defaultBPM    = 110
)

// Each bar visits all four lanes. The song selects the later bars, so a
// replay has the same chart and the first four notes always teach the keys.
var rhythmBars = [...]string{"dfjk", "jfkd", "kdjf", "fjdk", "kjfd", "djfk", "fkdj", "jkdf"}

type rhythmGame struct {
	click                 *metronome
	practiceBPM           int
	chart                 string
	last                  time.Time
	elapsed               time.Duration // active time, excluding pauses
	detector              beatDetector
	taps                  []time.Duration
	source                string
	period, due           time.Duration // due is the next unjudged note
	correction            time.Duration // phase adjustment reserved for the following note
	perfect, good, missed int
	combo, best           int
	feedback              string
	feedbackAt            time.Duration
}

func newRhythm(song string, practiceBPM int, now time.Time) *rhythmGame {
	g := &rhythmGame{last: now, practiceBPM: practiceBPM, chart: rhythmBars[0]}
	seed := crc32.ChecksumIEEE([]byte(song))
	for len(g.chart) < roundNotes {
		g.chart += rhythmBars[seed%uint32(len(rhythmBars))]
		seed >>= 3
	}
	return g
}

func (g *rhythmGame) judged() int { return g.perfect + g.good + g.missed }
func (g *rhythmGame) done() bool  { return g.judged() == roundNotes }
func (g *rhythmGame) score() int  { return 100*g.perfect + 60*g.good }

func (g *rhythmGame) accuracy() int {
	return (g.score() + g.judged()/2) / max(1, g.judged())
}

func (g *rhythmGame) grade() string {
	switch a := g.accuracy(); {
	case a >= 95:
		return "S"
	case a >= 85:
		return "A"
	case a >= 70:
		return "B"
	case a >= 50:
		return "C"
	default:
		return "D"
	}
}

func (g *rhythmGame) start(source string, period time.Duration) {
	g.source, g.period, g.due = source, period, g.elapsed+countIn*period
	g.perfect, g.good, g.missed, g.combo, g.best = 0, 0, 0, 0, 0
	g.feedback, g.taps, g.correction = "", nil, 0
}

func (g *rhythmGame) roundTime() time.Duration {
	return g.elapsed - g.due + time.Duration(countIn+g.judged())*g.period
}

// Measure the keyboard event itself, not the last animation frame. A late
// frame can expire several notes but a single input can only claim one.
func (g *rhythmGame) advance(now time.Time, frozen bool) {
	dt := now.Sub(g.last)
	g.last = now
	if frozen || dt <= 0 {
		return
	}
	if g.click != nil && g.period > 0 {
		// A hit may be early. Let the last click finish on the results screen.
		from := g.roundTime()
		end := (countIn+roundNotes-1)*g.period + clickLength
		if from < end {
			g.click.play(from, min(dt, end-from), g.period)
		}
	}
	g.elapsed += dt
	for g.period > 0 && !g.done() && g.elapsed > g.due+hitWindow {
		g.judge("MISS")
	}
}

func (g *rhythmGame) judge(result string) {
	delta := g.elapsed - g.due
	g.feedback, g.feedbackAt = result, g.elapsed
	if result == "MISS" {
		g.combo = 0
		g.missed++
	} else {
		g.combo++
		g.best = max(g.best, g.combo)
		if result == "PERFECT" {
			g.perfect++
		} else {
			g.good++
		}
		g.feedback += fmt.Sprintf("  %+d ms", delta.Milliseconds())
	}
	g.due += g.period + g.correction
	g.correction = 0
}

func (g *rhythmGame) key(key string) {
	switch key {
	case "enter":
		if g.period == 0 {
			if g.practiceBPM > 0 {
				g.start("PRACTICE", time.Minute/time.Duration(g.practiceBPM))
			} else {
				g.start("FIXED", time.Minute/defaultBPM)
			}
		}
	case "r":
		if g.period == 0 {
			g.taps, g.detector = nil, beatDetector{}
			return
		}
		// Keep the song's phase even when restarting between beats.
		remaining := (g.due - g.elapsed) % g.period
		g.start(g.source, g.period)
		if g.practiceBPM == 0 {
			g.due += remaining
		}
	case "t":
		if g.practiceBPM != 0 {
			return
		}
		if len(g.taps) == 0 {
			g.start("", 0)
		}
		g.taps = appendBeat(g.taps, g.elapsed)
		if period := steadyPeriod(g.taps); period > 0 {
			g.start("TAP", period)
		}
	default:
		if g.period == 0 || g.done() || len(key) != 1 || !strings.Contains(rhythmKeys, key) {
			return
		}
		distance := (g.elapsed - g.due).Abs()
		switch {
		case distance > hitWindow:
			g.feedback, g.feedbackAt = "EARLY", g.elapsed
		case key[0] != g.chart[g.judged()]:
			g.judge("MISS")
		case distance <= perfectWindow:
			g.judge("PERFECT")
		default:
			g.judge("GOOD")
		}
	}
}

// Track the rising energy of the bass and low mids in the existing FFT.
// Silence, a sustained tone or isolated attacks should never launch a round.
type beatDetector struct {
	previous []float64
	mean     float64
	beats    []time.Duration
}

func (d *beatDetector) attack(now time.Duration, bands []float64) bool {
	previous := d.previous
	d.previous = bands
	if len(previous) != len(bands) || len(bands) == 0 {
		return false
	}
	var flux float64
	n := min(12, len(bands))
	for i, v := range bands[:n] {
		flux += max(v-previous[i], 0)
	}
	flux /= float64(n)
	threshold := max(.025, d.mean*2.4)
	d.mean += (flux - d.mean) * .09
	if flux < threshold || (len(d.beats) > 0 && now-d.beats[len(d.beats)-1] < 275*time.Millisecond) {
		return false
	}
	d.beats = appendBeat(d.beats, now)
	return true
}

func appendBeat(beats []time.Duration, now time.Duration) []time.Duration {
	if n := len(beats); n > 0 {
		if gap := now - beats[n-1]; gap < 275*time.Millisecond || gap > 1050*time.Millisecond {
			beats = nil
		}
	}
	if len(beats) == 4 {
		beats = beats[1:]
	}
	return append(beats, now)
}

// Require three similar intervals. Allow a little frame jitter at the
// boundaries but keep the scoring windows disjoint even at maximum speed.
func steadyPeriod(beats []time.Duration) time.Duration {
	if len(beats) < 4 {
		return 0
	}
	period := (beats[3] - beats[0]) / 3
	for i := 1; i < 4; i++ {
		if (beats[i] - beats[i-1] - period).Abs() > max(65*time.Millisecond, period/6) {
			return 0
		}
	}
	return min(time.Second, max(300*time.Millisecond, period))
}

func (g *rhythmGame) listen(bands []float64) {
	if !g.detector.attack(g.elapsed, bands) {
		return
	}
	period := steadyPeriod(g.detector.beats)
	if g.period == 0 {
		if period > 0 {
			g.start("AUTO", period)
		}
		return
	}
	// Pull toward nearby beats slowly. Ignore unrelated subdivisions and
	// never move a note while the player is inside its judgement window.
	phase := (g.elapsed - g.due) % g.period
	if phase < -g.period/2 {
		phase += g.period
	}
	if phase.Abs() <= 90*time.Millisecond {
		// Keep the minimum gap above twice the hit window, even at 200 BPM.
		shift := max(phase/4, 2*hitWindow+time.Millisecond-g.period)
		if g.due-g.elapsed > hitWindow {
			g.due += shift
		} else {
			g.correction = shift
		}
		if period > 0 && (period-g.period).Abs() < g.period/8 {
			g.period += (period - g.period) / 5
		}
	}
}
