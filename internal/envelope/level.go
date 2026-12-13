// Package envelope reduces one native 20 ms PCM period to a visual scalar.
// The owner serializes access. No sample slices escape the callback.
package envelope

import (
	"math"
	"time"
)

func RMS(p []int16) float64 {
	if len(p) == 0 {
		return 0
	}
	var sum int64
	for _, v := range p {
		x := int64(v)
		sum += x * x
	}
	return math.Sqrt(float64(sum) / float64(len(p)))
}

type Level struct {
	at    time.Time
	value float64
}

func (l Level) Read(now time.Time) float64 {
	age := now.Sub(l.at)
	if age < 0 || age >= 200*time.Millisecond {
		return 0
	}
	return l.value * min(1, float64(200*time.Millisecond-age)/float64(120*time.Millisecond))
}
func (l *Level) Push(rms float64, now time.Time) {
	if !now.After(l.at) {
		return
	}
	target := math.Sqrt(min(1, max(0, (rms-128)/(8192-128))))
	v := l.Read(now)
	k := .15
	if target > v {
		k = .45
	}
	l.value = v + (target-v)*k
	l.at = now
}
