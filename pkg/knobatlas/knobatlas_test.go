package knobatlas

import (
	"image"
	"testing"

	"github.com/0magnet/audioprism-go/pkg/knobgrid"
)

func TestNewHoldsEverySprite(t *testing.T) {
	a := New(1)
	inside := func(what string, r image.Rectangle) {
		if r.Empty() || !r.In(a.Image.Bounds()) {
			t.Errorf("%s at %v, outside the atlas %v", what, r, a.Image.Bounds())
		}
	}
	for k, r := range a.Knobs {
		inside("knob", r)
		for _, o := range a.Knobs[k+1:] {
			if r.Overlaps(o) {
				t.Fatalf("knobs at %v and %v overlap", r, o)
			}
		}
	}
	for _, r := range a.Rings {
		inside("ring", r)
	}
	inside("window", a.Window)
	for i := range len(GlyphChars) {
		inside("glyph "+GlyphChars[i:i+1], a.Glyphs[GlyphChars[i]])
	}
}

func TestFrameSpritesDrawsEveryControlWithoutAllocating(t *testing.T) {
	a := New(1)
	n := 0
	draw := func(src image.Rectangle, _, _ float64) {
		if src.Empty() {
			t.Fatal("an empty sprite drawn")
		}
		n++
	}
	a.FrameSprites(12.3, draw)
	if n < 3*knobgrid.Count || n > SpritesMax {
		t.Errorf("%d sprites, want %d to %d", n, 3*knobgrid.Count, SpritesMax)
	}
	if allocs := testing.AllocsPerRun(10, func() { a.FrameSprites(4.5, draw) }); allocs != 0 {
		t.Errorf("FrameSprites allocates %v times a frame", allocs)
	}
}
