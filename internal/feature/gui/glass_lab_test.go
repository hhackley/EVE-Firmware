//go:build eve_synthetic

package gui

import (
	"bytes"
	"testing"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/ygelfand/LANovo/internal/feature/assistant"
	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/house"
	"github.com/ygelfand/LANovo/internal/interaction"
	"github.com/ygelfand/LANovo/internal/terminal"
	"github.com/ygelfand/libcountertop/pkg/display/idleview"
)

func animated() glass.Model {
	return glass.Model{Known: true, Voice: true, Phase: "Speaking", FPS: 15, Management: terminal.Snapshot{Config: terminal.Config{Indicator: "pulse"}}}
}
func TestNativeSnapshots(t *testing.T) {
	defer releaseGlass()
	p := &glassPage{}
	now := time.Unix(0, 0)
	a := animated()
	p.upload(a, now, true)
	base, ok := gg.LookupImage(p.src)
	if !ok || &base.Pix[0] == &p.view.Pix[0] {
		t.Fatal("ownership")
	}
	old := bytes.Clone(base.Pix)
	p.upload(a, now.Add(time.Second), true)
	orb, ok := gg.LookupImage(p.orb)
	if !ok || len(orb.Pix) != orbW*orbH*4 || !bytes.Equal(old, base.Pix) {
		t.Fatal("partial upload")
	}
	r := glass.AnimationBounds(a.Portrait)
	for row := range orbH {
		at := p.view.PixOffset(r.Min.X, r.Min.Y+row)
		copy(old[at:at+orbW*4], orb.Pix[row*orbW*4:(row+1)*orbW*4])
	}
	if !bytes.Equal(old, p.view.Pix) {
		t.Fatal("overlay mismatch")
	}
	immutable := bytes.Clone(orb.Pix)
	a.Demo = glass.Fixtures(now, 3)
	a.Apply("Apps")
	p.upload(a, now, true)
	if gg.HasImage(orbKey) || !bytes.Equal(immutable, orb.Pix) || a.Phase != "Speaking" {
		t.Fatal("navigation")
	}
	a.Apply("Home")
	a.Reduced = true
	p.upload(a, now, true)
	if gg.HasImage(orbKey) {
		t.Fatal("reduced")
	}
	releaseGlass()
	if gg.HasImage(baseKey) {
		t.Fatal("cleanup")
	}
}
func BenchmarkRegistryTick(b *testing.B) {
	defer releaseGlass()
	p := &glassPage{}
	m := animated()
	now := time.Unix(0, 0)
	p.upload(m, now, true)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		now = now.Add(67 * time.Millisecond)
		p.upload(m, now, true)
	}
}

func TestGlassVoiceSequence(t *testing.T) {
	m := interaction.New()
	id, _ := m.Begin(interaction.Wake, true, true)
	a := animated()
	now := time.Unix(0, 0)
	p := &glassPage{}
	defer releaseGlass()
	var preparing []byte
	for _, e := range []interaction.Event{interaction.Capture, interaction.Intent, interaction.TTS, interaction.Audio, interaction.Playback, interaction.Drained} {
		if !m.Apply(id, e) {
			t.Fatal(e)
		}
		a.Phase = m.Snapshot().Phase.Label()
		a.Generation = id
		if e == interaction.Intent {
			a.Demo = glass.Fixtures(now, 3)
			a.Apply("Apps")
			if a.Apply("Talk") != "" || a.Status() != "Thinking" {
				t.Fatal("navigation")
			}
			a.Apply("Home")
		}
		p.upload(a, now, true)
		if e == interaction.TTS {
			preparing = bytes.Clone(p.view.Pix)
		}
		if e == interaction.Playback && bytes.Equal(preparing, p.view.Pix) {
			t.Fatal("replying indistinguishable")
		}
	}
	if a.Phase != "" || m.Apply(id, interaction.Playback) {
		t.Fatal("revived")
	}
}

func TestHiddenFrames(t *testing.T) {
	sleep := new(idleview.View)
	if !sleep.Asleep() || glassVisible(sleep) {
		t.Fatal("asleep shell")
	}
	old := assistant.GlassVisible.Swap(glassVisible(sleep))
	defer assistant.GlassVisible.Store(old)
	p := new(glassPage)
	a := animated()
	p.upload(a, time.Unix(100, 0), true)
	published, _ := gg.LookupImage(p.src)
	saved := bytes.Clone(published.Pix)
	mutable := p.view.Pix
	done := make(chan bool)
	go func() { done <- bytes.Equal(published.Pix, saved) }()
	p.suspendHouse()
	if !<-done || !bytes.Equal(published.Pix, saved) || !bytes.Equal(mutable, make([]byte, len(mutable))) || gg.HasImage(baseKey) || gg.HasImage(orbKey) || p.view != nil {
		t.Fatal("hide ownership")
	}
	for range 10 {
		if _, ok := visibleSample(func() glass.Model { t.Fatal("hidden sample"); return a }); ok {
			t.Fatal("hidden redraw")
		}
	}
	a.Page = "diagnostics"
	a.House.Catalog = house.Fixture().Discover()
	b := a
	b.House.Catalog = house.Fixture().Discover()
	if !samePresentation(a, b) {
		t.Fatal("unrelated update")
	}
	b.House.Catalog = nil
	if !samePresentation(a, b) {
		t.Fatal("household withdrawal leaked into Diagnostics presentation")
	}
}

func TestPortraitPublication(t *testing.T) {
	defer releaseGlass()
	p := new(glassPage)
	a := animated()
	a.Portrait = true
	a.Bulletins.Health = "Current"
	now := time.Unix(120, 0)
	p.upload(a, now, true)
	p.upload(a, now.Add(time.Second), true)
	first, ok := gg.LookupImage(p.orb)
	if !ok {
		t.Fatal("missing overlay")
	}
	old := bytes.Clone(first.Pix)
	for i := range 90 {
		p.upload(a, now.Add(time.Duration(i+20)*67*time.Millisecond), true)
	}
	a.Connect(false, true, true)
	p.upload(a, now, true)
	if !bytes.Equal(first.Pix, old) || gg.HasImage(orbKey) || p.view.OrbOnly() {
		t.Fatal("interruption")
	}
	p.suspendHouse()
	if gg.HasImage(baseKey) || p.view != nil || !bytes.Equal(first.Pix, old) {
		t.Fatal("release")
	}
}

func TestTimepiecePublication(t *testing.T) {
	defer releaseGlass()
	p := new(glassPage)
	d := glass.Daily{Count: 1, Connected: true}
	d.Times[0] = glass.Countdown{ID: "a", Seconds: 5, Total: 10}
	a := glass.Model{Page: "timers", Day: &d}
	now := time.Unix(120, 0)
	p.upload(a, now, true)
	old, ok := gg.LookupImage(p.src)
	if !ok {
		t.Fatal("missing frame")
	}
	saved := bytes.Clone(old.Pix)
	e := d
	e.Times[0].Seconds = 1
	a.Day = &e
	a.Portrait = true
	p.upload(a, now.Add(4*time.Second), true)
	if !bytes.Equal(saved, old.Pix) || p.orb != "" {
		t.Fatal("mutable publication")
	}
}

func TestCenterPublication(t *testing.T) {
	defer releaseGlass()
	p := new(glassPage)
	now := time.Date(2026, 12, 9, 23, 58, 0, 0, time.UTC)
	d := glass.Daily{Connected: true, ClockValid: true}
	m := glass.Model{Page: "Notifications"}
	m.ObserveDay(&d, now)
	p.upload(m, now, true)
	frame := p.noticeFrame
	old, _ := gg.LookupImage(p.src)
	saved := bytes.Clone(old.Pix)
	next := d
	next.Times[0].Seconds = 1
	m.ObserveDay(&next, now)
	if !samePresentation(p.last, m) || publicationTime(m, now) != publicationTime(m, now.Add(time.Minute)) || publicationTime(m, now) == publicationTime(m, now.Add(2*time.Minute)) {
		t.Fatal("idle redraw")
	}
	updated := next
	updated.Weather.WarningID = "a"
	m.ObserveDay(&updated, now)
	if samePresentation(p.last, m) {
		t.Fatal("missed update")
	}
	p.upload(m, now, true)
	m.ObserveDay(&updated, now)
	if !samePresentation(p.last, m) || frame == p.noticeFrame || !bytes.Equal(saved, old.Pix) {
		t.Fatal("replacement")
	}
	p.suspendHouse()
	if p.view != nil || gg.HasImage(baseKey) || !bytes.Equal(saved, old.Pix) {
		t.Fatal("suspension")
	}
}

func TestCenterOwnership(t *testing.T) {
	old := terminal.Snapshot{State: terminal.Connected, Config: terminal.Config{Room: "A"}}
	for _, next := range []terminal.Snapshot{{State: terminal.Revoked, Config: old.Config}, {State: terminal.Connected, Config: terminal.Config{Room: "B"}}} {
		m := glass.Model{Page: "Notifications", Management: next}
		d := glass.Daily{Weather: glass.Conditions{WarningID: "example"}}
		m.ObserveDay(&d, time.Unix(20, 0))
		m.Apply("View/1.1")
		resetNoticeOwner(&m, next, old)
		if m.Tools.SelectedNotice != "" || m.Tools.Inbox != (glass.Demo{}) {
			t.Fatal("retained selection")
		}
		m.ObserveDay(&d, time.Unix(22, 0))
		prior := m.Tools.Inbox
		m.Apply("Dismiss/1.1")
		if m.Tools.NextID != 2 || m.Tools.Inbox != prior {
			t.Fatal("reused occurrence")
		}
	}
}

func BenchmarkCenterSuppression(b *testing.B) {
	now := time.Unix(120, 0)
	d := glass.Daily{ClockValid: true, Weather: glass.Conditions{WarningID: "example", Warning: "Wind"}}
	m := glass.Model{Page: "Notifications"}
	m.ObserveDay(&d, now)
	b.Run("same", func(b *testing.B) {
		next := m
		for i := 0; i < b.N; i++ {
			next.ObserveDay(&d, now)
			if !samePresentation(m, next) {
				b.Fatal("duplicate redraw")
			}
		}
	})
	b.Run("hidden", func(b *testing.B) {
		old := assistant.GlassVisible.Swap(false)
		defer assistant.GlassVisible.Store(old)
		for i := 0; i < b.N; i++ {
			if _, ok := visibleSample(func() glass.Model { b.Fatal("sampled"); return m }); ok {
				b.Fatal("visible")
			}
		}
	})
}

func TestCommunicationPublication(t *testing.T) {
	defer releaseGlass()
	p := new(glassPage)
	m := animated()
	m.Line = glass.Line{ID: "fixture", State: "talking", Timed: true}
	now := time.Now()
	p.upload(m, now, true)
	old, _ := gg.LookupImage(p.src)
	saved := bytes.Clone(old.Pix)
	if m.FrameActive() || p.orb != "" || !samePresentation(p.last, m) || publicationTime(m, now) != publicationTime(m, now.Add(time.Minute)) {
		t.Fatal("idle")
	}
	m.Line.Seconds++
	m.Line.Muted = true
	if samePresentation(p.last, m) {
		t.Fatal("stale")
	}
	p.upload(m, now, true)
	p.suspendHouse()
	if p.view != nil || gg.HasImage(baseKey) || !bytes.Equal(saved, old.Pix) {
		t.Fatal("publication")
	}
}
func BenchmarkCommunicationSuppression(b *testing.B) {
	m := animated()
	m.Line.State = "talking"
	b.Run("same", func(b *testing.B) {
		for b.Loop() {
			if !samePresentation(m, m) {
				b.Fatal()
			}
		}
	})
	b.Run("hidden", func(b *testing.B) {
		for b.Loop() {
			if _, ok := visibleSample(func() glass.Model { panic("sampled") }); ok {
				b.Fatal()
			}
		}
	})
}

func TestCommunicationWithdrawal(t *testing.T) {
	for _, s := range []terminal.State{terminal.Revoked, terminal.Invalid, terminal.Unenrolled, terminal.Incompatible} {
		if currentScope(terminal.Snapshot{State: s}) {
			t.Fatal(s)
		}
	}
}

func TestEverydayPublication(t *testing.T) {
	defer releaseGlass()
	p := new(glassPage)
	now := time.Date(2026, 12, 14, 10, 30, 0, 0, time.Local)
	m := glass.Model{Page: "calendar", Day: &glass.Daily{ClockValid: true, Count: 1}}
	p.upload(m, now, true)
	old, ok := gg.LookupImage(p.src)
	if !ok {
		t.Fatal("missing frame")
	}
	saved := bytes.Clone(old.Pix)
	d := *m.Day
	d.Times[0].Seconds = 14
	next := m
	next.Day = &d
	if !samePresentation(m, next) || publicationTime(m, now) != publicationTime(m, now.Add(time.Minute)) ||
		publicationTime(m, now) == publicationTime(m, now.AddDate(0, 0, 1)) {
		t.Fatal("agenda invalidation")
	}
	d.TimerRinging = true
	if samePresentation(m, next) {
		t.Fatal("timer precedence suppressed")
	}
	next.Day, next.Portrait, next.Page = m.Day, true, "recipes"
	if samePresentation(m, next) || publicationTime(next, now) != publicationTime(next, now.AddDate(0, 0, 1)) {
		t.Fatal("recipe invalidation")
	}
	p.upload(next, now, true)
	p.suspendHouse()
	if p.view != nil || gg.HasImage(baseKey) || !bytes.Equal(saved, old.Pix) {
		t.Fatal("frame ownership")
	}
}

func BenchmarkEverydaySuppression(b *testing.B) {
	a := glass.Model{Page: "calendar", Day: &glass.Daily{ClockValid: true}}
	d := *a.Day
	d.Times[0].Seconds = 2
	next := a
	next.Day = &d
	for b.Loop() {
		if !samePresentation(a, next) {
			b.Fatal("unexpected redraw")
		}
	}
}
