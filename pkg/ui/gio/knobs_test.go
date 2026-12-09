package ui

import (
	"image"
	"math"
	"testing"

	"github.com/0magnet/gio/op"

	"github.com/0magnet/audioprism-go/pkg/knobgrid"
)

func TestKnobsAtlasHoldsEverySprite(t *testing.T) {
	a := knobsAtlasMake(1)
	inside := func(what string, r image.Rectangle) {
		if r.Empty() || !r.In(a.img.Bounds()) {
			t.Errorf("%s at %v, outside the atlas %v", what, r, a.img.Bounds())
		}
	}
	for deg := -135; deg <= 135; deg++ {
		inside("knob", a.knobs[deg])
	}
	for k, r := range a.rings {
		inside("ring "+string(rune('0'+k)), r)
	}
	inside("window", a.window)
	for i := range len(readoutChars) {
		inside("glyph "+readoutChars[i:i+1], a.glyphs[readoutChars[i]])
	}
	// Every pointer angle and readout a frame can ask for is in the atlas.
	for i := range knobgrid.Count {
		for s := 0.0; s < 30; s += 0.7 {
			v := knobgrid.Value(i, s)
			if _, ok := a.knobs[int(math.Round(knobgrid.PointerDegrees(v)))]; !ok {
				t.Fatalf("no knob for %v degrees", knobgrid.PointerDegrees(v))
			}
		}
	}
	var ops op.Ops
	a.knobsFrameDraw(&ops, 12.3)
}
