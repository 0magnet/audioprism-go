//go:build js && wasm

// Package main is the knob grid drawn in the browser from one atlas image
// (pkg/knobatlas), made in the page at the display's pixel ratio. The page's
// path picks how: /knobs-webgl draws every sprite of a frame as quads of one
// vertex buffer in one WebGL draw call, and /knobs-sprites keeps an element
// for each knob, ring, readout and character and moves each one's
// background-position within the atlas. ?bench=N reports the frame
// statistics after N seconds.
package main

import (
	"runtime"
	"strconv"
	"strings"
	"syscall/js"
	"time"

	"github.com/0magnet/audioprism-go/pkg/framestats"
	"github.com/0magnet/audioprism-go/pkg/knobatlas"
)

// frameDrawer draws the panel as it is at seconds into the run.
type frameDrawer func(seconds float64)

func main() {
	page := js.Global()
	doc := page.Get("document")
	scale := page.Get("devicePixelRatio").Float()
	if scale <= 0 {
		scale = 1
	}
	atlas := knobatlas.New(scale)

	style := doc.Call("createElement", "style")
	style.Set("textContent", "html,body{margin:0;background:"+cssColorBackground()+";overflow:hidden;}")
	doc.Get("head").Call("appendChild", style)

	var (
		frontend  string
		frameDraw frameDrawer
	)
	if strings.HasSuffix(page.Get("location").Get("pathname").String(), "-webgl") {
		frontend, frameDraw = "webgl-atlas", webglStart(doc, atlas)
	} else {
		frontend, frameDraw = "dom-sprites", spritesStart(doc, atlas)
	}

	benchSeconds := 0
	query := page.Get("URLSearchParams").New(page.Get("location").Get("search"))
	if v := query.Call("get", "bench"); !v.IsNull() {
		if n, err := strconv.Atoi(v.String()); err == nil {
			benchSeconds = n
		}
	}
	var (
		stats   = framestats.Recorder{Warmup: time.Second}
		started time.Time
		frames  int
		mallocs runtime.MemStats
		frame   js.Func
	)
	frame = js.FuncOf(func(js.Value, []js.Value) any {
		now := time.Now()
		if started.IsZero() {
			started = now
		}
		frameDraw(now.Sub(started).Seconds())
		stats.Frame(now, 0)
		// Go heap allocations per frame, over frames 60 to 180, to the console
		// and to window.goMallocsPerFrame.
		frames++
		switch frames {
		case 60:
			runtime.ReadMemStats(&mallocs)
		case 180:
			before := mallocs.Mallocs
			runtime.ReadMemStats(&mallocs)
			perFrame := float64(mallocs.Mallocs-before) / 120
			page.Set("goMallocsPerFrame", perFrame)
			page.Get("console").Call("log", frontend+" Go mallocs per frame: "+
				strconv.FormatFloat(perFrame, 'f', 2, 64))
		}
		if benchSeconds > 0 && now.Sub(started) >= stats.Warmup+time.Duration(benchSeconds)*time.Second {
			rep := stats.Report(frontend)
			rep.Scene = "knobs"
			rep.PublishToPage()
			benchSeconds = -1
		}
		page.Call("requestAnimationFrame", frame)
		return nil
	})
	page.Call("requestAnimationFrame", frame)
	select {}
}

func cssColorBackground() string {
	c := knobatlas.Background
	return "rgb(" + strconv.Itoa(int(c.R)) + "," + strconv.Itoa(int(c.G)) + "," + strconv.Itoa(int(c.B)) + ")"
}
