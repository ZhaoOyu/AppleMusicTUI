package cmd

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/kuzhienterprises/AppleMusicTUI/internal/tui"
)

func newRhythmCommand() *cobra.Command {
	var bpm int
	var silent bool
	cmd := &cobra.Command{
		Use:   "rhythm",
		Short: "Practice the four-lane rhythm game offline (press g during playback)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if bpm < 60 || bpm > 200 {
				return errors.New("choose a tempo between 60 and 200 BPM")
			}
			if !interactive() {
				return errors.New("rhythm needs an interactive terminal without --plain")
			}
			return tui.RhythmPractice(cmd.Context(), bpm, silent)
		},
	}
	cmd.Flags().IntVar(&bpm, "bpm", 110, "practice tempo in beats per minute (60-200)")
	cmd.Flags().BoolVar(&silent, "silent", false, "disable the optional paplay metronome")
	return cmd
}
