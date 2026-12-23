// Package cmd wires the command-line interface.
package cmd

import (
	"context"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kuzhienterprises/AppleMusicTUI/internal/config"
	"github.com/kuzhienterprises/AppleMusicTUI/internal/tui"
	"github.com/kuzhienterprises/AppleMusicTUI/internal/ui"
)

var (
	flagVerbose                     bool
	flagPlain                       bool
	flagStorefront                  string
	flagEngine                      string
	flagHeadless                    bool
	flagNoDaemon                    bool
	flagRadio                       bool
	flagNoSpectrum, flagSpectrumMix bool
	flagSpectrumStyle               tui.SpectrumStyle
)

// version is what `am --version` reports. It is a variable rather than a
// constant so a release can set it without a source change:
//
//	go build -ldflags "-X github.com/kuzhienterprises/AppleMusicTUI/internal/cmd.version=v1.2.3"
var version = "dev"

// buildVersion is the version to report. Releases set it with the linker, but
// a binary built by
//
//	go install github.com/kuzhienterprises/AppleMusicTUI/cmd/am@latest
//
// has no linker flag and carries the version in its module metadata instead.
// Without this it would answer "dev" to somebody who asked for a release, and
// "dev" is what the bug template asks people to paste.
func buildVersion() string {
	if version != "dev" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		if v := info.Main.Version; v != "" && v != "(devel)" {
			return v
		}
	}
	return version
}

// Execute runs the CLI and returns the process exit code.
func Execute() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	root := newRootCommand()
	// The original Linux launcher exposed diagnostics as top-level flags.
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--spectrum-demo", "--lyrics-check", "--spectrum-check":
			root.SetArgs(append([]string{strings.TrimPrefix(os.Args[1], "--")}, os.Args[2:]...))
		case "--spectrum-help":
			root.SetArgs([]string{"--help"})
		}
	}
	if err := root.ExecuteContext(ctx); err != nil {
		ui.Error("%v", err)
		return 1
	}
	return 0
}

func newRootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:   "am",
		Short: "Apple Music in your terminal",
		Long: `am is an Apple Music client for the terminal.

It signs in through your own browser, reads your playlists, searches the Apple
Music catalogue, and plays audio without any visible window.

Full-length tracks are DRM encrypted, so the audio is played by Apple's own web
player running in a hidden browser; the terminal just drives it. Signed-out
sessions fall back to Apple's 30 second preview clips, which play through mpv.`,
		Version:       buildVersion(),
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			ui.SetVerbose(flagVerbose)

			// The env file is read after the flags are set, so a malformed
			// line can be reported under --verbose, and after the first
			// command has had a chance to create it.
			applied, problems, err := config.LoadEnv(config.EnvFile)
			switch {
			case err != nil:
				ui.Debug("could not read %s: %v", config.EnvFile, err)
			case len(problems) > 0:
				ui.Warn("%s: %s", config.EnvFile, strings.Join(problems, "; "))
			case applied > 0:
				ui.Debug("read %d variable(s) from %s", applied, config.EnvFile)
			}

			if flagStorefront != "" {
				if _, err := config.Update(func(c *config.Config) { c.Storefront = flagStorefront }); err != nil {
					return err
				}
			}
			return nil
		},
	}

	root.PersistentFlags().BoolVarP(&flagVerbose, "verbose", "v", false, "print diagnostic detail")
	root.PersistentFlags().BoolVar(&flagPlain, "plain", false, "never take over the terminal; print instead")
	root.PersistentFlags().StringVar(&flagStorefront, "storefront", "", "storefront country code, e.g. us or in")
	root.PersistentFlags().StringVar(&flagEngine, "engine", "auto", "playback engine: auto, full or preview")
	root.PersistentFlags().BoolVar(&flagHeadless, "headless", false, "play in a headless browser, with no window at all")
	root.PersistentFlags().BoolVar(&flagNoDaemon, "no-daemon", false, "never keep a player warm between commands")
	root.PersistentFlags().BoolVar(&flagRadio, "radio", false, "keep playing recommendations when the queue runs out")

	root.PersistentFlags().Var(&flagSpectrumStyle, "spectrum-style", "initial visualizer (bars, wings, mirror, peaks, trace, waterfall, scope or 1-7)")
	root.PersistentFlags().BoolVar(&flagNoSpectrum, "no-spectrum", false, "disable audio capture and the spectrum")
	root.PersistentFlags().BoolVar(&flagSpectrumMix, "spectrum-mix", false, "follow the entire audio output on Linux")
	addChecks(root)
	root.AddCommand(
		newLoginCommand(),
		newLogoutCommand(),
		newStatusCommand(),
		newDoctorCommand(),
		newRhythmCommand(),
		newSearchCommand(),
		newPlayCommand(),
		newRecommendCommand(),
		newPlaylistsCommand(),
		newPlaylistCommand(),
		newConfigCommand(),
		newDaemonCommand(),
	)
	return root
}
