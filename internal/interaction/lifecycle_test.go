package interaction

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"testing"
	"time"
)

func path(t *testing.T, m *Machine, id uint64, events ...Event) {
	t.Helper()
	for _, e := range events {
		if !m.Apply(id, e) {
			t.Fatalf("event %d in %d", e, m.Snapshot().Phase)
		}
	}
}

var normal = []Event{Capture, SpeechEnd, STT, Intent, FirstText, TTS, Audio, Playback, Drained}

func TestEntryAndFences(t *testing.T) {
	for _, source := range []Source{Wake, Manual} {
		m := New()
		if id, _ := m.Begin(source, false, true); id != 0 {
			t.Fatal("disconnected")
		}
		if id, _ := m.Begin(source, true, false); id != 0 {
			t.Fatal("muted")
		}
		id, ctx := m.Begin(source, true, true)
		if m.Apply(id, Playback) || m.Apply(id, Drained) || m.Snapshot().Phase != Starting {
			t.Fatal("premature")
		}
		for _, e := range normal {
			if next, _ := m.Begin(Manual, true, true); next != 0 {
				t.Fatal("busy")
			}
			path(t, m, id, e)
		}
		if m.Snapshot().Phase != Idle || ctx.Err() != context.Canceled || m.Session() != "" {
			t.Fatal("cleanup")
		}
		next, _ := m.Begin(Wake, true, true)
		for e := Activation; e < eventCount; e++ {
			if m.Apply(id, e) {
				t.Fatal("late")
			}
		}
		if next == id || m.Snapshot().Phase != Starting {
			t.Fatal("generation")
		}
	}
}
func TestCancelEveryStage(t *testing.T) {
	for i := range len(normal) + 1 {
		m, _ := NewSimulation(9 * time.Second)
		id, ctx := m.Begin(Wake, true, true)
		path(t, m, id, normal[:i]...)
		path(t, m, id, Stop)
		if ctx.Err() == nil || m.Snapshot().Phase != Cancelled || m.Apply(id, Audio) || m.Session() != "" {
			t.Fatal(i)
		}
		if next, _ := m.Begin(Manual, true, true); next <= id {
			t.Fatal("restart")
		}
	}
}
func TestResultAndFailure(t *testing.T) {
	m := New()
	now := time.Now()
	m.now = func() time.Time { return now }
	id, ctx := m.Begin(Wake, true, true)
	path(t, m, id, Capture, STT, RequestConfirmation, Confirmed)
	if m.Snapshot().Phase != Success || ctx.Err() == nil {
		t.Fatal("result")
	}
	now = now.Add(2 * time.Second)
	if m.Snapshot().Phase != Idle {
		t.Fatal("expiry")
	}
	id, ctx = m.Begin(Manual, true, true)
	path(t, m, id, Capture, SpeechEnd, TTS, Audio, Playback, Underrun)
	if m.Snapshot().Phase != Replying {
		t.Fatal("buffering")
	}
	path(t, m, id, Playback, Failure)
	if m.Snapshot().Phase != Failed || ctx.Err() == nil || m.Apply(id, Drained) {
		t.Fatal("error")
	}
}
func TestBoundedFollowUp(t *testing.T) {
	for _, window := range []time.Duration{7 * time.Second, 11 * time.Second, -1} {
		if _, ok := NewSimulation(window); ok {
			t.Fatal(window)
		}
	}
	for _, which := range []string{"timeout", "mute", "loss", "foreign", "stop", "replace", "continue"} {
		t.Run(which, func(t *testing.T) {
			now := time.Now()
			m, _ := NewSimulation(9 * time.Second)
			m.now = func() time.Time { return now }
			id, ctx := m.Begin(Manual, true, true)
			path(t, m, id, normal[:8]...)
			now = now.Add(30 * time.Second)
			if m.Session() != "" {
				t.Fatal("opened before playback ended")
			}
			path(t, m, id, Drained)
			h := m.Session()
			if h == "" || !m.Snapshot().Seen[Window] {
				t.Fatal("missing")
			}
			now = now.Add(8999 * time.Millisecond)
			if m.Session() != h {
				t.Fatal("early expiry")
			}
			switch which {
			case "timeout":
				now = now.Add(time.Millisecond)
				m.Snapshot()
			case "mute":
				m.Continue(h, true, false)
			case "loss":
				m.Continue(h, false, true)
			case "foreign":
				m.Continue("invalid", true, true)
			case "stop":
				m.Apply(id, Stop)
			case "replace":
				m.Begin(Wake, true, true)
			case "continue":
				next, _ := m.Continue(h, true, true)
				if next <= id || m.Apply(id, Playback) {
					t.Fatal("reused")
				}
				path(t, m, next, normal...)
				if m.Snapshot().Phase != Idle {
					t.Fatal("second follow-up")
				}
			}
			if m.Session() != "" || ctx.Err() == nil {
				t.Fatal("leak")
			}
		})
	}
}
func TestIndependentTerminals(t *testing.T) {
	var wg sync.WaitGroup
	handles := make(chan string, 5)
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m, _ := NewSimulation(8 * time.Second)
			id, _ := m.Begin(Wake, true, true)
			for _, e := range normal {
				m.Apply(id, e)
			}
			handles <- m.Session()
			m.Apply(id, Stop)
		}()
	}
	wg.Wait()
	close(handles)
	seen := map[string]bool{}
	for h := range handles {
		if h == "" || seen[h] {
			t.Fatal("isolation")
		}
		seen[h] = true
	}
}
func distribution(t *testing.T, name string, ds []time.Duration) {
	sort.Slice(ds, func(i, j int) bool { return ds[i] < ds[j] })
	t.Logf("%s n=%d median=%v p95=%v", name, len(ds), ds[len(ds)/2], ds[(95*len(ds)+99)/100-1])
}
func TestScriptedLatency(t *testing.T) {
	// Same post-commit 1.2 s PCM track, 40 ms packets delivered every
	// 30..34 ms, deterministic initial network jitter. No inference or I/O.
	for _, mode := range []string{"stream", "whole", "delayed"} {
		var timings [eventCount][]time.Duration
		for i := range 101 {
			now := time.Now()
			start := now
			m, _ := NewSimulation(9 * time.Second)
			m.now = func() time.Time { return now }
			id, _ := m.Begin(Wake, true, true)
			tick := func(e Event, ms int) { now = start.Add(time.Duration(ms) * time.Millisecond); path(t, m, id, e) }
			tick(Capture, 20)
			tick(SpeechEnd, 1020)
			tick(STT, 1210)
			tick(Intent, 1230)
			tick(FirstText, 1420)
			tick(TTS, 1900)
			first := 2000 + i%41
			spacing := 30 + i%5
			if mode == "delayed" {
				first += 600
			}
			if mode == "whole" {
				first += 29 * spacing
			}
			tick(Audio, first)
			play := first + 20
			if mode != "whole" {
				play += 16 * spacing
			}
			tick(Playback, play)
			tick(Drained, play+1200)
			now = start.Add(time.Duration(play+10200) * time.Millisecond)
			s := m.Snapshot()
			for e, ok := range s.Seen {
				if ok {
					timings[e] = append(timings[e], s.Offset[e])
				}
			}
			m.Apply(id, Stop)
		}
		for e, ds := range timings {
			if len(ds) > 0 {
				distribution(t, fmt.Sprintf("%s/%d", mode, e), ds)
			}
		}
	}
	var stop, cleanup []time.Duration
	for i := range 1001 {
		m := New()
		id, ctx := m.Begin(Manual, true, true)
		path(t, m, id, normal[:i%9]...)
		ready, done := make(chan struct{}), make(chan struct{})
		go func() { close(ready); <-ctx.Done(); close(done) }()
		<-ready
		at := time.Now()
		m.Apply(id, Stop)
		stop = append(stop, time.Since(at))
		<-done
		cleanup = append(cleanup, time.Since(at))
	}
	distribution(t, "local cancel", stop)
	distribution(t, "worker exit", cleanup)
}
