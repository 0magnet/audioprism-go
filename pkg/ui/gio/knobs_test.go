package ui

import (
	"testing"

	"github.com/0magnet/gio/op"
)

func TestKnobsFrameDraw(t *testing.T) {
	var ops op.Ops
	knobsAtlasMake(1).knobsFrameDraw(&ops, 12.3)
}
