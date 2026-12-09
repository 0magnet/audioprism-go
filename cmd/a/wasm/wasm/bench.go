//go:build js && wasm

package main

import (
	"strconv"
	"syscall/js"
	"time"

	"github.com/0magnet/audioprism-go/pkg/benchsignal"
	"github.com/0magnet/audioprism-go/pkg/framestats"
	sg "github.com/0magnet/audioprism-go/pkg/spectrogram"
)

// ?bench=N draws benchsignal's signal, made in the page, for N seconds after
// a second's warm-up, then logs the frame statistics as JSON and leaves them
// in window.benchReport. Nothing is played, so every column is drawn as soon
// as it is made, as the native frontends draw them.
var (
	benchSeconds int
	benchStart   time.Time
	benchStats   = framestats.Recorder{Warmup: time.Second}
)

func benchFromQuery() {
	if n, err := strconv.Atoi(getQueryParam("bench")); err == nil && n > 0 {
		benchSeconds = n
	}
}

func benchSource() {
	go benchsignal.Stream(sg.SampleRate, 512, processAudio, nil)
}

// benchFrame records a frame that drew drained columns.
func benchFrame(drained int) {
	now := time.Now()
	if benchStart.IsZero() {
		benchStart = now
	}
	benchStats.Frame(now, drained)
	if now.Sub(benchStart) >= benchStats.Warmup+time.Duration(benchSeconds)*time.Second {
		rep := benchStats.Report("wasm-webgl").JSON()
		js.Global().Get("console").Call("log", rep)
		js.Global().Set("benchReport", rep)
		benchSeconds = -1
	}
}
