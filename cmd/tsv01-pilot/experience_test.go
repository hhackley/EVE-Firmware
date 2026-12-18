//go:build linux && tsv01_pilot && payload && eve_native && !eve_glass_primary

package main

import (
	"image"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/terminal"
)

func TestKitchenTaps(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		n := projection()
		n.clockFile = t.TempDir() + "/clock.json"
		p := new(page)
		n.refresh(p, time.Now())
		m := &p.model
		m.Portrait = portrait
		c, y, mid := 640, 155, 400
		if portrait {
			c, y, mid = 400, 315, 640
		}
		draw := func() *glass.View { return glass.PilotDraw(*m, p.wall(), nil, new(atomic.Bool), nil) }
		tap := func(x, y int, want string) {
			t.Helper()
			a := draw().Tap(x, y)
			if a != want {
				t.Fatalf("portrait=%v %s at %d %d got %q want %q", portrait, m.Page, x, y, a, want)
			}
			n.apply(p, a)
		}
		n.apply(p, "clock")
		tap(c, 65, "show/timers")
		tap(c, y+535, "New timer")
		tap(c, y+88, "Minute +")
		tap(c+147, y+490, "Start timer")
		if m.Day.Count != 1 || m.Day.Times[0].Seconds != 360 {
			t.Fatal("start")
		}
		old := &screen{frameKey: keyFor(*m, 2*c, 800, time.Now())}
		n.refresh(p, time.Now().Add(time.Second))
		if !p.accept(old, "timer/0") {
			t.Fatal("dropped tap during tick")
		}
		tap(c, y+40, "timer/0")
		tap(c-165, y+460, "Pause")
		if !m.Day.Times[0].Paused {
			t.Fatal("pause")
		}
		tap(c-165, y+460, "Resume")
		n.clocks[0].end = time.Now().Add(-time.Second)
		n.addTimer(time.Now(), 120, "tea")
		n.refresh(p, time.Now())
		old = &screen{frameKey: keyFor(*m, 2*c, 800, time.Now())}
		m.Phase = "Speaking"
		if !p.accept(old, "Stop timers") {
			t.Fatal("lost ring overlay tap")
		}
		tap(c, mid+130, "Stop timers")
		if m.Day.TimerRinging || m.Day.Count != 1 || m.Day.Times[0].Name != "tea" {
			t.Fatal("dismissal")
		}
		n.apply(p, "Back")
		tap(c, y+40, "timer/0")
		tap(c+165, y+460, "Cancel timer")
		tap(c+100, mid+60, "Confirm")
		if m.Day.Count != 0 {
			t.Fatal("cancel")
		}
		n.apply(p, "show/alarms")
		tap(c, y+535, "New alarm")
		tap(c+230, y+540, "Save alarm")
		tap(c, y+44, "alarm/0")
		n.apply(p, "Hour +")
		tap(c+230, y+540, "Save alarm")
		if m.Day.AlarmCount != 1 || m.Day.Alarms[0].Hour != 8 {
			t.Fatal("alarm edit")
		}
		n.clocks[0].end = time.Now().Add(-time.Second)
		n.refresh(p, time.Now())
		tap(c-140, mid+130, "Snooze")
		if m.Day.AlarmRinging || m.Day.Alarms[0].Snoozed == "" {
			t.Fatal("snooze")
		}
		n.clocks[0].end = time.Now().Add(-time.Second)
		n.refresh(p, time.Now())
		tap(c+140, mid+130, "Dismiss alarm")
		if m.Day.AlarmCount != 0 {
			t.Fatal("dismiss alarm")
		}
		n.apply(p, "Home")
		w := glass.Conditions{DayCount: 1, HourCount: 6}
		w.Days[0] = glass.ForecastDay{Date: "Fri 18", High: "40 F", Low: "20 F"}
		n.home.view = observation{Status: "Connected", Weather: w}
		n.apply(p, "weather")
		x, top := 1244, 448
		if portrait {
			x, top = 766, 798
		}
		tap(x-360, top+52, "Hourly")
		if m.DailySwipe(-100) != "More" {
			t.Fatal("weather swipe")
		}
		tap(c+175, y+530, "More")
		if m.Nav.Offset != 4 {
			t.Fatal("hourly paging")
		}
		n.apply(p, "Back")
		tap(c, top+163, "forecast/0")
		if m.Nav.Selected != "Fri 18" {
			t.Fatal("forecast selection")
		}
		n.apply(p, "Back")
		n.apply(p, "Radar")
		n.radar.scans = scans{frames: []scan{{time.Now(), image.NewNRGBA(image.Rect(0, 0, 640, 360))}, {time.Now(), image.NewNRGBA(image.Rect(0, 0, 640, 360))}}}
		d := *m.Day
		n.radar.next = time.Now().Add(time.Minute)
		n.radar.update(nil, time.Now(), &d.Weather, false)
		m.Day = &d
		if draw().Tap(c, y+530) != "Radar playback" {
			t.Fatal("radar target")
		}
		m.Apply("Radar playback")
		start := n.radar.index
		n.radar.update(nil, time.Now().Add(3*time.Second), &d.Weather, m.Nav.Selected == "paused")
		if n.radar.index != start {
			t.Fatal("radar pause")
		}
		m.Apply("Radar playback")
		n.radar.update(nil, time.Now().Add(6*time.Second), &d.Weather, m.Nav.Selected == "paused")
		if n.radar.index == start {
			t.Fatal("radar resume")
		}
	}
}

func TestClockSyncReceipt(t *testing.T) {
	n := projection()
	n.clockFile = t.TempDir() + "/clock.json"
	posted := make(chan func(*glass.Model), 1)
	n.post = func(fn func(*glass.Model)) { posted <- fn }
	ack := make(chan error, 1)
	now := time.Now()
	if !n.applyClock(terminal.ClockAction{Op: "create", Kind: "timer", ID: "one", End: now.Unix() + 60}, now, ack) || len(ack) != 0 {
		t.Fatal("premature confirmation")
	}
	(<-posted)(new(glass.Model))
	restarted := &nativePanel{clockFile: n.clockFile}
	restarted.restore()
	if <-ack != nil || len(restarted.clocks) != 1 {
		t.Fatal("missing saved timer")
	}
}

func TestOrbContinuity(t *testing.T) {
	n := projection()
	n.settings.AllowMic = true
	n.sound.Store(true)
	n.home.view = observation{Status: "Connected"}
	p := new(page)
	now := time.Now()
	n.refresh(p, now)
	p.model.Management.Config.Indicator = "pulse"
	v := glass.PilotDraw(p.model, p.wall(), nil, new(atomic.Bool), nil)
	p.current = &screen{frameKey: keyFor(p.model, 1280, 800, p.wall()), view: v}
	sink := submission{Sink: new(nativeSink)}
	for _, state := range []string{"", "Listening", "Thinking", "Speaking", "Follow-up listening", ""} {
		p.model.Phase = state
		now = now.Add(70 * time.Millisecond)
		if !p.tickOrb(now) || p.orb == nil {
			t.Fatal("lost atlas on label refresh", state)
		}
		old := sink.batch.energy
		q, r, e := sink.compose(p, now, nil, nil)
		if e != nil || len(q) != 36 || len(r) != 40 || r[0] != orbSlot || sink.batch.energy-old > .181 || old-sink.batch.energy > .181 {
			t.Fatal("discontinuous layer", state)
		}
	}
	p.model.Page = "clock"
	if p.orbActive(now) {
		t.Fatal("leaked animation")
	}
}
