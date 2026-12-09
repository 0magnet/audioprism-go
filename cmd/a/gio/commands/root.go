//go:build !js

// Package commands is the g subcommand: the spectrogram drawn with Gio.
package commands

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/0magnet/audioprism-go/pkg/benchsignal"
	"github.com/0magnet/audioprism-go/pkg/framestats"
	sg "github.com/0magnet/audioprism-go/pkg/spectrogram"
	ui "github.com/0magnet/audioprism-go/pkg/ui/gio"
)

// Command builds the g command.
func Command() *cobra.Command {
	var (
		w, h, u      int
		s            bool
		k            string
		bench        int
		colors       string
		winFunc      string
		magScale     string
		magMin       float64
		magMax       float64
		dftSize      int
		overlap      float64
		benchSamples int
		scene        string
	)
	cmd := &cobra.Command{
		SilenceErrors:         true,
		SilenceUsage:          true,
		DisableSuggestions:    true,
		DisableFlagsInUseLine: true,
		Use:                   "g",
		Short:                 "with gio",
		Run: func(cmd *cobra.Command, _ []string) {
			sg.S.SetColorByName(colors)
			sg.S.SetWindowByName(winFunc)
			sg.S.SetScaleByName(magScale)
			sg.S.SetMagMin(magMin)
			sg.S.SetMagMax(magMax)
			sg.S.SetDFTSize(dftSize)
			sg.S.SetOverlap(sg.OverlapFromFlag(overlap))
			opt := ui.Options{Width: w, Height: h, FPSLimit: u, ShowFPS: s, Source: ui.PulseSource, Frontend: "gio-native"}
			if scene == ui.SceneKnobs && !cmd.Flags().Changed("width") && !cmd.Flags().Changed("height") {
				opt.Width, opt.Height = 0, 0
			}
			opt.Scene = scene
			if k != "" {
				opt.Source = ui.WebSocketSource(k)
			}
			if bench > 0 {
				opt.BenchSeconds, opt.FPSLimit = bench, 0
				opt.Source = func(push func([]float32), stop <-chan struct{}) {
					benchsignal.Stream(sg.SampleRate, benchSamples, push, stop)
				}
				opt.Report = func(r framestats.Report) {
					fmt.Println(r.JSON())
					os.Exit(0)
				}
			}
			ui.Run(opt)
		},
	}
	f := cmd.Flags()
	f.IntVarP(&w, "width", "x", 640, "initial window width")
	f.IntVarP(&h, "height", "y", 480, "initial window height")
	f.IntVarP(&u, "up", "u", 60, "fps rate - 0 unlimits")
	f.BoolVarP(&s, "fps", "s", false, "show fps")
	f.StringVarP(&k, "websocket", "k", "", "websocket url (i.e. 'ws://127.0.0.1:8080/ws')")
	f.IntVar(&bench, "bench", 0, "draw the benchmark signal for this many seconds, then print the frame statistics as JSON and exit")
	f.IntVar(&benchSamples, "bench-chunk", 512, "samples per chunk of the benchmark signal")
	f.StringVar(&scene, "scene", ui.SceneSpectrogram, "what to draw: spectrogram, or knobs, a panel of 300 knobs with LED rings and readouts moving every frame")
	f.StringVar(&colors, "colors", "heat", "color scheme: heat, blue, grayscale, turbo, viridis, magma")
	f.StringVar(&winFunc, "window", "hann", "window function: hann, hamming, bartlett, rectangular")
	f.StringVar(&magScale, "magnitude-scale", "log", "magnitude scale: log, linear")
	f.Float64Var(&magMin, "magnitude-min", 0.0, "magnitude minimum")
	f.Float64Var(&magMax, "magnitude-max", 45.0, "magnitude maximum")
	f.IntVar(&dftSize, "dft-size", 1024, "DFT size (power of 2, 64-8192)")
	f.Float64Var(&overlap, "overlap", 0.50, "samples overlap percentage (5-95), or a ratio (0.05-0.95)")
	return cmd
}
