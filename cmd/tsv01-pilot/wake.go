//go:build linux && tsv01_pilot && payload && eve_native && !eve_glass_primary

package main

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/ygelfand/LANovo/internal/hardware/mic"
	"github.com/ygelfand/LANovo/internal/hardware/speaker"
	"github.com/ygelfand/LANovo/internal/kitchen"
)

// Speaker-dependent isolated phrase recognition. Only normalized spectral
// envelopes are enrolled. No audio or templates go to Core.
type spectrum [16]float64
type phrase []spectrum

const wakePath = kitchen.Root + "/hey-eve.json"

var coefficients = func() (out [48]float64) {
	for i := range out {
		hz := 150 * math.Pow(40, float64(i)/47)
		out[i] = 2 * math.Cos(2*math.Pi*hz/16000)
	}
	return
}()

func features(samples []int16) (out spectrum) {
	// Goertzel filters on a 20ms Hamming window, log energy grouped into
	// bands. Remove overall gain and normalize for cosine distance.
	var window [320]float64
	for i, x := range samples {
		window[i] = float64(x) * (.54 - .46*math.Cos(2*math.Pi*float64(i)/319))
	}
	for k, c := range coefficients {
		var a, b float64
		for _, x := range window {
			a, b = x+c*a-b, a
		}
		out[k/3] += a*a + b*b - c*a*b
	}
	var mean, norm float64
	for i, v := range out {
		out[i] = math.Log1p(max(v, 0))
		mean += out[i] / 16
	}
	for i := range out {
		out[i] -= mean
		norm += out[i] * out[i]
	}
	for i := range out {
		out[i] /= math.Sqrt(norm + 1e-10)
	}
	return
}

func distance(a, b phrase) float64 {
	if len(a) < 18 || len(b) < 18 || len(a) > 85 || len(b) > 85 || len(a)*3 < len(b)*2 || len(b)*3 < len(a)*2 {
		return 1
	}
	last := make([]float64, len(b)+1)
	next := make([]float64, len(last))
	for j := 1; j < len(last); j++ {
		last[j] = math.Inf(1)
	}
	for i, x := range a {
		next[0] = math.Inf(1)
		for j, y := range b {
			cost := 1.
			for k := range x {
				cost -= x[k] * y[k]
			}
			next[j+1] = cost + min(last[j], last[j+1]+.04, next[j]+.04)
			if math.Abs(float64(i)/float64(len(a))-float64(j)/float64(len(b))) > .25 {
				next[j+1] = math.Inf(1)
			}
		}
		last, next = next, last
	}
	return last[len(b)] / float64(max(len(a), len(b)))
}

type wakeState struct {
	templates []phrase
	result    chan phrase
	cancel    context.CancelFunc
	training  bool
	next      time.Time
	hint      string
}

func (w *wakeState) stop() {
	if w.cancel != nil {
		w.cancel()
	}
	w.cancel = nil
	w.result = nil
	w.training = false
}
func (w *wakeState) label() string {
	if w.training {
		return "Say Hey EVE now"
	}
	if len(w.templates) == 3 {
		return "On · tap to erase"
	}
	if w.hint != "" {
		return w.hint
	}
	return fmt.Sprintf("Personal · %d of 3", len(w.templates)+1)
}
func (w *wakeState) matches(p phrase) bool {
	hits := 0
	for _, t := range w.templates {
		if distance(t, p) < .24 {
			hits++
		}
	}
	return hits >= 2
}

func (n *nativePanel) listenWake(training bool) {
	w := &n.hotword
	w.stop()
	w.training = training
	ctx, cancel := context.WithCancel(n.home.ctx)
	w.cancel = cancel
	result := make(chan phrase, 1)
	w.result = result
	go func() {
		n.chat.input.Lock()
		defer n.chat.input.Unlock()
		var sample phrase
		var voiced, quiet int
		until := time.Now().Add(7 * time.Second)
		err := mic.Kitchen(ctx, n.permitted, func(frame []int16) bool {
			if training && time.Now().After(until) {
				return false
			}
			if speaker.Get().Sounding() {
				sample = nil
				voiced = 0
				quiet = 0
				return true
			}
			if rms(frame) > 145 {
				voiced++
				quiet = 0
			} else if voiced > 0 {
				quiet++
			}
			if voiced == 0 {
				return true
			}
			if quiet >= 14 {
				if len(sample) >= 31 && len(sample) <= 98 && voiced >= 12 {
					sample = sample[:len(sample)-13]
					return false
				}
				sample = nil
				voiced = 0
				quiet = 0
			} else if len(sample) < 100 {
				sample = append(sample, features(frame))
			}
			return true
		})
		if err != nil || quiet < 14 || !n.permitted() {
			sample = nil
		}
		result <- sample
	}()
}

func (n *nativePanel) wakeTick(now time.Time, idle, allowed bool) {
	w := &n.hotword
	if !allowed || n.chat.running.Load() || (!idle && !w.training) {
		w.stop()
		return
	}
	select {
	case sample := <-w.result:
		training := w.training
		w.stop()
		if training {
			if sample == nil || len(w.templates) > 0 && distance(w.templates[0], sample) > .32 {
				w.hint = "Retry Hey EVE"
				return
			}
			w.hint = ""
			w.templates = append(w.templates, sample)
			if len(w.templates) == 3 && kitchen.Save(wakePath, w.templates) != nil {
				w.templates = nil
				w.hint = "Save failed"
			}
		} else if sample != nil && w.matches(sample) && idle {
			n.asleep.Store(false)
			n.talk()
		} else if sample == nil {
			w.next = now.Add(time.Second)
		}
	default:
		if idle && len(w.templates) == 3 && w.result == nil && now.After(w.next) {
			n.listenWake(false)
		}
	}
}
