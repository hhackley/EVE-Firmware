//go:build linux && tsv01_pilot && payload && eve_native && !eve_glass_primary

package main

import (
	"context"
	"image"
	"math"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/terminal"
)

func TestVoiceActivationAndPrivacy(t *testing.T) {
	n := projection()
	n.settings.AllowMic = true
	n.sound.Store(true)
	n.home.view = observation{Status: "Connected"}
	p := new(page)
	n.refresh(p, time.Now())
	for _, portrait := range []bool{true, false} {
		for _, screen := range []string{"", "Conversation"} {
			m := p.model
			m.Portrait = portrait
			m.Page = screen
			v := glass.PilotDraw(m, p.wall(), nil, new(atomic.Bool), nil)
			pt := glass.AnimationBounds(portrait)
			action := v.Tap(pt.Min.X+pt.Dx()/2, pt.Min.Y+pt.Dy()/2)
			if m.Apply(action) != "Talk" || m.PilotOrbAtlas(p.wall()) == nil {
				t.Fatal("orb", screen, action, m.Status())
			}
			m.Phase = "Speaking"
			if m.Apply(action) != "Stop" {
				t.Fatal("interrupt")
			}
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	n.chat.cancel = cancel
	n.slider.Store(&micSwitch{known: true, muted: true})
	n.refresh(p, time.Now())
	if ctx.Err() == nil || p.model.Apply("Talk") != "" || n.permitted() {
		t.Fatal("mute")
	}
}

func TestVoiceVADAndWake(t *testing.T) {
	var u utterance
	frame := make([]int16, 320)
	for range 400 {
		if u.add(frame, 0) {
			t.Fatal("silence")
		}
	}
	if len(u.pcm) != 9600 {
		t.Fatal("pre-roll")
	}
	for range 10 {
		u.add(frame, 800)
	}
	for range 35 {
		if u.add(frame, 0) {
			t.Fatal("early cutoff")
		}
	}
	if !u.add(frame, 0) || !u.heard {
		t.Fatal("missing endpoint")
	}
	tone := func(hz float64) phrase {
		var p phrase
		for range 28 {
			for i := range frame {
				frame[i] = int16(2600 * math.Sin(2*math.Pi*float64(i)*hz/16000))
			}
			p = append(p, features(frame))
		}
		return p
	}
	a, b := tone(420), tone(3700)
	w := wakeState{templates: []phrase{a, b, a}}
	if !w.matches(a) || w.matches(b) || w.matches(nil) {
		t.Fatal("template vote")
	}
}

func TestVoiceLocalTools(t *testing.T) {
	n := projection()
	n.settings.AllowMic = true
	n.sound.Store(true)
	n.commands = make(chan localCommand, 1)
	n.home.view = observation{Status: "Connected", Cameras: []cameraRow{{ID: "cam", Area: "Lab"}}}
	p := new(page)
	now := time.Now()
	n.refresh(p, now)
	for _, cmd := range []terminal.VoiceAction{{Timer: 10}, {Camera: "cam"}} {
		q := localCommand{context.Background(), cmd, make(chan error, 1)}
		n.commands <- q
		n.refresh(p, now)
		if <-q.ack != nil {
			t.Fatal(cmd, p.model.Page, p.model.Viewer.State)
		}
	}
	if p.model.Day.Count != 1 || p.model.Day.Times[0].Seconds != 10 {
		t.Fatal("timer")
	}
	n.sound.Store(false)
	n.refresh(p, now.Add(11*time.Second))
	if !p.model.Day.TimerRinging {
		t.Fatal("no notice")
	}
}

func TestDurableClock(t *testing.T) {
	path := t.TempDir() + "/clock.json"
	restart := func() *nativePanel { n := &nativePanel{clockFile: path, location: time.UTC}; n.restore(); return n }
	now := time.Unix(1800000000, 0)
	n := restart()
	timer := terminal.ClockAction{Op: "create", Kind: "timer", Name: "Pasta", ID: "one", End: now.Unix() + 30}
	alarm := terminal.ClockAction{Op: "create", Kind: "alarm", Name: "Wake", ID: "two", End: now.Unix() + 60}
	if !n.change(timer, now) || n.change(timer, now) || !n.change(alarm, now) {
		t.Fatal("acceptance or replay")
	}
	other := timer
	other.ID = "three"
	other.Name = "Tea"
	other.End += 600
	if !n.change(other, now) {
		t.Fatal("second timer")
	}
	n = restart()
	var d glass.Daily
	m := new(glass.Model)
	n.tickClocks(now.Add(5*time.Second), &d, m)
	if d.Count != 2 || d.Times[0].Seconds != 25 || d.AlarmCount != 1 || n.clockHeader() == "W10=" {
		t.Fatal("missing schedule")
	}
	d = glass.Daily{}
	n.tickClocks(now.Add(31*time.Second), &d, m)
	if !d.TimerRinging {
		t.Fatal("timer did not ring")
	}
	timer.Op = "cancel"
	if !n.change(timer, now) {
		t.Fatal("cancel")
	}
	timer.Op = "create"
	if restart().change(timer, now) {
		t.Fatal("replayed after cancellation")
	}
	d = glass.Daily{}
	now = now.Add(61 * time.Second)
	n.tickClocks(now, &d, m)
	if !d.AlarmRinging {
		t.Fatal("alarm did not ring")
	}
	alarm.Op = "snooze"
	alarm.End = now.Unix() + 300
	if !n.change(alarm, now) {
		t.Fatal("snooze")
	}
	n = restart()
	alarm.Op = "dismiss"
	if n.change(alarm, now) || !n.change(alarm, now.Add(301*time.Second)) || len(restart().clocks) != 1 {
		t.Fatal("dismiss")
	}
	n.clockFile = path + "/bad"
	other.Op = "cancel"
	if n.change(other, now) || len(n.clocks) != 1 {
		t.Fatal("uncommitted change")
	}
}

func TestVoiceCameraDuringSpeech(t *testing.T) {
	n := projection()
	n.settings.AllowMic = true
	n.sound.Store(true)
	n.commands = make(chan localCommand, 1)
	n.home.view = observation{Status: "Connected", Cameras: []cameraRow{{ID: "cam", Name: "Den", Event: true}}}
	p := new(page)
	now := time.Now()
	n.refresh(p, now)
	src := n.home.video
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	src.ctx = ctx
	src.fetch = func(_ context.Context, _ cameraRow, action string) (snapshot, error) {
		if action == "last-event" {
			return snapshot{}, terminal.Invalid
		}
		return snapshot{Source: "camera", img: image.NewRGBA(image.Rect(0, 0, 16, 9))}, nil
	}
	n.chat.set("Thinking")
	q := localCommand{ctx, terminal.VoiceAction{Camera: "cam"}, make(chan error, 1)}
	n.commands <- q
	n.refresh(p, now)
	if <-q.ack != nil {
		t.Fatal("receipt")
	}
	n.refresh(p, now)
	token := p.model.Viewer.Token
	if token == 0 {
		t.Fatal("no acquisition while thinking")
	}
	for _, phase := range []string{"Speaking", "Follow-up listening"} {
		n.chat.set(phase)
		deadline := time.Now().Add(time.Second)
		for !src.expired() && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		n.refresh(p, now)
		v := p.model.Viewer
		if v.Token != token || v.State != "Viewing" || p.model.Phase != phase {
			t.Fatal(phase, v.State)
		}
		if phase == "Speaking" {
			n.apply(p, "last-event")
		} else if v.Freshness != "Event unavailable · Snapshot · age unknown" {
			t.Fatal(v.Freshness)
		}
	}
	p.model.UpdateVideo(src, false, true)
	if p.model.Viewer.Token != 0 || src.frame != nil {
		t.Fatal("sleep retained frame")
	}
}
