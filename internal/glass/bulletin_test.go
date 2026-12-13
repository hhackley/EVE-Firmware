package glass

import (
	"crypto/ed25519"
	"encoding/json"
	a "github.com/ygelfand/LANovo/internal/announcement"
	"slices"
	"testing"
	"time"
)

func TestBulletins(t *testing.T) {
	now := time.Unix(1000, 0)
	m := Model{Day: &Daily{}, Media: Playback{Enabled: true, Active: true}, Page: "media"}
	b := Bulletin{Policy: a.Defaults()}
	b.Health = "Current"
	b.History[0] = a.Record{ID: "fixture", Title: "Exercise", Priority: 4, State: "Alert"}
	m.ObserveBulletins(b, now)
	m.ObserveBulletins(b, now)
	v := Render(m, now)
	if v.Tap(640, 54) != "Notifications" || m.Tools.Inbox.count != 1 {
		t.Fatal("overlay")
	}
	m.Apply("Notifications")
	m.Apply("Ack/" + m.Tools.Inbox.items[0].id())
	b.Health = "Stale feed"
	m.ObserveBulletins(b, now)
	if !m.Tools.Inbox.items[0].acknowledged || m.Tools.Inbox.items[0].resolved || m.Tools.Inbox.items[0].title != "Stale feed / Exercise" {
		t.Fatal(m.Tools.Inbox.items[0])
	}
	m.Apply("Announcements")
	m.Apply("Quiet hours")
	if m.Apply("policy/override") != "policy/override" {
		t.Fatal("settings")
	}
	b.History[0].State = "Expired"
	m.ObserveBulletins(b, now)
	if !m.Tools.Inbox.items[0].resolved {
		t.Fatal("expiry")
	}
}
func TestMediaPresets(t *testing.T) {
	b := Playback{Enabled: true, Radio: true}
	b.StationIDs[0] = "fixture"
	if b.Allows("Preset 0") {
		t.Fatal("offline")
	}
	b.Online = true
	if !b.Allows("Preset 0") || b.Allows("Preset 1") {
		t.Fatal("reconnect")
	}
	b.Pending = true
	if b.Allows("Preset 0") {
		t.Fatal("busy")
	}
}

type latencySink struct{ requested bool }

func (s *latencySink) Acquire() a.Lease       { return s }
func (s *latencySink) Request(a.Request) bool { s.requested = true; return true }
func (*latencySink) Poll() string             { return "pending" }
func (*latencySink) Release()                 {}
func TestSignedLatency(t *testing.T) {
	key := ed25519.NewKeyFromSeed(make([]byte, 32))
	now := time.Unix(1000000000, 0).UTC()
	payload, _ := json.Marshal(a.Snapshot{Origin: a.Origin, Zone: "test", Retrieved: now, Events: []a.Event{{Kind: "Alert", Status: "Actual", ID: "urn:oid:2.49.0.1.840.0.synthetic", Name: "Tornado Warning", Area: "Exercise only", Zone: "test", Sent: now, Effective: now, Expires: now.Add(time.Hour)}}})
	sig := ed25519.Sign(key, append([]byte(a.Domain), payload...))
	policy := a.Defaults()
	policy.Spoken = true
	policy.Room = "test"
	var notify, request []time.Duration
	for range 101 {
		e := a.New("test", "test", key.Public().(ed25519.PublicKey), policy)
		m := Model{Day: &Daily{}}
		sink := &latencySink{}
		start := time.Now()
		if e.Accept(payload, sig, now) != nil {
			t.Fatal("feed")
		}
		e.Step(now, sink)
		requested := time.Since(start)
		m.ObserveBulletins(Bulletin{View: e.View, Policy: policy}, now)
		elapsed := time.Since(start)
		if !sink.requested || m.Tools.Inbox.count != 1 {
			t.Fatal("delivery")
		}
		notify = append(notify, elapsed)
		request = append(request, requested)
	}
	slices.Sort(notify)
	slices.Sort(request)
	t.Logf("101 independent runs, immediate GUI observation: inbox median %s p95 %s, request median %s p95 %s", notify[50], notify[95], request[50], request[95])
}
