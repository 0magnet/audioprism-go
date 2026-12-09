// Package main is audioprism-fyne: the Fyne spectrogram and X-Y scope, kept
// out of the audioprism binary because a first build with Fyne takes 10 to 15
// minutes.
package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/0magnet/calvin"
	"github.com/0magnet/calvin/clihelp"

	fyneui "github.com/0magnet/audioprism-go/cmd/a/fyne/commands"
	xyui "github.com/0magnet/audioprism-go/cmd/xy/commands"
)

func main() {
	root := &cobra.Command{
		SilenceErrors:         true,
		SilenceUsage:          true,
		DisableSuggestions:    true,
		DisableFlagsInUseLine: true,
		Use:                   "audioprism-fyne",
		Short:                 "audioprism with Fyne",
		Long:                  "audioprism with Fyne",
	}
	root.CompletionOptions.DisableDefaultCmd = true
	root.AddCommand(fyneui.RootCmd, xyui.RootCmd)
	fyneui.RootCmd.Use = "f"
	fyneui.RootCmd.Long = calvin.AsciiFont("fyne") + "\nAudio Spectrogram Visualization with Fyne GUI"
	xyui.RootCmd.Use = "xy"
	xyui.RootCmd.Long = calvin.AsciiFont("xy") + "\nX-Y Audio Oscilloscope"
	clihelp.Init(root, "audioprism-fyne")
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
