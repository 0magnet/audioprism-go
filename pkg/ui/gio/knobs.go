package ui

import (
	"fmt"
	"image"
	"math"
	"time"

	"github.com/0magnet/gio/app"
	"github.com/0magnet/gio/io/event"
	"github.com/0magnet/gio/io/key"
	"github.com/0magnet/gio/op"
	"github.com/0magnet/gio/op/clip"
	"github.com/0magnet/gio/op/paint"

	"github.com/0magnet/audioprism-go/pkg/framestats"
	"github.com/0magnet/audioprism-go/pkg/knobatlas"
	"github.com/0magnet/audioprism-go/pkg/knobgrid"
)

// The scenes Run draws, by Options.Scene.
const (
	SceneSpectrogram = "spectrogram"
	SceneKnobs       = "knobs"
)

// The knob grid is drawn from one atlas image (pkg/knobatlas), each part cut
// out of it by a whole-pixel rectangle clip. On an HD 4000 the same panel
// drawn as Gio paths ran at 1 to 13 fps: the renderer stencils every path.
// Separate images were no better, since Gio frees a texture the frame it
// goes unused and uploads it again when it comes back.

// knobsAtlas is the atlas at one scale and the image op that paints it.
type knobsAtlas struct {
	*knobatlas.Atlas
	op paint.ImageOp
}

func knobsAtlasMake(scale float64) *knobsAtlas {
	a := knobatlas.New(scale)
	return &knobsAtlas{Atlas: a, op: paint.NewImageOp(a.Image)}
}

// spriteDraw draws the sprite at src in the atlas with its top left corner
// at x, y logical pixels.
func (a *knobsAtlas) spriteDraw(ops *op.Ops, src image.Rectangle, x, y float64) {
	at := image.Pt(int(math.Round(x*a.Scale)), int(math.Round(y*a.Scale)))
	cl := clip.Rect(image.Rectangle{Min: at, Max: at.Add(src.Size())}).Push(ops)
	shift := op.Offset(at.Sub(src.Min)).Push(ops)
	a.op.Add(ops)
	paint.PaintOp{}.Add(ops)
	shift.Pop()
	cl.Pop()
}

// knobsFrameDraw draws the panel as it is at seconds into the run.
func (a *knobsAtlas) knobsFrameDraw(ops *op.Ops, seconds float64) {
	paint.ColorOp{Color: knobatlas.Background}.Add(ops)
	paint.PaintOp{}.Add(ops)
	a.FrameSprites(seconds, func(src image.Rectangle, x, y float64) { a.spriteDraw(ops, src, x, y) })
}

// knobsLoop draws the knob grid every frame until the window closes, Q is
// pressed, or a benchmark run is over.
func knobsLoop(w *app.Window, opt Options) {
	var (
		ops       op.Ops
		atlas     *knobsAtlas
		tag       = new(int)
		stats     = framestats.Recorder{Warmup: benchWarmup}
		started   time.Time
		lastFrame time.Time
	)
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
				ev, ok := gtx.Event(key.Filter{Name: "Q"})
				if !ok {
					break
				}
				if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
					return
				}
			}
			event.Op(gtx.Ops, tag)
			size := gtx.Constraints.Max
			scale := min(float64(size.X)/knobgrid.Width, float64(size.Y)/knobgrid.Height)
			if atlas == nil || atlas.Scale != scale {
				atlas = knobsAtlasMake(scale)
			}
			atlas.knobsFrameDraw(gtx.Ops, now.Sub(started).Seconds())
			stats.Frame(now, 0)
			if opt.BenchSeconds > 0 && now.Sub(started) >= benchWarmup+time.Duration(opt.BenchSeconds)*time.Second {
				rep := stats.Report(opt.Frontend)
				rep.Scene = SceneKnobs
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
