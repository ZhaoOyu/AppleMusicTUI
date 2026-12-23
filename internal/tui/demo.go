package tui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/kuzhienterprises/AppleMusicTUI/internal/player"
	"github.com/kuzhienterprises/AppleMusicTUI/internal/visualizer"
)

// SpectrumDemo exercises the same analyser, artwork and layout as playback.
// The generated signal stays in memory and never goes to an audio device.
func SpectrumDemo() error {
	d := demo{fft: visualizer.NewSpectrum(48000)}
	d.card = playerModel{
		tracks: []player.Track{
			{Title: "Afterglow", Artist: "Amber Coast", Album: "Spectrum Demo"},
			{Title: "Tidal Glass", Artist: "North Channel", Album: "Spectrum Demo"},
			{Title: "Violet Sky", Artist: "Lunar Drift", Album: "Spectrum Demo"},
		},
		showSpectrum: true, width: 90, height: 24,
	}
	d.change(0)
	_, err := tea.NewProgram(d, tea.WithAltScreen()).Run()
	return err
}

type demo struct {
	card   playerModel
	fft    *visualizer.Spectrum
	offset int
}

func (d *demo) change(delta int) {
	c := &d.card
	c.status.Index = (c.index() + len(c.tracks) + delta) % len(c.tracks)
	skies := []color.RGBA{{216, 81, 73, 255}, {25, 150, 172, 255}, {134, 86, 191, 255}}
	img := image.NewRGBA(image.Rect(0, 0, artColumns, artRows*2))
	for y := 0; y < artRows*2; y++ {
		for x := 0; x < artColumns; x++ {
			col := skies[c.index()]
			if math.Hypot(float64(x-10), float64(y-8)) < 4 {
				col = color.RGBA{255, 218, 144, 255}
			}
			if float64(y) > 13+2*math.Sin(float64(x)*.32) {
				col = color.RGBA{col.R / 3, col.G / 3, col.B / 3, 255}
			}
			img.SetRGBA(x, y, col)
		}
	}
	next, _ := c.Update(artMsg{img: img})
	d.card = next.(playerModel)
}

func (d demo) Init() tea.Cmd { return sampleSpectrum(0) }

func (d demo) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		d.card.width, d.card.height = msg.Width, msg.Height
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c", "esc":
			return d, tea.Quit
		case "n":
			d.change(1)
		case "p":
			d.change(-1)
		case " ":
			d.card.status.Paused = !d.card.status.Paused
		case "v", "f8":
			d.card.showSpectrum = !d.card.showSpectrum
		}
	case spectrumTick:
		if !d.card.status.Paused {
			var samples [48000 * spectrumInterval / time.Second]float64
			for i := range samples {
				t := float64(d.offset+i) / 48000
				for j, f := range [...]float64{72, 175, 350, 750, 1550, 3000, 7100, 11000} {
					envelope := .5 + .5*math.Sin(t*float64(j+3)+float64(j))
					samples[i] += .08 * envelope * envelope * math.Sin(2*math.Pi*t*f)
				}
			}
			d.offset += len(samples)
			d.fft.Push(samples[:])
			d.card.bands = d.fft.Levels()
		}
		return d, sampleSpectrum(0)
	}
	return d, nil
}

func (d demo) View() string {
	c := d.card
	width := min(c.width-2*frameMargin-6, maxContentWidth)
	if width < spectrumMinContent || c.height < 14 {
		return "Enlarge terminal · q quit"
	}
	lines := []string{headerStyle.Render(fmt.Sprintf("♫ Spectrum Demo    %d/%d", c.index()+1, len(c.tracks))), ""}
	lines = append(lines, c.bodyLines(width, layout{cover: c.height >= 18})...)
	lines = append(lines, "", helpStyle.Render("n/p cover   space pause   v bars   q quit"))
	return c.centre(c.frame(lines, width))
}
