package ui

import (
	"image"
	"math"
	"testing"

	"github.com/0magnet/gio/op"

	sg "github.com/0magnet/audioprism-go/pkg/spectrogram"
)

func TestViewDropsTilesThatScrolledOut(t *testing.T) {
	v := &view{h: 4, tiles: map[int]*tile{}}
	col := make([]byte, 4*4)
	for range tileW + 8 {
		v.put(col)
	}
	if len(v.tiles) != 2 {
		t.Fatalf("%d tiles for %d columns, want 2", len(v.tiles), tileW+8)
	}
	var ops op.Ops
	v.paint(&ops, image.Pt(640, 4))
	if len(v.tiles) != 2 {
		t.Fatalf("a window wider than every column dropped a tile: %d left", len(v.tiles))
	}
	v.paint(&ops, image.Pt(8, 4))
	if _, ok := v.tiles[0]; ok || len(v.tiles) != 1 {
		t.Fatalf("an 8 pixel window still holds the first tile, which is all off screen: %d tiles", len(v.tiles))
	}
}

func TestColumnsPutLowFrequenciesAtTheBottom(t *testing.T) {
	sg.S.SetDFTSize(1024)
	sg.S.SetOverlap(0.5)
	const h = 120
	c := &columns{h: h}
	p := make([]float32, sg.SampleRate)
	for i := range p {
		p[i] = float32(math.Sin(2 * math.Pi * 500 * float64(i) / sg.SampleRate))
	}
	c.push(p)
	cols := c.take()
	if want := (sg.SampleRate - 512) / sg.S.StepSize(); len(cols) < want-1 || len(cols) > want+1 {
		t.Fatalf("%d columns from a second of audio, want about %d", len(cols), want)
	}
	last := cols[len(cols)-1]
	brightest, at := 0, 0
	for y := range h {
		if s := int(last[y*4]) + int(last[y*4+1]) + int(last[y*4+2]); s > brightest {
			brightest, at = s, y
		}
	}
	// 500 Hz of the 12 kHz shown is 1/24 of the way up from the bottom row.
	if want := h - 1 - h*500/12000; at < want-2 || at > want+2 {
		t.Fatalf("500 Hz is brightest at row %d of %d, want about %d", at, h, want)
	}
}
