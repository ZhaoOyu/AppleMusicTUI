package tui

import (
	"fmt"
	"math"
	"strings"

	"github.com/kuzhienterprises/AppleMusicTUI/internal/visualizer"
)

// SpectrumStyle is also the CLI flag value. Its zero value preserves the
// original bars. Names, on-screen numbers and keyboard order stay together.
type SpectrumStyle uint8

const (
	bars SpectrumStyle = iota
	wings
	mirror
	peaks
	trace
	waterfall
	scope
)

var spectrumNames = [...]string{"Bars", "Wings", "Mirror", "Peaks", "Trace", "Waterfall", "Scope"}

func (s SpectrumStyle) String() string { return strings.ToLower(spectrumNames[s]) }
func (s SpectrumStyle) Type() string   { return "style" }
func (s SpectrumStyle) label() string  { return fmt.Sprintf("%d %s", s+1, spectrumNames[s]) }

func (s *SpectrumStyle) Set(value string) error {
	for i, name := range spectrumNames {
		if strings.EqualFold(value, name) || value == itoa(i+1) {
			*s = SpectrumStyle(i)
			return nil
		}
	}
	return fmt.Errorf("choose 1–%d or one of %s", len(spectrumNames), strings.Join(spectrumNames[:], ", "))
}

func (m *playerModel) chooseSpectrum(key string) bool {
	n := len(spectrumNames)
	switch key {
	case ",":
		m.style = SpectrumStyle((int(m.style) + n - 1) % n)
	case ".", "V":
		m.style = SpectrumStyle((int(m.style) + 1) % n)
	default:
		if len(key) != 1 || key[0] < '1' || int(key[0]-'1') >= n {
			return false
		}
		m.style = SpectrumStyle(key[0] - '1')
	}
	return true
}

// Only FFT levels are kept in the history. Its newest column is on the
// right. A redraw or style change never moves the history forward.
type spectrumHistory struct {
	frames [maxContentWidth][]float64
	head   int
}

type waveformSource interface {
	Waveform() visualizer.Waveform
}

func (m *playerModel) updateSpectrum(levels []float64, source waveformSource) {
	if m.history == nil {
		m.history = &spectrumHistory{}
	}
	h := m.history
	h.head = (h.head + 1) % len(h.frames)
	h.frames[h.head] = levels
	m.bands = levels
	m.wave = nil
	if source != nil {
		samples := source.Waveform()
		m.wave = samples[:]
	}
}

func (m *playerModel) resetSpectrum() {
	m.history, m.bands, m.wave = nil, nil, nil
}

func (m playerModel) frameAgo(age int) []float64 {
	if age == 0 {
		return m.bands
	}
	h := m.history
	if h == nil || age >= len(h.frames) {
		return nil
	}
	return h.frames[(h.head+len(h.frames)-age)%len(h.frames)]
}

// Hold peaks for four frames, then let them fall over the next twelve.
func (m playerModel) peakLevels() []float64 {
	held := append([]float64(nil), m.bands...)
	for age := 1; age < 16; age++ {
		levels := m.frameAgo(age)
		if len(levels) != len(held) {
			break
		}
		decay := float64(max(0, age-4)) / 12
		for i, level := range levels {
			held[i] = max(held[i], level-decay)
		}
	}
	return held
}

func (m playerModel) spectrumGrid(width, height, stride int) []string {
	if width <= 0 || height <= 0 {
		return nil
	}
	switch m.style {
	case trace, scope:
		return m.curve(width, height)
	case waterfall:
		return m.waterfallLines(width, height)
	}

	stride = max(1, stride)
	if m.style == wings || m.style == mirror {
		stride = 1
	}
	columns := (width + stride - 1) / stride
	rows := make([]strings.Builder, height)
	steps := height * len(spectrumBlocks)
	var held []float64
	if m.style == peaks {
		held = m.peakLevels()
	}
	for x := 0; x < width; x++ {
		if x%stride != 0 {
			for y := range rows {
				rows[y].WriteByte(' ')
			}
			continue
		}
		level := bandAt(m.bands, x/stride, columns)
		if m.style == wings {
			// The two halves share the same bass bins at the centre.
			half := (width + 1) / 2
			level = bandAt(m.bands, half-1-min(x, width-1-x), half)
		}
		style := m.columnStyle(x, width)
		filled := clampInt(int(level*float64(steps)+.5), 0, steps)
		peak := 0
		if held != nil {
			peak = int(bandAt(held, x/stride, columns)*float64(height) + .5)
		}
		for y := range rows {
			var glyph rune
			switch m.style {
			case mirror:
				// Half-blocks above and below the midline give odd and even
				// row counts the same vertical symmetry.
				extent := int(level*float64(height) + .5)
				top, bottom := 2*y, 2*y+1
				mask := 0
				if top >= height-extent && top < height+extent {
					mask |= 1
				}
				if bottom >= height-extent && bottom < height+extent {
					mask |= 2
				}
				glyph = [...]rune{0, '▀', '▄', '█'}[mask]
			case peaks:
				switch {
				case height-y == peak:
					glyph = '━'
				case height-y <= int(level*float64(height)+.5):
					glyph = '▪'
				}
			default:
				cell := clampInt(filled-(height-1-y)*len(spectrumBlocks), 0, len(spectrumBlocks))
				if cell > 0 {
					glyph = spectrumBlocks[cell-1]
				}
			}
			if glyph == 0 {
				rows[y].WriteByte(' ')
			} else {
				rows[y].WriteString(style.Render(string(glyph)))
			}
		}
	}
	return spectrumStrings(rows)
}

func spectrumStrings(rows []strings.Builder) []string {
	lines := make([]string, len(rows))
	for y := range rows {
		lines[y] = rows[y].String()
	}
	return lines
}

// Each column represents a 40 ms FFT frame. Pool adjacent frequency bands
// into a row, bass at the bottom. Density remains readable without colour.
func (m playerModel) waterfallLines(width, height int) []string {
	rows := make([]strings.Builder, height)
	shades := [...]string{" ", "·", "░", "▒", "▓", "█"}
	for i := 1; i < len(shades); i++ {
		shades[i] = m.columnStyle(i-1, len(shades)-2).Render(shades[i])
	}
	for x := 0; x < width; x++ {
		levels := m.frameAgo(width - 1 - x)
		for y := range rows {
			start := (height - 1 - y) * len(levels) / height
			end := (height - y) * len(levels) / height
			// Blend in the strongest bin so a narrow tone is visible even
			// when the terminal has room for only two frequency rows.
			var energy, strongest float64
			for _, v := range levels[start:end] {
				energy += v * v
				strongest = max(strongest, v)
			}
			rms := math.Sqrt(energy / float64(max(1, end-start)))
			level := .55*rms + .45*strongest
			shade := clampInt(int(level*6+.25), 0, len(shades)-1)
			rows[y].WriteString(shades[shade])
		}
	}
	return spectrumStrings(rows)
}

// Plot a connected line on a 2 by 4 dot grid in each terminal cell. Trace
// uses the frequency envelope. Scope uses the signed samples from capture.
func (m playerModel) curve(width, height int) []string {
	levels := m.bands
	if m.style == scope {
		levels = m.wave
	}
	var peak float64
	for _, v := range levels {
		peak = max(peak, math.Abs(v))
	}
	if peak < .001 {
		rows := make([]string, height)
		blank := strings.Repeat(" ", width)
		for i := range rows {
			rows[i] = blank
		}
		return rows
	}
	pixels := make([]byte, width*height)
	dots := [2][4]byte{{1, 2, 4, 64}, {8, 16, 32, 128}}
	previous := -1
	for x := 0; x < width*2; x++ {
		v := interpolate(levels, x, width*2)
		if m.style == scope {
			v = .5 + .47*v/max(.12, peak)
		}
		y := clampInt(int((1-v)*float64(4*height-1)+.5), 0, 4*height-1)
		if previous < 0 {
			previous = y
		}
		for j := min(previous, y); j <= max(previous, y); j++ {
			pixels[j/4*width+x/2] |= dots[x%2][j%4]
		}
		previous = y
	}
	rows := make([]strings.Builder, height)
	for pos, bits := range pixels {
		if bits == 0 {
			rows[pos/width].WriteByte(' ')
		} else {
			rows[pos/width].WriteString(m.columnStyle(pos%width, width).Render(string(0x2800 + rune(bits))))
		}
	}
	return spectrumStrings(rows)
}

func bandAt(levels []float64, column, width int) float64 {
	if width <= len(levels) {
		// A narrow view still needs to catch tones between two columns.
		lo, hi := column*len(levels)/width, (column+1)*len(levels)/width
		var peak float64
		for _, v := range levels[lo:hi] {
			peak = max(peak, v)
		}
		return peak
	}
	return interpolate(levels, column, width)
}

func interpolate(values []float64, x, width int) float64 {
	if len(values) == 0 {
		return 0
	}
	position := float64(x) * float64(len(values)-1) / float64(max(1, width-1))
	low := int(position)
	high := min(low+1, len(values)-1)
	weight := position - float64(low)
	return values[low]*(1-weight) + values[high]*weight
}
