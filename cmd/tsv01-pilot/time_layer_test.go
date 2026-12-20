//go:build linux && tsv01_pilot && payload && eve_native && !eve_glass_primary

package main

import (
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
)

func TestSoftformClockTicksReusePreparedFrame(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		w, h := 1280, 800
		if portrait {
			w, h = h, w
		}
		now := time.Date(2026, 12, 20, 7, 15, 0, 0, time.FixedZone("CST", -6*3600))
		d := &glass.Daily{ClockValid: true, Connected: true, Count: 2}
		d.Times[0] = glass.Countdown{ID: "a", Name: "First timer", Seconds: 90, Total: 120}
		d.Times[1] = glass.Countdown{ID: "b", Name: "Second timer", Seconds: 40, Total: 120, Paused: true}
		m := glass.Model{Prefs: glass.Preferences{Native: true, Enabled: true}, Page: "clock", Day: d, Portrait: portrait}
		k := keyFor(m, w, h, now)
		static := m
		static.Day = &k.clock
		v := glass.PilotDrawLayered(static, now, nil, new(atomic.Bool), nil)
		if !v.Soft || len(v.TimeWidgets()) != 3 {
			t.Fatalf("clock and countdown geometry missing, portrait=%t", portrait)
		}
		sink := new(nativeSink)
		s := submission{Sink: sink}
		p := &page{model: m, wall: func() time.Time { return now }, current: &screen{frameKey: k, view: v}}
		q, _, err := s.composeTime(p, nil, nil)
		if err != nil || len(q) == 0 {
			t.Fatalf("initial submission: %v", err)
		}
		before := sink.uploaded
		first := slices.Clone(q)
		ticked := *d
		ticked.Times[0].Seconds--
		now = now.Add(time.Minute)
		p.model.Day = &ticked
		if keyFor(p.model, w, h, now) != k {
			t.Fatal("clock minute or timer tick changed the static cache key")
		}
		q, _, err = s.composeTime(p, nil, nil)
		if err != nil || slices.Equal(first, q) || sink.uploaded != before {
			t.Fatalf("updated digits or hands failed to reuse textures: %v", err)
		}
		ticked.Times[0].Paused = true
		if keyFor(p.model, w, h, now) == k {
			t.Fatal("timer status change did not invalidate controls")
		}
	}
}
