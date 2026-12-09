// Package framestats records when frames were drawn and reports the
// intervals between them, the same way for every frontend.
package framestats

import (
	"encoding/json"
	"sort"
	"time"
)

// Recorder holds the frame times. The zero value is ready.
type Recorder struct {
	// Warmup is how long after the first frame to wait before recording:
	// the first frames include start-up work no later frame repeats.
	Warmup    time.Duration
	first     time.Time
	last      time.Time
	intervals []float64
	columns   int
}

// Frame records a frame drawn at now that put up columns new columns.
func (r *Recorder) Frame(now time.Time, columns int) {
	if r.first.IsZero() {
		r.first = now
	}
	if now.Sub(r.first) < r.Warmup {
		return
	}
	if !r.last.IsZero() {
		r.intervals = append(r.intervals, float64(now.Sub(r.last))/float64(time.Millisecond))
	}
	r.last = now
	r.columns += columns
}

// Report is what a benchmark run prints, as one JSON line.
type Report struct {
	Frontend string `json:"frontend"`
	// Scene is what was drawn, where a frontend draws more than one.
	Scene    string  `json:"scene,omitempty"`
	Frames   int     `json:"frames"`
	Columns  int     `json:"columns"`
	FPS      float64 `json:"fps"`
	MedianMs float64 `json:"median_ms"`
	P99Ms    float64 `json:"p99_ms"`
	MaxMs    float64 `json:"max_ms"`
	// Late counts the intervals over 1.5 times the median: frames missed.
	Late int `json:"late"`
}

// Report summarizes the frames recorded so far.
func (r *Recorder) Report(frontend string) Report {
	rep := Report{Frontend: frontend, Frames: len(r.intervals), Columns: r.columns}
	if len(r.intervals) == 0 {
		return rep
	}
	sorted := append([]float64(nil), r.intervals...)
	sort.Float64s(sorted)
	total := 0.0
	for _, v := range sorted {
		total += v
	}
	rep.FPS = float64(len(sorted)) / total * 1000
	rep.MedianMs = sorted[len(sorted)/2]
	rep.P99Ms = sorted[len(sorted)*99/100]
	rep.MaxMs = sorted[len(sorted)-1]
	for _, v := range sorted {
		if v > 1.5*rep.MedianMs {
			rep.Late++
		}
	}
	return rep
}

// JSON is the report as one line of JSON.
func (rep Report) JSON() string {
	b, err := json.Marshal(rep)
	if err != nil {
		return "{}"
	}
	return string(b)
}
