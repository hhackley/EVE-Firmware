//go:build linux && tsv01_pilot && payload && eve_native && !eve_glass_primary

package main

import (
	"context"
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
		q := localCommand{context.Background(), cmd, make(chan bool, 1)}
		n.commands <- q
		n.refresh(p, now)
		if !<-q.ack {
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
