//go:build eve_synthetic

package gui

import (
	"bytes"
	"github.com/ygelfand/LANovo/internal/glass"
	np "github.com/ygelfand/libcountertop/pkg/media/nowplaying"
	"image"
	"image/color"
	"image/png"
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

func TestMusicOwnership(t *testing.T) {
	art := func(red uint8) []byte {
		var buf bytes.Buffer
		im := image.NewRGBA(image.Rect(0, 0, 1, 1))
		im.SetRGBA(0, 0, color.RGBA{red, 0, 128, 255})
		if err := png.Encode(&buf, im); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	p := &transportProbe{n: np.Now{Playing: true, Title: "private", Art: art(205), Can: np.CanNext}}
	m := mediaBridge{}
	m.bind(p)
	if m.playback(p, p.n).Cover != nil || m.raw != nil {
		t.Fatal("hidden decode")
	}
	m.artworkVisible = true
	a := m.playback(p, p.n)
	if a.Cover == nil || a.Accent == 0 || m.playback(p, p.n).Cover != a.Cover {
		t.Fatal("reuse")
	}
	p.n.Art = art(20)
	b := m.playback(p, p.n)
	if b.Cover == a.Cover || a.Accent == b.Accent {
		t.Fatal("same ID replacement")
	}
	p.n.Art = nil
	if c := m.playback(p, p.n); c.Cover != nil || c.Accent != 0 {
		t.Fatal("removal")
	}
	p.n.ArtID++
	mediaControl(p, a, "Next")
	if p.got != "" {
		t.Fatal("stale revision")
	}
	m.cached = a
	m.sampled = time.Now()
	m.bind(&transportProbe{})
	if m.cached != (glass.Playback{}) || m.cover != nil || m.revision == a.Revision || !m.sampled.IsZero() {
		t.Fatal("source switch")
	}
	m.bind(nil)
	if m.owner != nil || m.raw != nil {
		t.Fatal("disconnect")
	}
	p.n.Playing = false
	p.n.Queue = []np.Track{{Title: "private"}}
	if idle := describe(p, p.n); idle.Title != "" || idle.Count != 0 {
		t.Fatal("inactive metadata")
	}
}

func TestMusicVisibility(t *testing.T) {
	a := glass.Model{Page: "Apps"}
	b := a
	b.Media.Title = "changed"
	b.Media.Elapsed = 4
	b.Media.Cover = image.NewRGBA(image.Rect(0, 0, 2, 2))
	if !samePresentation(a, b) {
		t.Fatal("hidden redraw")
	}
	a.Page, b.Page = "media", "media"
	if samePresentation(a, b) {
		t.Fatal("suppressed playback")
	}
	p := glassPage{model: a}
	p.model.Media = glass.Playback{Enabled: true, Board: true}
	now := time.Now()
	permit := p.receiverPermit("Services", now)
	p.model.Media.Enabled = false
	if permit(now, true) {
		t.Fatal("withdrawal")
	}
	p.model.Media.Enabled = true
	permit = p.receiverPermit("Services", now)
	p.model.Media.Revision++
	if permit(now, true) {
		t.Fatal("stale owner")
	}
}
