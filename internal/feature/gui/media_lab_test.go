//go:build eve_synthetic

package gui

import (
	np "github.com/ygelfand/libcountertop/pkg/media/nowplaying"
	"testing"
	"time"
)

type transportProbe struct {
	np.Source
	n   np.Now
	got string
	at  time.Duration
}

func (p *transportProbe) Label() string        { return "probe" }
func (p *transportProbe) Now() np.Now          { return p.n }
func (p *transportProbe) Play()                { p.got = "Play" }
func (p *transportProbe) Pause()               { p.got = "Pause" }
func (p *transportProbe) Next()                { p.got = "Next" }
func (p *transportProbe) CanSeek() bool        { return true }
func (p *transportProbe) Seek(d time.Duration) { p.at = d }
func TestMediaTransport(t *testing.T) {
	p := &transportProbe{}
	p.n = np.Now{Playing: true, Can: np.CanPause | np.CanNext, Length: time.Minute, Queue: []np.Track{{Title: "Q", Play: func() { p.got = "Track 0" }}}}
	for _, a := range []string{"Pause", "Play", "Next", "Track 0"} {
		p.n.Paused = a == "Play"
		mediaControl(p, describe(p, p.n), a)
		if p.got != a {
			t.Fatal(a)
		}
	}
	b := describe(p, p.n)
	mediaControl(p, b, "+15 s")
	if p.at != 15*time.Second || b.Allows("Previous") {
		t.Fatal("capabilities")
	}
	p.got = ""
	p.n.Title = "changed"
	mediaControl(p, b, "Next")
	if p.got != "" || sameOwner(p, &transportProbe{}) {
		t.Fatal("stale")
	}
}
func TestReceiver(t *testing.T) {
	for i, w := range []string{"Off", "Startup failed", "Not listening", "Listening", "Media session"} {
		if got := castState(i > 0, i == 1, i >= 3, i == 4); got != w {
			t.Fatal(got)
		}
	}
	p := &transportProbe{}
	b := describe(p, p.n)
	if b.Allows("Bluetooth") || b.Allows("AirPlay") {
		t.Fatal("unknown board")
	}
	b.Board = true
	if !b.Allows("Output") || b.Allows("AirPlay") {
		t.Fatal("helper")
	}
	b.Helper = true
	if !b.Allows("AirPlay") {
		t.Fatal("airplay")
	}
}
