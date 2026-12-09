//go:build js && wasm

// Package main is the Gio spectrogram built for the browser, where Gio draws
// into a WebGL canvas. It draws benchsignal's signal: ?bench=N reports the
// frame statistics after N seconds, as the w page's ?bench=N does, and
// ?scene=knobs draws the knob grid instead of the spectrogram.
package main

import (
	"strconv"
	"syscall/js"

	"github.com/0magnet/audioprism-go/pkg/benchsignal"
	"github.com/0magnet/audioprism-go/pkg/framestats"
	sg "github.com/0magnet/audioprism-go/pkg/spectrogram"
	ui "github.com/0magnet/audioprism-go/pkg/ui/gio"
)

func main() {
	query := js.Global().Get("URLSearchParams").New(js.Global().Get("location").Get("search"))
	param := func(name string) int {
		v := query.Call("get", name)
		if v.IsNull() {
			return 0
		}
		n, err := strconv.Atoi(v.String())
		if err != nil {
			return 0
		}
		return n
	}
	opt := ui.Options{
		Width:        640,
		Height:       480,
		ShowFPS:      param("fps") > 0,
		BenchSeconds: param("bench"),
		Frontend:     "gio-wasm",
		Source: func(push func([]float32), stop <-chan struct{}) {
			benchsignal.Stream(sg.SampleRate, 512, push, stop)
		},
		Report: func(r framestats.Report) {
			r.PublishToPage()
		},
	}
	if query.Call("get", "scene").String() == ui.SceneKnobs {
		opt.Scene, opt.Width, opt.Height = ui.SceneKnobs, 0, 0
	}
	if w, h := param("w"), param("h"); w > 0 && h > 0 {
		opt.Width, opt.Height = w, h
	}
	ui.Run(opt)
}
