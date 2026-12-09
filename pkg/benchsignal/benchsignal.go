// Package benchsignal is the test signal the frontends are benchmarked with:
// the same samples, at the same real-time pace, wherever it runs, so a
// difference between two frontends is the frontend's.
package benchsignal

import (
	"math"
	"time"
)

// SweepSeconds is how long the sweep takes from its lowest note to its highest.
const SweepSeconds = 8

// Signal is a log sweep from 100 Hz to 10 kHz, a steady 440 Hz tone and
// quiet noise from a fixed seed. It holds its own position, so two Signals
// at the same rate fill the same samples.
type Signal struct {
	Rate  int
	n     int
	phase float64
	noise uint32
}

// Fill writes the next len(p) samples into p.
func (s *Signal) Fill(p []float32) {
	if s.noise == 0 {
		s.noise = 2463534242
	}
	rate := float64(s.Rate)
	period := SweepSeconds * s.Rate
	for i := range p {
		t := float64(s.n%period) / rate
		freq := 100 * math.Pow(100, t/SweepSeconds)
		s.phase += 2 * math.Pi * freq / rate
		if s.phase > 2*math.Pi {
			s.phase -= 2 * math.Pi
		}
		s.noise ^= s.noise << 13
		s.noise ^= s.noise >> 17
		s.noise ^= s.noise << 5
		noise := float64(s.noise)/float64(math.MaxUint32) - 0.5
		tone := math.Sin(2 * math.Pi * 440 * float64(s.n) / rate)
		p[i] = float32(0.5*math.Sin(s.phase) + 0.25*tone + 0.05*noise)
		s.n++
	}
}

// Stream calls push with chunk samples at a time, as fast as a sound card at
// rate would deliver them, until stop is closed. push may keep the slice.
func Stream(rate, chunk int, push func([]float32), stop <-chan struct{}) {
	s := &Signal{Rate: rate}
	start := time.Now()
	sent := 0
	tick := time.NewTicker(time.Duration(chunk) * time.Second / time.Duration(rate))
	defer tick.Stop()
	for {
		select {
		case <-stop:
			return
		case now := <-tick.C:
			// By the clock, not by the tick count: a late tick catches up.
			due := int(now.Sub(start).Seconds() * float64(rate))
			for sent+chunk <= due {
				p := make([]float32, chunk)
				s.Fill(p)
				push(p)
				sent += chunk
			}
		}
	}
}
