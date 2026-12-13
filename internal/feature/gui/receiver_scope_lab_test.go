//go:build eve_synthetic

package gui

import (
	"github.com/ygelfand/LANovo/internal/glass"
	"testing"
	"time"
)

func TestReceiverContinuation(t *testing.T) {
	p := &glassPage{}
	p.model.Page = "media"
	p.model.Media = glass.Playback{Enabled: true, Board: true}
	now := time.Unix(90, 0)
	issue := func() func(time.Time, bool) bool { return p.receiverPermit("Services", now) }
	stale := issue()
	one := issue()
	if stale(now, true) || !one(now, true) || one(now, true) {
		t.Fatal("serial")
	}
	if issue()(now, false) || issue()(now.Add(time.Minute), true) || p.receiverPermit("rtsp", now)(now, true) {
		t.Fatal("invalid continuation")
	}
	stale = issue()
	p.model.Nav.Offset++
	if stale(now, true) {
		t.Fatal("navigation")
	}
	stale = issue()
	p.model.Line.State = "ringing"
	if stale(now, true) {
		t.Fatal("interruption")
	}
	p.model.Line.State = ""
	stale = issue()
	p.reset.Store(true)
	if stale(now, true) {
		t.Fatal("page reset")
	}
}
