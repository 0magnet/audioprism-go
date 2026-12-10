//go:build js && wasm

package main

import (
	"fmt"
	"image"
	"math"
	"strings"
	"syscall/js"

	"github.com/0magnet/audioprism-go/pkg/knobatlas"
	"github.com/0magnet/audioprism-go/pkg/knobgrid"
)

// spritesAtlasURL is the atlas as a PNG data URL, drawn through a canvas.
// ImageData takes straight alpha, so the premultiplied atlas is divided back.
func spritesAtlasURL(doc js.Value, atlas *knobatlas.Atlas) string {
	size := atlas.Image.Bounds().Size()
	straight := make([]byte, len(atlas.Image.Pix))
	for i := 0; i < len(straight); i += 4 {
		a := atlas.Image.Pix[i+3]
		straight[i+3] = a
		if a == 0 {
			continue
		}
		for c := range 3 {
			straight[i+c] = byte(min(255, (int(atlas.Image.Pix[i+c])*255+int(a)/2)/int(a))) //nolint:gosec // min keeps it within a byte
		}
	}
	canvas := doc.Call("createElement", "canvas")
	canvas.Set("width", size.X)
	canvas.Set("height", size.Y)
	pix := js.Global().Get("Uint8ClampedArray").New(len(straight))
	js.CopyBytesToJS(pix, straight)
	canvas.Call("getContext", "2d").Call("putImageData", js.Global().Get("ImageData").New(pix, size.X, size.Y), 0, 0)
	return canvas.Call("toDataURL", "image/png").String()
}

// spritesControl is one control's elements and the sprites they show.
type spritesControl struct {
	knob, ring js.Value
	chars      [knobgrid.ReadoutChars]js.Value
	shown      knobatlas.Control
}

// spritesStart builds the panel in the DOM, an element for each control and
// in it one for its readout window, each character, its ring and its knob,
// every one a window onto the atlas. It returns what draws a frame: the
// background-position of each element whose sprite changed.
func spritesStart(doc js.Value, atlas *knobatlas.Atlas) frameDrawer {
	scale := atlas.Scale
	// px is a length of device pixels in CSS pixels.
	px := func(devicePixels float64) string {
		return strings.TrimSuffix(fmt.Sprintf("%.4f", devicePixels/scale), ".0000") + "px"
	}
	// devicePixel snaps a logical length to the device pixel grid, as the Gio
	// and WebGL contenders do.
	devicePixel := func(logical float64) float64 { return math.Round(logical * scale) }
	atlasSize := atlas.Image.Bounds().Size()

	style := doc.Call("createElement", "style")
	style.Set("textContent", fmt.Sprintf(
		"#panel{position:relative;width:%dpx;height:%dpx;}"+
			".punit{position:absolute;}"+
			".sprite{position:absolute;display:block;background-repeat:no-repeat;background-size:%s %s;background-image:url(%s);}",
		knobgrid.Width, knobgrid.Height, px(float64(atlasSize.X)), px(float64(atlasSize.Y)), spritesAtlasURL(doc, atlas)))
	doc.Get("head").Call("appendChild", style)

	// position is the background-position that shows the sprite at src.
	positions := map[image.Point]js.Value{}
	position := func(src image.Rectangle) js.Value {
		if src.Empty() {
			return js.ValueOf("0 -100000px")
		}
		v, ok := positions[src.Min]
		if !ok {
			v = js.ValueOf("-" + px(float64(src.Min.X)) + " -" + px(float64(src.Min.Y)))
			positions[src.Min] = v
		}
		return v
	}
	spriteMarkup := func(b *strings.Builder, class string, src image.Rectangle, left, top float64) {
		fmt.Fprintf(b, `<span class="sprite %s" style="left:%s;top:%s;width:%s;height:%s"></span>`,
			class, px(left), px(top), px(float64(src.Dx())), px(float64(src.Dy())))
	}

	// Sizes only: every control's sprites are as big as control 0's.
	c := atlas.ControlAt(0, 0)
	var markup strings.Builder
	for i := range knobgrid.Count {
		cx, cy := knobgrid.CellOrigin(i)
		cellX, cellY := devicePixel(cx), devicePixel(cy)
		fmt.Fprintf(&markup, `<div class="punit" style="left:%s;top:%s">`, px(cellX), px(cellY))
		wx, wy := knobatlas.WindowOrigin(i)
		// The characters sit in the window, a sprite of its own holding them.
		fmt.Fprintf(&markup, `<span class="sprite dmdwin" style="left:%s;top:%s;width:%s;height:%s">`,
			px(devicePixel(wx)-cellX), px(devicePixel(wy)-cellY), px(float64(c.Window.Dx())), px(float64(c.Window.Dy())))
		glyph := atlas.Glyphs['0']
		for k := range knobgrid.ReadoutChars {
			x, y := knobatlas.CharOrigin(i, k)
			spriteMarkup(&markup, "dmdch", glyph, devicePixel(x)-devicePixel(wx), devicePixel(y)-devicePixel(wy))
		}
		markup.WriteString(`</span>`)
		x, y := knobatlas.RingOrigin(i)
		spriteMarkup(&markup, "ring", c.Ring, devicePixel(x)-cellX, devicePixel(y)-cellY)
		x, y = knobatlas.KnobOrigin(i)
		spriteMarkup(&markup, "knob", c.Knob, devicePixel(x)-cellX, devicePixel(y)-cellY)
		markup.WriteString(`</div>`)
	}
	panel := doc.Call("createElement", "div")
	panel.Set("id", "panel")
	panel.Set("innerHTML", markup.String())
	doc.Get("body").Call("appendChild", panel)

	controls := make([]spritesControl, knobgrid.Count)
	cells := panel.Get("children")
	for i := range controls {
		cell := cells.Index(i)
		window := cell.Call("querySelector", ".dmdwin")
		window.Get("style").Set("backgroundPosition", position(atlas.Window))
		controls[i].ring = cell.Call("querySelector", ".ring").Get("style")
		controls[i].knob = cell.Call("querySelector", ".knob").Get("style")
		chars := window.Get("children")
		for k := range controls[i].chars {
			controls[i].chars[k] = chars.Index(k).Get("style")
		}
		// Unlike every sprite a frame shows, so the first frame sets them all.
		controls[i].shown.Ring = image.Rect(-1, -1, 0, 0)
		controls[i].shown.Knob = controls[i].shown.Ring
		for k := range controls[i].shown.Chars {
			controls[i].shown.Chars[k] = controls[i].shown.Ring
		}
	}
	// Every sprite's position is made now, so a frame only looks them up.
	for _, r := range atlas.Knobs {
		position(r)
	}
	for _, r := range atlas.Rings {
		position(r)
	}
	for _, r := range atlas.Glyphs {
		position(r)
	}
	blank := position(image.Rectangle{})

	return func(seconds float64) {
		for i := range controls {
			c := &controls[i]
			now := atlas.ControlAt(i, seconds)
			if now.Knob != c.shown.Knob {
				c.knob.Set("backgroundPosition", positions[now.Knob.Min])
			}
			if now.Ring != c.shown.Ring {
				c.ring.Set("backgroundPosition", positions[now.Ring.Min])
			}
			for k, g := range now.Chars {
				if g == c.shown.Chars[k] {
					continue
				}
				if g.Empty() {
					c.chars[k].Set("backgroundPosition", blank)
				} else {
					c.chars[k].Set("backgroundPosition", positions[g.Min])
				}
			}
			c.shown = now
		}
	}
}
