package cmd

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/kuzhienterprises/AppleMusicTUI/internal/apple"
	"github.com/kuzhienterprises/AppleMusicTUI/internal/config"
	"github.com/kuzhienterprises/AppleMusicTUI/internal/lyrics"
	"github.com/kuzhienterprises/AppleMusicTUI/internal/tui"
	"github.com/kuzhienterprises/AppleMusicTUI/internal/visualizer"
	"github.com/spf13/cobra"
)

func addChecks(root *cobra.Command) {
	root.AddCommand(
		&cobra.Command{Use: "spectrum-demo", Short: "Preview the spectrum offline with a test signal", Args: cobra.NoArgs,
			RunE: func(cmd *cobra.Command, args []string) error { return tui.SpectrumDemo(flagSpectrumStyle) }},
		&cobra.Command{Use: "spectrum-check", Short: "Test audio output capture", Args: cobra.NoArgs,
			RunE: func(cmd *cobra.Command, args []string) error {
				detail, err := probeSpectrum(cmd.Context())
				if err == nil {
					fmt.Fprintln(cmd.OutOrStdout(), detail)
				}
				return err
			}},
		&cobra.Command{Use: "lyrics-check [title artist [seconds]]", Short: "Check lyric hosts or look for fallback lyrics", Args: cobra.MaximumNArgs(3), RunE: checkLyrics},
	)
}

func probeSpectrum(ctx context.Context) (string, error) {
	m, err := visualizer.StartLoopback()
	if err != nil {
		return "", err
	}
	defer m.Close()
	capture, ok := m.(interface{ Captured() bool })
	if !ok {
		return "WASAPI loopback on the default output device", nil
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		m.Bands()
		if capture.Captured() {
			return "received PCM from a PulseAudio / PipeWire output monitor", nil
		}
		select {
		case <-tick.C:
		case <-ctx.Done():
			return "", errors.New("no output samples received, play audio and check pactl info")
		}
	}
}

func checkLyrics(cmd *cobra.Command, args []string) error {
	out := cmd.OutOrStdout()
	if len(args) == 0 {
		cfg := config.Load()
		fmt.Fprintf(out, "Apple session configured: %t   storefront: %s\n", cfg.MusicUserToken != "", cfg.Storefront)
		client := &http.Client{Timeout: 5 * time.Second}
		reachable := false
		for _, host := range apple.DefaultLyricsHosts {
			req, err := http.NewRequestWithContext(cmd.Context(), http.MethodHead, host, nil)
			if err != nil {
				return err
			}
			resp, err := client.Do(req)
			if err != nil {
				fmt.Fprintln(out, err)
				continue
			}
			resp.Body.Close()
			fmt.Fprintf(out, "%s  HTTP %d\n", host, resp.StatusCode)
			if resp.StatusCode < 500 && resp.StatusCode != 407 {
				reachable = true
			}
		}
		if !reachable {
			return errors.New("could not reach the Apple lyrics hosts")
		}
		return nil
	}
	if len(args) == 1 {
		return errors.New("provide both title and artist")
	}
	seconds := 0
	if len(args) == 3 {
		var err error
		seconds, err = strconv.Atoi(args[2])
		if err != nil || seconds < 0 || seconds > 99999 {
			return errors.New("invalid duration in seconds")
		}
	}
	doc, source, err := lyrics.Fallback(cmd.Context(), args[0], args[1], float64(seconds))
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "%s · %d lines · synced: %t\n", source, len(doc.Lines), doc.Synced)
	return nil
}
