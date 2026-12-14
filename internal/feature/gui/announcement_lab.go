//go:build eve_synthetic

package gui

import (
	"context"
	"crypto/ed25519"
	"github.com/ygelfand/LANovo/internal/feature/alarm"
	"github.com/ygelfand/LANovo/internal/feature/timer"
	"github.com/ygelfand/LANovo/internal/feature/voice"
	"github.com/ygelfand/LANovo/internal/hardware/speaker"

	bulletin "github.com/ygelfand/LANovo/internal/announcement"
	"github.com/ygelfand/LANovo/internal/feature/clock"
	"github.com/ygelfand/LANovo/internal/feature/lock"
	"github.com/ygelfand/LANovo/internal/feature/remember"
	"github.com/ygelfand/LANovo/internal/feature/shell"
	"github.com/ygelfand/LANovo/internal/glass"
	slot "github.com/ygelfand/libcountertop/pkg/runtime/remember"
	"strings"
	"time"
)

func preference() slot.Slot[bulletin.Policy] {
	return slot.NewSlot[bulletin.Policy](remember.Get(), "eve.announcements.v1")
}

// Provision before mount only. No network listener or test key in the GUI.
type signedSample struct{ Body, Signature []byte }
type sharedFeed struct {
	Zone    string
	Key     ed25519.PublicKey
	Events  <-chan signedSample
	Reserve func() bulletin.Fence
}

func (p *glassPage) prepareFeed(room string) {
	if p.news == nil {
		policy := preference().Get()
		if policy.Threshold == 0 {
			policy = bulletin.Defaults()
		}
		p.news = bulletin.New(p.feed.Zone, room, p.feed.Key, policy)
		if p.feed.Reserve != nil {
			p.output = bulletin.Mixer{Reserve: p.feed.Reserve, Attenuate: func() func() { return speaker.Sound().Backgrounds().Duck() }, Busy: func() bulletin.Busy {
				_, ring := alarm.Get().Current()
				return bulletin.Busy{Call: voice.IntercomHeld(), Assistant: !voice.IntercomReady() || !voice.VoiceDrained(), Alarm: ring, Timer: timer.Get().Now().Ringing, Unknown: !clock.Get().Valid()}
			}}
		}
		p.newsRoom = room
	}
	if room != p.newsRoom {
		p.newsRoom = room
		p.news.Configure(p.news.Policy, room)
	}
}
func (p *glassPage) monitor(ctx context.Context, m *management) {
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	events := p.feed.Events
	defer func() {
		p.newsMu.Lock()
		defer p.newsMu.Unlock()
		if p.news != nil {
			p.news.Fail()
		}
	}()
	for {
		var packet signedSample
		var received bool
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case next, ok := <-events:
			if !ok {
				return
			}
			packet = next
			received = true
		}
		room := ""
		if m.client != nil {
			room = m.client.Snapshot().Config.Room
		}
		p.newsMu.Lock()
		p.prepareFeed(room)
		zone, err := time.LoadLocation(clock.Get().Zone())
		if err != nil || clock.Get().Zone() == "" || !clock.Get().Valid() {
			p.news.Fail()
		} else {
			now := time.Now().In(zone)
			if received {
				_ = p.news.Accept(packet.Body, packet.Signature, now)
			}
			p.news.Step(now, p.output)
		}
		p.newsMu.Unlock()
	}
}
func (p *glassPage) bulletins(m *glass.Model, room string) {
	p.newsMu.Lock()
	defer p.newsMu.Unlock()
	p.prepareFeed(room)
	policy := p.news.Policy
	policy.Room = ""
	m.ObserveBulletins(glass.Bulletin{View: p.news.View, Policy: policy}, time.Now())
}
func (p *glassPage) policy(effect string) bool {
	a, ok := strings.CutPrefix(effect, "policy/")
	if !ok {
		return false
	}
	lock.Get().Gate().Open(func() {
		if shell.Get().Top() != p || p.reset.Load() || p.model.Page != "Notifications" {
			return
		}
		defer shell.Get().Redraw()
		p.newsMu.Lock()
		defer p.newsMu.Unlock()
		if p.news == nil {
			return
		}
		v := p.news.Policy
		switch a {
		case "test":
			zone, err := time.LoadLocation(clock.Get().Zone())
			if err == nil && clock.Get().Zone() != "" && clock.Get().Valid() {
				p.news.Test(p.output, time.Now().In(zone))
			} else {
				p.news.Test(nil, time.Now())
			}
			p.model.Tools.Hint = p.news.History[0].State
			return
		case "speech":
			v.Spoken = !v.Spoken
			if v.Room == "" {
				v.Room = p.newsRoom
			}
		case "severity":
			v.Threshold = v.Threshold%4 + 1
		case "volume":
			v.Volume = v.Volume%100 + 5
		case "changes":
			v.Changes = !v.Changes
		case "resolution":
			v.Resolution = !v.Resolution
		case "tone":
			v.Tone = !v.Tone
		case "target":
			if v.Room == "" || v.Room != p.newsRoom {
				v.Room = p.newsRoom
				v.Whole = false
			} else {
				v.Whole = !v.Whole
			}
		case "quiet":
			v.Quiet = !v.Quiet
		case "start":
			v.Start = (v.Start + 1) % 24
		case "end":
			v.End = (v.End + 1) % 24
		case "override":
			v.Override = !v.Override
		default:
			return
		}
		if preference().Set(v) != nil {
			p.model.Tools.Hint = "Unable to save"
			return
		}
		p.news.Configure(v, p.newsRoom)
	})
	return true
}
