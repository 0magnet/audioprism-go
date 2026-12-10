// Package knobatlas draws every part of the knob grid (pkg/knobgrid) once,
// on the CPU, into one atlas image, and says where each part is in it and
// where on the panel it goes each frame. A frontend uploads the image once
// and copies whole-pixel rectangles out of it: a knob for each whole degree,
// a ring for each count of LEDs lit, a readout's window and the lit dots of
// each character. It imports no graphics library, so Gio, WebGL and the DOM
// draw from the same image.
package knobatlas

import (
	"image"
	"image/color"
	"math"

	"github.com/0magnet/audioprism-go/pkg/knobgrid"
)

// Panel colors, chaosrack's defaults (panel.css).
var (
	Background     = color.NRGBA{R: 0x14, G: 0x18, B: 0x1c, A: 0xff}
	colorLED       = color.NRGBA{R: 0xff, G: 0x3b, B: 0x30, A: 0xff}
	colorLEDGlow   = color.NRGBA{R: 0xff, G: 0x2a, B: 0x20, A: 0xff}
	colorLEDDark   = color.NRGBA{R: 0x17, G: 0x00, B: 0x00, A: 0xff}
	colorLEDBorder = color.NRGBA{R: 0x3a, G: 0x00, B: 0x00, A: 0xff}
	colorRim       = color.NRGBA{R: 0x11, G: 0x11, B: 0x11, A: 0xff}
	colorPointer   = color.NRGBA{R: 0xf0, G: 0xf0, B: 0xf0, A: 0xff}
	colorGlowWhite = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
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

// KnobSide is the side of a knob's sprite, its rim included.
const KnobSide = knobgrid.KnobDiameter + 4

// knobShader is a knob pointing deg degrees clockwise from straight up: its
// body lit from the upper left, its fine disc and its pointer, as
// chaosrack's .knob, .knob-fine and .knob-ptr paint them.
func knobShader(deg float64) shader {
	const c = KnobSide / 2
	r := knobgrid.KnobDiameter / 2.0
	f := knobgrid.FineDiameter / 2.0
	a := deg * math.Pi / 180
	dx, dy := math.Sin(a), -math.Cos(a)
	return func(x, y float64) premul {
		var p premul
		x, y = x-c, y-c
		d := math.Hypot(x, y)
		if d <= r+1 {
			p = premulOf(colorRim, 1)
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
			p = premulOf(colorRim, 1)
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
				p = p.over(premulOf(colorPointer, 1))
			} else if edge < 1.5 {
				p = p.over(premulOf(colorGlowWhite, 0.55*(1-edge/1.5)))
			}
		}
		return p
	}
}

// RingSide is the side of a ring's sprite, room for the glow included.
const RingSide = 2*knobgrid.LEDRadius + knobgrid.LEDDiameter + 6

// ringShader is an LED ring lit from its first LED through litThrough.
func ringShader(litThrough int) shader {
	const c = RingSide / 2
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
				p = p.over(premulOf(colorLED, 1))
			case k <= litThrough:
				// box-shadow: 0 0 4px var(--led-glow)
				p = p.over(premulOf(colorLEDGlow, 0.6*(1-(d-r)/3)))
			case d <= r-1:
				p = p.over(premulOf(colorLEDDark, 1))
			case d <= r:
				p = p.over(premulOf(colorLEDBorder, 1))
			}
		}
		return p
	}
}

// A readout's window, its border included, where its first dot is, and the
// size of one character's dots.
const (
	WindowWidth  = knobgrid.ReadoutDotsWide*knobgrid.ReadoutPitch + 2*knobgrid.ReadoutPad + 2
	WindowHeight = 7*knobgrid.ReadoutPitch + 4
	DotsLeft     = 1 + knobgrid.ReadoutPad
	DotsTop      = 2
	GlyphWidth   = 5 * knobgrid.ReadoutPitch
	GlyphHeight  = 7 * knobgrid.ReadoutPitch
)

// dotInside is whether a point, in dots from a dot's top left, is inside the
// dot: a square slightly smaller than its pitch, as chaosrack's dotmatrix
// draws it.
func dotInside(fx, fy float64) bool { return fx >= 0.1 && fx <= 0.9 && fy >= 0.1 && fy <= 0.9 }

// windowShader is a readout with nothing lit: every dot dark, as
// chaosrack's .dmd-off paints them.
func windowShader(x, y float64) premul {
	if x < 1 || y < 1 || x > WindowWidth-1 || y > WindowHeight-1 {
		return premulOf(colorLEDBorder, 1)
	}
	p := premulOf(colorLEDDark, 1)
	dx, dy := (x-DotsLeft)/knobgrid.ReadoutPitch, (y-DotsTop)/knobgrid.ReadoutPitch
	col, row := int(math.Floor(dx)), int(math.Floor(dy))
	if dx < 0 || dy < 0 || col >= knobgrid.ReadoutDotsWide || row >= 7 || (col+1)%6 == 0 {
		return p
	}
	if dotInside(dx-float64(col), dy-float64(row)) {
		return p.over(premulOf(colorLED, 0.07))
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
			return premulOf(colorLED, 1)
		}
		return premul{}
	}
}

// GlyphChars is every character a readout says. A space draws nothing.
const GlyphChars = "0123456789.-"

// spriteSamples is how many samples a side each pixel of a sprite takes.
const spriteSamples = 4

// The knob sprites run from KnobDegreesMin to KnobDegreesMax, one a degree.
const (
	KnobDegreesMin = -int(knobgrid.SweepDegrees / 2)
	KnobDegreesMax = int(knobgrid.SweepDegrees / 2)
)

// Width is how wide the atlas is, in device pixels.
const Width = 1024

// Atlas is every sprite of the panel at one scale, in one image of
// premultiplied RGBA, and where each one is in it.
type Atlas struct {
	// Scale is device pixels per logical pixel.
	Scale float64
	Image *image.RGBA
	// Knobs holds the knob pointing d degrees at d-KnobDegreesMin.
	Knobs  [KnobDegreesMax - KnobDegreesMin + 1]image.Rectangle
	Rings  [knobgrid.LEDs]image.Rectangle
	Window image.Rectangle
	// Glyphs holds each character of GlyphChars at its byte; every other
	// byte is empty and draws nothing.
	Glyphs [256]image.Rectangle
	// next is where the next sprite goes, and rowBottom where the row of
	// sprites it is in ends.
	next      image.Point
	rowBottom int
}

// place finds room for a sprite of w by h logical pixels and draws shade
// into it.
func (a *Atlas) place(w, h float64, shade shader) image.Rectangle {
	size := image.Pt(int(math.Ceil(w*a.Scale)), int(math.Ceil(h*a.Scale)))
	if a.next.X+size.X > Width {
		a.next = image.Pt(0, a.rowBottom)
	}
	r := image.Rectangle{Min: a.next, Max: a.next.Add(size)}
	a.next.X = r.Max.X
	a.rowBottom = max(a.rowBottom, r.Max.Y)
	if r.Max.Y > a.Image.Bounds().Max.Y {
		grown := image.NewRGBA(image.Rect(0, 0, Width, 2*r.Max.Y))
		copy(grown.Pix, a.Image.Pix)
		a.Image = grown
	}
	const n = spriteSamples * spriteSamples
	for py := range size.Y {
		for px := range size.X {
			var sum premul
			for sy := range spriteSamples {
				for sx := range spriteSamples {
					c := shade((float64(px)+(float64(sx)+0.5)/spriteSamples)/a.Scale,
						(float64(py)+(float64(sy)+0.5)/spriteSamples)/a.Scale)
					sum.r, sum.g, sum.b, sum.a = sum.r+c.r, sum.g+c.g, sum.b+c.b, sum.a+c.a
				}
			}
			i := a.Image.PixOffset(r.Min.X+px, r.Min.Y+py)
			a.Image.Pix[i] = uint8(sum.r / n * 255)
			a.Image.Pix[i+1] = uint8(sum.g / n * 255)
			a.Image.Pix[i+2] = uint8(sum.b / n * 255)
			a.Image.Pix[i+3] = uint8(sum.a / n * 255)
		}
	}
	return r
}

// New draws every sprite of the panel at scale device pixels per logical
// pixel.
func New(scale float64) *Atlas {
	a := &Atlas{Scale: scale, Image: image.NewRGBA(image.Rect(0, 0, Width, 256))}
	for deg := KnobDegreesMin; deg <= KnobDegreesMax; deg++ {
		a.Knobs[deg-KnobDegreesMin] = a.place(KnobSide, KnobSide, knobShader(float64(deg)))
	}
	for k := range a.Rings {
		a.Rings[k] = a.place(RingSide, RingSide, ringShader(k))
	}
	a.Window = a.place(WindowWidth, WindowHeight, windowShader)
	for i := range len(GlyphChars) {
		a.Glyphs[GlyphChars[i]] = a.place(GlyphWidth, GlyphHeight, glyphShader(GlyphChars[i]))
	}
	trimmed := image.NewRGBA(image.Rect(0, 0, Width, a.rowBottom))
	copy(trimmed.Pix, a.Image.Pix)
	a.Image = trimmed
	return a
}

// Control is the sprites control i shows at seconds into the run.
type Control struct {
	Window, Ring, Knob image.Rectangle
	// Chars are the readout's characters, empty where it shows a space.
	Chars [knobgrid.ReadoutChars]image.Rectangle
}

// ControlAt is what control i shows at seconds into the run. It does not
// allocate.
func (a *Atlas) ControlAt(i int, seconds float64) Control {
	v := knobgrid.Value(i, seconds)
	deg := int(math.Round(knobgrid.PointerDegrees(v)))
	c := Control{
		Window: a.Window,
		Ring:   a.Rings[knobgrid.LitThrough(v)],
		Knob:   a.Knobs[min(max(deg, KnobDegreesMin), KnobDegreesMax)-KnobDegreesMin],
	}
	text := knobgrid.ReadoutText(v)
	for k, char := range text {
		c.Chars[k] = a.Glyphs[char]
	}
	return c
}

// WindowOrigin is where control i's readout window goes. Each Origin is a
// sprite's top left corner in logical pixels from the panel's.
func WindowOrigin(i int) (x, y float64) {
	cx, cy := knobgrid.CellOrigin(i)
	return cx + knobgrid.CellWidth/2 - WindowWidth/2, cy + knobgrid.ReadoutTop
}

// CharOrigin is where character k of control i's readout goes.
func CharOrigin(i, k int) (x, y float64) {
	wx, wy := WindowOrigin(i)
	return wx + DotsLeft + float64(6*k)*knobgrid.ReadoutPitch, wy + DotsTop
}

// RingOrigin is where control i's LED ring goes.
func RingOrigin(i int) (x, y float64) {
	cx, cy := knobgrid.CellOrigin(i)
	return cx + knobgrid.CellWidth/2 - RingSide/2, cy + knobgrid.KnobCenterY - RingSide/2
}

// KnobOrigin is where control i's knob goes.
func KnobOrigin(i int) (x, y float64) {
	cx, cy := knobgrid.CellOrigin(i)
	return cx + knobgrid.CellWidth/2 - KnobSide/2, cy + knobgrid.KnobCenterY - KnobSide/2
}

// SpritesMax is the most sprites a frame draws: every control's window,
// readout characters, ring and knob.
const SpritesMax = knobgrid.Count * (3 + knobgrid.ReadoutChars)

// FrameSprites calls draw for every sprite of the panel at seconds into the
// run, back to front: src in the atlas, x and y in logical pixels. It does
// not allocate.
func (a *Atlas) FrameSprites(seconds float64, draw func(src image.Rectangle, x, y float64)) {
	for i := range knobgrid.Count {
		c := a.ControlAt(i, seconds)
		x, y := WindowOrigin(i)
		draw(c.Window, x, y)
		for k, g := range c.Chars {
			if !g.Empty() {
				x, y = CharOrigin(i, k)
				draw(g, x, y)
			}
		}
		x, y = RingOrigin(i)
		draw(c.Ring, x, y)
		x, y = KnobOrigin(i)
		draw(c.Knob, x, y)
	}
}
