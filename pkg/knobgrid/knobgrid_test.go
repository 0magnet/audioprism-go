package knobgrid

import (
	"strings"
	"testing"
)

func TestValueStaysInRange(t *testing.T) {
	for i := range Count {
		for s := 0.0; s < 20; s += 0.37 {
			if v := Value(i, s); v < 0 || v > 1 {
				t.Fatalf("Value(%d, %v) = %v", i, s, v)
			}
		}
	}
}

func TestReadoutIsAlwaysItsWidth(t *testing.T) {
	for _, v := range []float64{0, 0.05, 0.5, 1} {
		if got := Readout(v); len(got) != ReadoutChars {
			t.Errorf("Readout(%v) = %q", v, got)
		}
	}
}

func TestLitListRunsToLitThrough(t *testing.T) {
	if got := LitList(0); got != "0" {
		t.Errorf("LitList(0) = %q", got)
	}
	if got := LitList(1); len(strings.Fields(got)) != LEDs {
		t.Errorf("LitList(1) = %q", got)
	}
}

func TestReadoutPathsDrawEveryDot(t *testing.T) {
	lit, dark := ReadoutPaths("12.5")
	if n := strings.Count(lit, "M") + strings.Count(dark, "M"); n != ReadoutChars*35 {
		t.Errorf("%d dots, want %d", n, ReadoutChars*35)
	}
}
