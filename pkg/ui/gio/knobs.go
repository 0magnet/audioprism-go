package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"time"

	"github.com/0magnet/gio/app"
	"github.com/0magnet/gio/io/event"
	"github.com/0magnet/gio/io/key"
	"github.com/0magnet/gio/op"
	"github.com/0magnet/gio/op/clip"
	"github.com/0magnet/gio/op/paint"

	"github.com/0magnet/audioprism-go/pkg/framestats"
	"github.com/0magnet/audioprism-go/pkg/knobgrid"
)

// The scenes Run draws, by Options.Scene.
const (
	SceneSpectrogram = "spectrogram"
	SceneKnobs       = "knobs"
)

// The knob grid is drawn from one atlas image, made once on the CPU, each
// part cut out of it by a whole-pixel rectangle clip. On an HD 4000 the same
// panel drawn as Gio paths ran at 1 to 13 fps: the renderer stencils every
// path. Separate images were no better, since Gio frees a texture the frame
// it goes unused and uploads it again when it comes back. The atlas holds a
// knob for each whole degree, a ring for each count of LEDs lit, a readout's
// window and the lit dots of each character.

// Panel colors, chaosrack's defaults (panel.css).
var (
	knobsBackground = color.NRGBA{R: 0x14, G: 0x18, B: 0x1c, A: 0xff}
	knobsLED        = color.NRGBA{R: 0xff, G: 0x3b, B: 0x30, A: 0xff}
	knobsLEDGlow    = color.NRGBA{R: 0xff, G: 0x2a, B: 0x20, A: 0xff}
	knobsLEDDark    = color.NRGBA{R: 0x17, G: 0x00, B: 0x00, A: 0xff}
	knobsLEDBorder  = color.NRGBA{R: 0x3a, G: 0x00, B: 0x00, A: 0xff}
	knobsRim        = color.NRGBA{R: 0x11, G: 0x11, B: 0x11, A: 0xff}
	knobsPointer    = color.NRGBA{R: 0xf0, G: 0xf0, B: 0xf0, A: 0xff}
	knobsGlowWhite  = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
)

// premul is a premultiplied color, channels in [0, 1].
type premul struct{ r, g, b, a float64 }

func premulOf(c color.NRGBA, alpha float64) premul {
	a := float64(c.A) / 255 * alpha
	return premul{float64(c.R) / 255 * a, float64(c.G) / 255 * a, float64(c.B) / 255 * a, a}
}

// over is src laid over dst.
func (dst premul) over(src premul) premul {
	k := 1 - src.a
	return premul{src.r + dst.r*k, src.g + dst.g*k, src.b + dst.b*k, src.a + dst.a*k}
}

func mixNRGBA(a, b color.NRGBA, t float64) color.NRGBA {
	t = max(0, min(1, t))
	m := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t + 0.5) }
	return color.NRGBA{R: m(a.R, b.R), G: m(a.G, b.G), B: m(a.B, b.B), A: m(a.A, b.A)}
}

// shader colors a point of a sprite, in logical pixels from its top left.
type shader func(x, y float64) premul

// knobSpriteSide is the side of a knob's sprite, its rim included.
const knobSpriteSide = knobgrid.KnobDiameter + 4

// knobShader is a knob pointing deg degrees clockwise from straight up: its
// body lit from the upper left, its fine disc and its pointer, as
// chaosrack's .knob, .knob-fine and .knob-ptr paint them.
func knobShader(deg float64) shader {
	const c = knobSpriteSide / 2
	r := knobgrid.KnobDiameter / 2.0
	f := knobgrid.FineDiameter / 2.0
	a := deg * math.Pi / 180
	dx, dy := math.Sin(a), -math.Cos(a)
	return func(x, y float64) premul {
		var p premul
		x, y = x-c, y-c
		d := math.Hypot(x, y)
		if d <= r+1 {
			p = premulOf(knobsRim, 1)
		}
		if d <= r {
			// radial-gradient(circle at 35% 28%, #888, #3a3a3a 68%, #222)
			t := math.Hypot(x+0.3*r, y+0.44*r) / (1.6 * r)
			body := mixNRGBA(color.NRGBA{0x88, 0x88, 0x88, 0xff}, color.NRGBA{0x3a, 0x3a, 0x3a, 0xff}, t/0.68)
			if t > 0.68 {
				body = mixNRGBA(color.NRGBA{0x3a, 0x3a, 0x3a, 0xff}, color.NRGBA{0x22, 0x22, 0x22, 0xff}, (t-0.68)/0.32)
			}
			p = premulOf(body, 1)
		}
		if d <= f+0.5 {
			p = premulOf(knobsRim, 1)
		}
		if d <= f-0.5 {
			t := math.Hypot(x+0.3*f, y+0.4*f) / (1.5 * f)
			p = premulOf(mixNRGBA(color.NRGBA{0x9a, 0x9a, 0x9a, 0xff}, color.NRGBA{0x48, 0x48, 0x48, 0xff}, t/0.72), 1)
		}
		// The pointer: a bar along the angle, its glow fading past its edge.
		along := x*dx + y*dy
		across := math.Abs(x*dy - y*dx)
		if along >= knobgrid.PointerInner-1 && along <= knobgrid.PointerOuter+1 {
			edge := across - knobgrid.PointerWidth/2
			if edge <= 0 {
				p = p.over(premulOf(knobsPointer, 1))
			} else if edge < 1.5 {
				p = p.over(premulOf(knobsGlowWhite, 0.55*(1-edge/1.5)))
			}
		}
		return p
	}
}

// ringSpriteSide is the side of a ring's sprite, room for the glow included.
const ringSpriteSide = 2*knobgrid.LEDRadius + knobgrid.LEDDiameter + 6

// ringShader is an LED ring lit from its first LED through litThrough.
func ringShader(litThrough int) shader {
	const c = ringSpriteSide / 2
	const r = knobgrid.LEDDiameter / 2
	var leds [knobgrid.LEDs]struct{ x, y float64 }
	for k := range leds {
		a := knobgrid.LEDDegrees(k) * math.Pi / 180
		leds[k].x, leds[k].y = knobgrid.LEDRadius*math.Sin(a), -knobgrid.LEDRadius*math.Cos(a)
	}
	return func(x, y float64) premul {
		var p premul
		x, y = x-c, y-c
		for k, l := range leds {
			d := math.Hypot(x-l.x, y-l.y)
			switch {
			case d > r+3:
			case k <= litThrough && d <= r:
				p = p.over(premulOf(knobsLED, 1))
			case k <= litThrough:
				// box-shadow: 0 0 4px var(--led-glow)
				p = p.over(premulOf(knobsLEDGlow, 0.6*(1-(d-r)/3)))
			case d <= r-1:
				p = p.over(premulOf(knobsLEDDark, 1))
			case d <= r:
				p = p.over(premulOf(knobsLEDBorder, 1))
			}
		}
		return p
	}
}

// A readout's window, its border included, and where its first dot is.
const (
	readoutSpriteWidth  = knobgrid.ReadoutDotsWide*knobgrid.ReadoutPitch + 2*knobgrid.ReadoutPad + 2
	readoutSpriteHeight = 7*knobgrid.ReadoutPitch + 4
	readoutDotsLeft     = 1 + knobgrid.ReadoutPad
	readoutDotsTop      = 2
	glyphSpriteWidth    = 5 * knobgrid.ReadoutPitch
	glyphSpriteHeight   = 7 * knobgrid.ReadoutPitch
)

// dotInside is whether a point, in dots from a dot's top left, is inside the
// dot: a square slightly smaller than its pitch, as chaosrack's dotmatrix
// draws it.
func dotInside(fx, fy float64) bool { return fx >= 0.1 && fx <= 0.9 && fy >= 0.1 && fy <= 0.9 }

// readoutWindowShader is a readout with nothing lit: every dot dark, as
// chaosrack's .dmd-off paints them.
func readoutWindowShader(x, y float64) premul {
	if x < 1 || y < 1 || x > readoutSpriteWidth-1 || y > readoutSpriteHeight-1 {
		return premulOf(knobsLEDBorder, 1)
	}
	p := premulOf(knobsLEDDark, 1)
	dx, dy := (x-readoutDotsLeft)/knobgrid.ReadoutPitch, (y-readoutDotsTop)/knobgrid.ReadoutPitch
	col, row := int(math.Floor(dx)), int(math.Floor(dy))
	if dx < 0 || dy < 0 || col >= knobgrid.ReadoutDotsWide || row >= 7 || (col+1)%6 == 0 {
		return p
	}
	if dotInside(dx-float64(col), dy-float64(row)) {
		return p.over(premulOf(knobsLED, 0.07))
	}
	return p
}

// glyphShader is the lit dots of one character, and nothing else.
func glyphShader(char byte) shader {
	var lit [7][5]bool
	knobgrid.ReadoutDots(string(char), func(x, y int, on bool) {
		if x < 5 {
			lit[y][x] = on
		}
	})
	return func(x, y float64) premul {
		dx, dy := x/knobgrid.ReadoutPitch, y/knobgrid.ReadoutPitch
		col, row := int(dx), int(dy)
		if col < 5 && row < 7 && lit[row][col] && dotInside(dx-float64(col), dy-float64(row)) {
			return premulOf(knobsLED, 1)
		}
		return premul{}
	}
}

// readoutChars is every character a readout says.
const readoutChars = "0123456789.-"

// spriteSamples is how many samples a side each pixel of a sprite takes.
const spriteSamples = 4

// knobsAtlas is every sprite of the panel at one scale, in one image, and
// where each one is in it.
type knobsAtlas struct {
	scale  float64
	img    *image.RGBA
	op     paint.ImageOp
	knobs  map[int]image.Rectangle
	rings  [knobgrid.LEDs]image.Rectangle
	window image.Rectangle
	glyphs map[byte]image.Rectangle
	// next is where the next sprite goes, and rowBottom where the row of
	// sprites it is in ends.
	next      image.Point
	rowBottom int
}

// knobsAtlasWidth is how wide the atlas is, in device pixels.
const knobsAtlasWidth = 1024

// place finds room for a sprite of w by h logical pixels and draws shade
// into it.
func (a *knobsAtlas) place(w, h float64, shade shader) image.Rectangle {
	size := image.Pt(int(math.Ceil(w*a.scale)), int(math.Ceil(h*a.scale)))
	if a.next.X+size.X > knobsAtlasWidth {
		a.next = image.Pt(0, a.rowBottom)
	}
	r := image.Rectangle{Min: a.next, Max: a.next.Add(size)}
	a.next.X = r.Max.X
	a.rowBottom = max(a.rowBottom, r.Max.Y)
	if r.Max.Y > a.img.Bounds().Max.Y {
		grown := image.NewRGBA(image.Rect(0, 0, knobsAtlasWidth, 2*r.Max.Y))
		copy(grown.Pix, a.img.Pix)
		a.img = grown
	}
	const n = spriteSamples * spriteSamples
	for py := range size.Y {
		for px := range size.X {
			var sum premul
			for sy := range spriteSamples {
				for sx := range spriteSamples {
					c := shade((float64(px)+(float64(sx)+0.5)/spriteSamples)/a.scale,
						(float64(py)+(float64(sy)+0.5)/spriteSamples)/a.scale)
					sum.r, sum.g, sum.b, sum.a = sum.r+c.r, sum.g+c.g, sum.b+c.b, sum.a+c.a
				}
			}
			i := a.img.PixOffset(r.Min.X+px, r.Min.Y+py)
			a.img.Pix[i] = uint8(sum.r / n * 255)
			a.img.Pix[i+1] = uint8(sum.g / n * 255)
			a.img.Pix[i+2] = uint8(sum.b / n * 255)
			a.img.Pix[i+3] = uint8(sum.a / n * 255)
		}
	}
	return r
}

// knobsAtlasMake draws every sprite of the panel at scale.
func knobsAtlasMake(scale float64) *knobsAtlas {
	a := &knobsAtlas{
		scale:  scale,
		img:    image.NewRGBA(image.Rect(0, 0, knobsAtlasWidth, 256)),
		knobs:  map[int]image.Rectangle{},
		glyphs: map[byte]image.Rectangle{},
	}
	for deg := -int(knobgrid.SweepDegrees / 2); deg <= int(knobgrid.SweepDegrees/2); deg++ {
		a.knobs[deg] = a.place(knobSpriteSide, knobSpriteSide, knobShader(float64(deg)))
	}
	for k := range a.rings {
		a.rings[k] = a.place(ringSpriteSide, ringSpriteSide, ringShader(k))
	}
	a.window = a.place(readoutSpriteWidth, readoutSpriteHeight, readoutWindowShader)
	for i := range len(readoutChars) {
		a.glyphs[readoutChars[i]] = a.place(glyphSpriteWidth, glyphSpriteHeight, glyphShader(readoutChars[i]))
	}
	trimmed := image.NewRGBA(image.Rect(0, 0, knobsAtlasWidth, a.rowBottom))
	copy(trimmed.Pix, a.img.Pix)
	a.img = trimmed
	a.op = paint.NewImageOp(a.img)
	return a
}

// spriteDraw draws the sprite at src in the atlas with its top left corner
// at x, y logical pixels.
func (a *knobsAtlas) spriteDraw(ops *op.Ops, src image.Rectangle, x, y float64) {
	at := image.Pt(int(math.Round(x*a.scale)), int(math.Round(y*a.scale)))
	cl := clip.Rect(image.Rectangle{Min: at, Max: at.Add(src.Size())}).Push(ops)
	shift := op.Offset(at.Sub(src.Min)).Push(ops)
	a.op.Add(ops)
	paint.PaintOp{}.Add(ops)
	shift.Pop()
	cl.Pop()
}

// knobsFrameDraw draws the panel as it is at seconds into the run.
func (a *knobsAtlas) knobsFrameDraw(ops *op.Ops, seconds float64) {
	paint.ColorOp{Color: knobsBackground}.Add(ops)
	paint.PaintOp{}.Add(ops)
	for i := range knobgrid.Count {
		v := knobgrid.Value(i, seconds)
		x, y := knobgrid.CellOrigin(i)
		cx, cy := x+knobgrid.CellWidth/2, y+knobgrid.KnobCenterY
		wx, wy := cx-readoutSpriteWidth/2, y+knobgrid.ReadoutTop
		a.spriteDraw(ops, a.window, wx, wy)
		text := knobgrid.Readout(v)
		for c := range len(text) {
			if g, ok := a.glyphs[text[c]]; ok {
				a.spriteDraw(ops, g, wx+readoutDotsLeft+float64(6*c)*knobgrid.ReadoutPitch, wy+readoutDotsTop)
			}
		}
		a.spriteDraw(ops, a.rings[knobgrid.LitThrough(v)], cx-ringSpriteSide/2, cy-ringSpriteSide/2)
		a.spriteDraw(ops, a.knobs[int(math.Round(knobgrid.PointerDegrees(v)))], cx-knobSpriteSide/2, cy-knobSpriteSide/2)
	}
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
			if atlas == nil || atlas.scale != scale {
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
