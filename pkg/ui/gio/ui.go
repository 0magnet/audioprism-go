// Package ui is the spectrogram drawn with Gio (gioui.org, from the
// 0magnet/gio fork progterm uses). The same view builds natively and for
// js/wasm, where Gio draws into a WebGL canvas, which is what lets the two be
// compared on one program.
package ui

import (
	"fmt"
	"image"
	"image/color"
	"strconv"
	"sync"
	"time"

	"github.com/0magnet/gio/app"
	"github.com/0magnet/gio/f32"
	"github.com/0magnet/gio/font/gofont"
	"github.com/0magnet/gio/io/event"
	"github.com/0magnet/gio/io/key"
	"github.com/0magnet/gio/layout"
	"github.com/0magnet/gio/op"
	"github.com/0magnet/gio/op/clip"
	"github.com/0magnet/gio/op/paint"
	"github.com/0magnet/gio/text"
	"github.com/0magnet/gio/unit"
	"github.com/0magnet/gio/widget/material"

	"github.com/0magnet/audioprism-go/pkg/framestats"
	"github.com/0magnet/audioprism-go/pkg/knobgrid"
	sg "github.com/0magnet/audioprism-go/pkg/spectrogram"
)

// Source delivers audio at sg.SampleRate until stop is closed. push may keep
// the slice it is given.
type Source func(push func([]float32), stop <-chan struct{})

// Options configure Run.
type Options struct {
	Width, Height int
	// FPSLimit caps the frame rate; 0 draws a frame every time the screen can
	// show one, as requestAnimationFrame does in a page.
	FPSLimit int
	ShowFPS  bool
	Source   Source
	// BenchSeconds, when above 0, ends the run after that many seconds and
	// hands the frame statistics to Report.
	BenchSeconds int
	Report       func(framestats.Report)
	// Scene is what to draw: SceneSpectrogram, the default, or SceneKnobs.
	Scene string
	// Frontend names this build in the report.
	Frontend string
}

// benchWarmup is how long a benchmark run draws before it starts recording.
const benchWarmup = time.Second

// Run opens the window and returns when it closes. It must be called from
// the main goroutine, which Gio's app.Main takes over on some platforms.
func Run(opt Options) {
	if opt.Scene == SceneKnobs && (opt.Width <= 0 || opt.Height <= 0) {
		opt.Width, opt.Height = knobgrid.Width, knobgrid.Height
	}
	if opt.Width <= 0 || opt.Height <= 0 {
		opt.Width, opt.Height = 640, 480
	}
	w := new(app.Window)
	w.Option(app.Title("audioprism-gio"), app.Size(unit.Dp(float32(opt.Width)), unit.Dp(float32(opt.Height))))
	go func() {
		if opt.Scene == SceneKnobs {
			knobsLoop(w, opt)
		} else {
			loop(w, opt)
		}
		if opt.BenchSeconds == 0 {
			exit()
		}
	}()
	app.Main()
}

// tileW is the width of the column tiles. Gio uploads a texture for every new
// ImageOp, so a frame uploads the tile it wrote columns into, not the window.
const tileW = 32

type tile struct {
	img *image.RGBA
	op  paint.ImageOp
	// dirty is whether img has columns op has not got yet.
	dirty bool
}

// view holds the drawn columns: column c is pixel column c%tileW of tile
// c/tileW, and the newest column is at the window's right edge.
type view struct {
	h     int
	head  int
	tiles map[int]*tile
}

func (v *view) put(col []byte) {
	t := v.tiles[v.head/tileW]
	if t == nil {
		t = &tile{img: image.NewRGBA(image.Rect(0, 0, tileW, v.h))}
		for i := 3; i < len(t.img.Pix); i += 4 {
			t.img.Pix[i] = 0xff
		}
		v.tiles[v.head/tileW] = t
	}
	x := v.head % tileW
	for y := 0; y < v.h; y++ {
		copy(t.img.Pix[y*t.img.Stride+x*4:y*t.img.Stride+x*4+4], col[y*4:y*4+4])
	}
	t.dirty = true
	v.head++
}

// paint draws the newest columns into size, dropping tiles that scrolled out.
func (v *view) paint(ops *op.Ops, size image.Point) {
	sy := float32(size.Y) / float32(v.h)
	for k, t := range v.tiles {
		x0 := size.X - (v.head - k*tileW)
		if x0+tileW <= 0 {
			delete(v.tiles, k)
			continue
		}
		if x0 >= size.X {
			continue
		}
		if t.dirty || t.op == (paint.ImageOp{}) {
			// A copy, as Gio may still be reading the one it replaces.
			img := image.NewRGBA(t.img.Rect)
			copy(img.Pix, t.img.Pix)
			t.op = paint.NewImageOp(img)
			t.op.Filter = paint.FilterLinear
			t.dirty = false
		}
		tr := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(1, sy)).Offset(f32.Pt(float32(x0), 0))).Push(ops)
		cl := clip.Rect(image.Rect(0, 0, tileW, v.h)).Push(ops)
		t.op.Add(ops)
		paint.PaintOp{}.Add(ops)
		cl.Pop()
		tr.Pop()
	}
}

// columns turns audio into spectrogram columns h pixels high, top row the
// highest frequency, as the other frontends do.
type columns struct {
	h       int
	mu      sync.Mutex
	queue   [][]byte
	pending []float32
	window  []float32
	size    int
}

func (c *columns) push(p []float32) {
	if c.window == nil || sg.S.GetDFTSize() != c.size {
		c.size = sg.S.GetDFTSize()
		c.window = make([]float32, c.size)
		c.pending = nil
	}
	c.pending = append(c.pending, p...)
	step := sg.S.StepSize()
	for len(c.pending) >= step && len(c.pending) >= c.size-step {
		copy(c.window, c.window[step:])
		copy(c.window[step:], c.pending[:c.size-step])
		c.pending = c.pending[step:]
		mags := sg.ComputeFFT(c.window)
		col := make([]byte, c.h*4)
		for y := 0; y < c.h; y++ {
			freq := float64(y) / float64(c.h) * 12000
			bin := int(freq * float64(c.size) / float64(sg.SampleRate))
			px := c.h - 1 - y
			col[px*4+3] = 0xff
			if bin < len(mags) {
				px8 := color.RGBAModel.Convert(sg.MagnitudeToPixel(mags[bin])).(color.RGBA)
				col[px*4], col[px*4+1], col[px*4+2] = px8.R, px8.G, px8.B
			}
		}
		c.mu.Lock()
		c.queue = append(c.queue, col)
		// A window that cannot keep up skips ahead rather than falling behind.
		if len(c.queue) > 2000 {
			c.queue = c.queue[len(c.queue)-1000:]
		}
		c.mu.Unlock()
	}
}

func (c *columns) take() [][]byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	q := c.queue
	c.queue = nil
	return q
}

func loop(w *app.Window, opt Options) {
	cols := &columns{h: opt.Height}
	samples := make(chan []float32, 256)
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		for {
			select {
			case p := <-samples:
				cols.push(p)
			case <-stop:
				return
			}
		}
	}()
	if opt.Source != nil {
		go opt.Source(func(p []float32) {
			select {
			case samples <- p:
			default:
			}
		}, stop)
	}

	v := &view{h: opt.Height, tiles: map[int]*tile{}}
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))
	var (
		ops       op.Ops
		tag       = new(int)
		stats     = framestats.Recorder{Warmup: benchWarmup}
		fpsCount  int
		fpsSince  = time.Now()
		fpsText   = "FPS: 0"
		started   time.Time
		lastFrame time.Time
	)
	keyFilters := []event.Filter{}
	for _, n := range []key.Name{"C", "L", "W", "Q", "-", "=", "[", "]", key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow, key.NameDownArrow} {
		keyFilters = append(keyFilters, key.Filter{Name: n})
	}
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			return
		case app.FrameEvent:
			now := time.Now()
			if started.IsZero() {
				started = now
			}
			gtx := app.NewContext(&ops, e)
			for {
				ev, ok := gtx.Event(keyFilters...)
				if !ok {
					break
				}
				if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
					if ke.Name == "Q" {
						return
					}
					pressKey(ke.Name)
				}
			}
			event.Op(gtx.Ops, tag)
			fresh := cols.take()
			for _, col := range fresh {
				v.put(col)
			}
			paint.Fill(gtx.Ops, color.NRGBA{A: 0xff})
			v.paint(gtx.Ops, gtx.Constraints.Max)
			if opt.ShowFPS {
				fpsCount++
				if d := now.Sub(fpsSince); d > 2*time.Second {
					fpsText = "FPS: " + strconv.FormatFloat(float64(fpsCount)/d.Seconds(), 'f', 2, 64)
					fpsCount, fpsSince = 0, now
				}
				layout.NE.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.UniformInset(unit.Dp(10)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						l := material.Label(th, unit.Sp(14), fpsText)
						l.Color = color.NRGBA{R: 0xff, A: 0xff}
						return l.Layout(gtx)
					})
				})
			}
			stats.Frame(now, len(fresh))
			if opt.BenchSeconds > 0 && now.Sub(started) >= benchWarmup+time.Duration(opt.BenchSeconds)*time.Second {
				rep := stats.Report(opt.Frontend)
				rep.Scene = SceneSpectrogram
				if opt.Report != nil {
					opt.Report(rep)
				} else {
					fmt.Println(rep.JSON())
				}
				opt.BenchSeconds = 0
				e.Frame(gtx.Ops)
				return
			}
			next := op.InvalidateCmd{}
			if opt.FPSLimit > 0 {
				next.At = lastFrame.Add(time.Second / time.Duration(opt.FPSLimit))
			}
			lastFrame = now
			gtx.Execute(next)
			e.Frame(gtx.Ops)
		}
	}
}

func pressKey(n key.Name) {
	switch n {
	case "C":
		sg.S.CycleColor()
	case "L":
		sg.S.ToggleScale()
	case "W":
		sg.S.CycleWindow()
	case "-":
		sg.S.AdjustMin(-1.0)
	case "=":
		sg.S.AdjustMin(1.0)
	case "[":
		sg.S.AdjustMax(-1.0)
	case "]":
		sg.S.AdjustMax(1.0)
	case key.NameLeftArrow:
		sg.S.HalveFFTSize()
	case key.NameRightArrow:
		sg.S.DoubleFFTSize()
	case key.NameDownArrow:
		sg.S.AdjustOverlap(-0.01)
	case key.NameUpArrow:
		sg.S.AdjustOverlap(0.01)
	}
}
