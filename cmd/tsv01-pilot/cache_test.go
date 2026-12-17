//go:build linux && tsv01_pilot && payload && eve_synthetic && !eve_glass_primary

package main

import (
	"bytes"
	"crypto/sha256"
	"sync/atomic"
	"testing"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/libcountertop/pkg/display/shell"
)

func TestClockPatch(t *testing.T) {
	sh := shell.New()
	openGlass(sh)
	m := sh.Top().(*page).model
	var cancel atomic.Bool
	now := time.Date(2026, 12, 15, 13, 59, 0, 0, time.UTC)
	for _, m.Portrait = range []bool{false, true} {
		for _, m.Page = range []string{"", "Conversation"} {
			original := glass.PilotDraw(m, now, nil, &cancel, nil)
			before := sha256.Sum256(original.Pix)
			next := now.Add(time.Minute)
			times := map[string]time.Duration{}
			patched := glass.PilotDraw(m, next, original, &cancel, times)
			reference := glass.Render(m, next)
			if !bytes.Equal(patched.Pix, reference.Pix) || sha256.Sum256(original.Pix) != before || times["Background"] != 0 || times["Text"] == 0 {
				t.Fatalf("clock %q portrait=%t", m.Page, m.Portrait)
			}
			for x := 0; x < reference.Rect.Dx(); x += 23 {
				for y := 0; y < reference.Rect.Dy(); y += 23 {
					if patched.Tap(x, y) != reference.Tap(x, y) {
						t.Fatal("target mismatch")
					}
				}
			}
		}
	}
}

func TestWarmAndPressure(t *testing.T) {
	sh := shell.New()
	openGlass(sh)
	p := sh.Top().(*page)
	defer p.close()
	w := gg.SimpleWindow("test", 1280, 800, sh, func(w *gg.Window) {})
	wait := func() {
		t.Helper()
		end := time.Now().Add(8 * time.Second)
		for p.job != nil {
			if time.Now().After(end) {
				t.Fatal("painter timeout")
			}
			time.Sleep(time.Millisecond)
			w.FrameFn()
		}
	}
	// Cancel a speculative draw before its queued publication.
	now := time.Now()
	p.wall = func() time.Time { return now }
	k := keyFor(p.model, 1280, 800, now)
	p.prepare(w, k, now, true)
	p.cancelWork("touch")
	wait()
	if p.count() != 0 {
		t.Fatal("published cancelled pixels")
	}
	for tries := 0; tries < 10; tries++ {
		f, _ := p.resolve(w, 1280, 800, now)
		if f != nil {
			p.current = f
		}
		p.warm(w, now)
		if p.job == nil {
			break
		}
		wait()
	}
	if p.count() != 6 {
		t.Fatalf("warm slots=%d", p.count())
	}
	for range 10 {
		for _, a := range []string{"Apps", "Conversation", "Settings", "Home"} {
			p.apply(a)
			p.advance()
			f, hit := p.resolve(w, 1280, 800, now)
			if !hit || f.route() != a {
				t.Fatalf("miss %s", a)
			}
			p.current = f
		}
	}
	for _, name := range []string{"Microphone", "System", "Recovery"} {
		m := p.model
		m.Page = name
		p.serial++
		p.store(&request{frameKey: keyFor(m, 1280, 800, now), id: p.serial}, glass.Render(m, now))
	}
	if p.count() != 6 || p.count()*pixelBytes > 24<<20 {
		t.Fatal("cache budget")
	}
	for _, a := range destinations {
		m := p.model
		m.Apply(a)
		k := keyFor(m, 1280, 800, now)
		if p.find(&k) == nil {
			t.Fatal("lost priority", a)
		}
	}
	p.outgoing = p.frames[p.victim()]
	p.pressure(true)
	if p.count() != 3 || p.find(&p.current.frameKey) == nil || p.find(&p.outgoing.frameKey) == nil {
		t.Fatal("pressure eviction")
	}
	p.cancelFade()
	p.warm(w, now)
	if p.job != nil {
		t.Fatal("warm under pressure")
	}
}

func TestCadenceAndKeys(t *testing.T) {
	p := &page{}
	p.model.FPS = 15
	if p.transitionStep() != time.Second/15 {
		t.Fatal("unmeasured")
	}
	p.fastFrames = 3
	if p.transitionStep() != time.Second/15 || p.interval() != time.Second/15 {
		t.Fatal("balanced")
	}
	p.model.FPS = 30
	if p.transitionStep() != time.Second/30 || p.interval() != time.Second/30 {
		t.Fatal("high")
	}
	p.model.Reduced = true
	if p.transitionStep() != 0 {
		t.Fatal("reduced motion")
	}
	p.model.Reduced = false
	p.model.FPS = 4
	if p.transitionStep() != 0 || p.interval() != time.Second/4 {
		t.Fatal("performance")
	}
	now := time.Date(2026, 12, 15, 10, 10, 0, 0, time.UTC)
	for _, a := range []string{"Apps", "Settings"} {
		m := glass.Model{Page: a}
		m.Prefs.Enabled = true
		k := keyFor(m, 1280, 800, now)
		if keyFor(m, 1280, 800, now.Add(time.Minute)) != k {
			t.Fatal("spurious minute", a)
		}
		if a == "Apps" && keyFor(m, 1280, 800, now.Add(3*time.Hour)) == k {
			t.Fatal("stale field")
		}
	}
}

func TestOfflineOrb(t *testing.T) {
	sh := shell.New()
	openGlass(sh)
	p := sh.Top().(*page)
	defer p.close()
	var cancel atomic.Bool
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	p.wall = func() time.Time { return now }
	for _, portrait := range []bool{false, true} {
		for _, route := range []string{"Home", "Conversation"} {
			p.model.Apply(route)
			p.model.Portrait = portrait
			m := p.model
			v := glass.PilotDraw(m, now, nil, &cancel, nil)
			original := sha256.Sum256(v.Pix)
			a, b := m.PilotOrbFrame(now), m.PilotOrbFrame(now.Add(250*time.Millisecond))
			if a == nil || b == nil || a.Rect != glass.AnimationBounds(portrait) || bytes.Equal(a.Pix, b.Pix) {
				t.Fatalf("no motion on %s portrait=%v", route, portrait)
			}
			p.navReady = true
			p.lastInput = now
			if !p.tickOrb(now) || p.orb == nil || sha256.Sum256(v.Pix) != original || p.model != m || !m.Muted || m.Voice {
				t.Fatal("offline frame isolation")
			}
			s := submission{Sink: &sink{}}
			q, r, err := s.compose(p, now, make([]float32, 36), make([]uint32, 40))
			if err != nil || r[40] != orbSlot || r[46] != 1 || r[47] != 1 {
				t.Fatal("orb run")
			}
			rect := glass.AnimationBounds(portrait)
			for i, corner := range [4][2]int{{0, 0}, {1, 0}, {1, 1}, {0, 1}} {
				x, y := corner[0]*rect.Dx(), corner[1]*rect.Dy()
				u, v := x-rect.Dx()/2, y-rect.Dy()/2
				if cpuOrb {
					u, v = corner[0], corner[1]
				}
				vertex := q[36+i*9:]
				if vertex[0] != float32(rect.Min.X+x) || vertex[1] != float32(rect.Min.Y+y) || vertex[3] != float32(u) || vertex[4] != float32(v) {
					t.Fatalf("corner %d: %v", i, vertex[:5])
				}
			}
			p.model.Reduced = true
			if !p.tickOrb(now) || p.orb != nil || p.model.PilotOrbFrame(now) != nil {
				t.Fatal("reduced motion")
			}
			p.model.Reduced = false
			if p.tickOrb(now.Add(orbIdle)) {
				t.Fatal("idle")
			}
			p.lastInput = now.Add(orbIdle)
			if !p.tickOrb(p.lastInput) {
				t.Fatal("resume")
			}
			p.model.Apply("Apps")
			p.tickOrb(now)
			if p.orb != nil || p.model.PilotOrbFrame(now) != nil {
				t.Fatal("launcher")
			}
		}
	}
}

func TestPilotWeather(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		sh := shell.New()
		openGlass(sh)
		p := sh.Top().(*page)
		p.model.Portrait = portrait
		now := p.wall()
		v := glass.Render(p.model, now)
		x, y, fx, fy := 180, 310, 1100, 500
		if portrait {
			x, y, fx, fy = 185, 790, 610, 850
		}
		p.apply(v.Tap(x, y))
		if p.model.Page != "weather" || p.model.Day.Connected || p.model.Day.Weather.State != "Synthetic" {
			t.Fatal("offline weather", portrait)
		}
		v = glass.Render(p.model, now)
		if v.Tap(fx, fy) != "Daily forecast" {
			t.Fatal("forecast target", portrait)
		}
		p.apply("Daily forecast")
		v = glass.Render(p.model, now)
		if v.Tap(95, 70) != "Back" {
			t.Fatal("forecast back", portrait)
		}
		p.apply("Back")
		p.apply("Home")
		if p.model.Page != "" {
			t.Fatal("home", portrait)
		}
		p.close()
	}
}

func TestPilotMotionPriority(t *testing.T) {
	sh := shell.New()
	openGlass(sh)
	p := sh.Top().(*page)
	defer p.close()
	w := gg.SimpleWindow("test", 1280, 800, sh, func(*gg.Window) {})
	now := time.Now()
	p.lastInput = now.Add(-time.Second)
	p.navReady = true
	p.current = &screen{frameKey: keyFor(p.model, 1280, 800, now)}
	p.scheduleOrb(w, now)
	p.warm(w, now)
	if p.orbTimer == nil || (p.job == nil) != cpuOrb {
		t.Fatal("unexpected warm state during motion")
	}
	p.cancelWork("touch")
	p.holding = true
	p.scheduleOrb(w, now)
	if p.orbTimer != nil {
		t.Fatal("touch did not suspend motion")
	}
	p.holding = false
	p.outgoing = p.current
	if p.orbActive(now) {
		t.Fatal("transition")
	}
	p.outgoing = nil
	p.navReady = false
	if p.orbActive(now) {
		t.Fatal("pending navigation")
	}
	p.navReady = true
	p.model.Reduced = true
	p.scheduleOrb(w, now)
	if p.orbTimer != nil {
		t.Fatal("reduced motion")
	}
}
