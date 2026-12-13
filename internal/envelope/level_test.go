package envelope

import (
	"math"
	"testing"
	"time"
)

func TestLevel(t *testing.T) {
	at := time.Unix(1, 0)
	var l Level
	push := func(n int16) float64 {
		at = at.Add(20 * time.Millisecond)
		l.Push(RMS([]int16{n, -n}), at)
		return l.Read(at)
	}
	for _, n := range []int16{0, 32, 128} {
		if push(n) != 0 {
			t.Fatal("floor")
		}
	}
	if RMS([]int16{-32768, 32767}) < 32767 {
		t.Fatal("overflow")
	}
	low := push(256)
	peak := push(32767)
	if low <= 0 || low > .1 || peak <= low || peak > .55 {
		t.Fatal(low, peak)
	}
	for range 20 {
		peak = push(-32768)
	}
	pause := push(0)
	if peak > 1 || peak < .99 || pause >= peak || pause < .8 {
		t.Fatal(peak, pause)
	}
	for range 24 {
		pause = push(0)
	}
	if pause > .02 || l.Read(at.Add(200*time.Millisecond)) != 0 || l.Read(at.Add(-time.Second)) != 0 {
		t.Fatal("expiry")
	}
	for _, n := range []int{64, 256, 2048, 8192, 32767} {
		var p [320]int16
		for i := range p {
			p[i] = int16(float64(n) * math.Sin(float64(i)*math.Pi/40))
		}
		var v Level
		for j := range 5 {
			v.Push(RMS(p[:]), at.Add(time.Duration(j-4)*20*time.Millisecond))
		}
		t.Log(n, RMS(p[:]), v.Read(at))
	}
}
func BenchmarkEnvelope(b *testing.B) {
	for _, n := range []int{320, 1920} {
		name := "capture"
		if n == 1920 {
			name = "reply"
		}
		b.Run(name, func(b *testing.B) {
			p := make([]int16, n)
			var l Level
			for b.Loop() {
				l.Push(RMS(p), time.Now())
			}
		})
	}
}
