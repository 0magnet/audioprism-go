package framestats

import (
	"testing"
	"time"
)

func TestReport(t *testing.T) {
	var r Recorder
	at := time.Unix(0, 0)
	for i := range 101 {
		step := 16 * time.Millisecond
		if i == 50 {
			step = 50 * time.Millisecond
		}
		at = at.Add(step)
		r.Frame(at, 2)
	}
	rep := r.Report("test")
	if rep.Frames != 100 || rep.Columns != 202 {
		t.Fatalf("frames %d columns %d, want 100 and 202", rep.Frames, rep.Columns)
	}
	if rep.MedianMs != 16 || rep.MaxMs != 50 || rep.Late != 1 {
		t.Fatalf("median %v max %v late %d, want 16, 50 and 1", rep.MedianMs, rep.MaxMs, rep.Late)
	}
}

func TestWarmupSkipsTheFirstFrames(t *testing.T) {
	r := Recorder{Warmup: time.Second}
	at := time.Unix(0, 0)
	for range 200 {
		r.Frame(at, 1)
		at = at.Add(10 * time.Millisecond)
	}
	if rep := r.Report("test"); rep.Frames != 99 || rep.Columns != 100 {
		t.Fatalf("frames %d columns %d, want 99 and 100 after a second's warm-up", rep.Frames, rep.Columns)
	}
}
