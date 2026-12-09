package benchsignal

import (
	"testing"
	"time"
)

func TestSignalSameEverywhere(t *testing.T) {
	a, b := &Signal{Rate: 24000}, &Signal{Rate: 24000}
	whole := make([]float32, 1000)
	a.Fill(whole)
	first, second := make([]float32, 300), make([]float32, 700)
	b.Fill(first)
	b.Fill(second)
	parts := append(first, second...)
	for i := range whole {
		if whole[i] != parts[i] {
			t.Fatalf("sample %d: %v filled at once, %v in two parts", i, whole[i], parts[i])
		}
		if whole[i] > 1 || whole[i] < -1 {
			t.Fatalf("sample %d is %v, outside [-1, 1]", i, whole[i])
		}
	}
}

func TestStreamKeepsRealTime(t *testing.T) {
	const rate, chunk = 24000, 240
	stop := make(chan struct{})
	got := make(chan int, 1000)
	go Stream(rate, chunk, func(p []float32) { got <- len(p) }, stop)
	time.Sleep(500 * time.Millisecond)
	close(stop)
	n := 0
	for len(got) > 0 {
		n += <-got
	}
	if n < rate/2*8/10 || n > rate/2*12/10 {
		t.Fatalf("%d samples in half a second at %d Hz", n, rate)
	}
}
