//go:build eve_synthetic

package gui

import (
	"errors"
	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/libcountertop/pkg/audio/tone"
	"github.com/ygelfand/libcountertop/pkg/display/callview"
	shared "github.com/ygelfand/libcountertop/pkg/display/shell"
	native "github.com/ygelfand/libcountertop/pkg/media/call"
	"github.com/ygelfand/libcountertop/pkg/network/peer"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type callsProbe struct {
	c    native.Call
	last string
	err  error
}

func (p *callsProbe) Now() (native.Call, bool) { return p.c, p.c.ID != "" }
func (p *callsProbe) Start(_ peer.Peer, v bool) error {
	p.last = "audio"
	if v {
		p.last = "video"
	}
	return p.err
}
func (p *callsProbe) Answer()      { p.last = "answer video" }
func (p *callsProbe) AnswerAudio() { p.last = "answer" }
func (p *callsProbe) Hangup()      { p.last = "end" }
func (p *callsProbe) Mute(v bool) {
	if v {
		p.last = "mute"
	} else {
		p.last = "unmute"
	}
}
func (p *callsProbe) Camera(v bool) {
	if v {
		p.last = "on"
	} else {
		p.last = "off"
	}
}
func TestCallBridge(t *testing.T) {
	target := peer.Peer{ID: "a", Standing: peer.Home, Caps: []string{"video", "broadcast"}, Secure: 443, Addrs: []net.IP{net.IPv4(192, 0, 2, 1)}}
	find := func(string) (peer.Peer, bool) { return target, true }
	m := glass.Model{Known: true}
	m.Nav.Selected = "a"
	m.Line.Camera = true
	m.Line.Count = 1
	m.Line.Rooms[0] = room(target, schema.Call{})
	if len(recipients(m.Line, "a")) != 1 || len(recipients(m.Line, "b")) != 0 {
		t.Fatal("audience")
	}
	p := new(callsProbe)
	check := func(a, want string) {
		t.Helper()
		p.last = ""
		control(p, m, a, find)
		if p.last != want {
			t.Fatalf("%s got %q want %q", a, p.last, want)
		}
	}
	check("Audio call", "audio")
	check("Video call", "video")
	m.Muted = true
	check("Audio call", "")
	m.Muted = false
	m.Phase = "Speaking"
	check("Audio call", "")
	m.Phase = ""
	target.Caps = nil
	check("Video call", "")
	target.ID = "b"
	check("Audio call", "")
	target.ID = "a"
	p.err = errors.New("fixture")
	if control(p, m, "Audio call", find) == "" {
		t.Fatal("missing failure")
	}
	p.c = native.Call{ID: "one", State: native.Ringing, Video: true}
	m.Line.ID = "stale"
	m.Line.State = "ringing"
	check("End", "")
	check("Answer video", "")
	m.Line.ID = "one"
	check("Answer audio", "answer")
	check("Answer video", "answer video")
	check("End", "end")
	m.Line.Camera = false
	check("Answer video", "")
	p.c.State = native.Talking
	check("End", "")
	m.Line.State = "talking"
	check("Answer audio", "")
	check("Mute", "mute")
	check("Camera", "off")
	check("End", "end")
	m.Line.CameraOff = true
	check("Camera", "")
	m.Line.Camera = true
	check("Camera", "on")
}

type localSettings struct{ schema.Call }

func (s *localSettings) Read() schema.Call                 { return s.Call }
func (s *localSettings) Update(f func(*schema.Call)) error { f(&s.Call); return nil }

type fakePeer struct{ peer.Peer }

func (p fakePeer) Self() peer.Peer                  { return peer.Peer{ID: "local"} }
func (p fakePeer) Find(id string) (peer.Peer, bool) { return p.Peer, id == p.ID }
func (fakePeer) Touch(string)                       {}

type fakePrivacy struct{}

func (fakePrivacy) Watch(func()) func() { return func() {} }
func (fakePrivacy) MicMuted() bool      { return false }

type ringSound struct{ native.Sound }

func (ringSound) Duck() func()                            { return func() {} }
func (ringSound) Tone(schema.Stream, float64, tone.Sound) {}

type noNetwork struct{}

func (noNetwork) RoundTrip(*http.Request) (*http.Response, error) { return nil, errors.New("offline") }
func TestNativeIncomingAndCleanup(t *testing.T) {
	s := shared.New()
	s.Push(page)
	defer s.Close()
	cfg := &localSettings{schema.Call{Incoming: true, AnswerFrom: schema.AnswerSelected}}
	c := native.New(native.Dependencies{Settings: cfg, Peers: fakePeer{peer.Peer{ID: "a", Name: "Atrium"}}, Sound: ringSound{}, Privacy: fakePrivacy{}, Stage: callview.NewStage(s), Client: &http.Client{Transport: noNetwork{}}})
	defer c.Close()
	offer := func() int {
		w := httptest.NewRecorder()
		c.OfferHandler().ServeHTTP(w, httptest.NewRequest("POST", "/call/offer", strings.NewReader(`{"call":"one","from":"a","sdp":"fixture","video":true}`)))
		return w.Code
	}
	if offer() != 202 || offer() != 409 {
		t.Fatal("offer admission")
	}
	if _, ok := s.Top().(*callview.Talk); !ok {
		t.Fatal("missing native hold")
	}
	now, ok := c.Now()
	if !ok || now.State != native.Ringing || !now.Video {
		t.Fatal("native state")
	}
	m := glass.Model{Line: glass.Line{ID: now.ID, State: now.State.String(), Video: now.Video}}
	if !findControl(glass.Render(m, time.Time{}), "End") {
		t.Fatal("no decline")
	}
	control(c, m, "End", nil)
	if _, ok := c.Now(); ok || s.Top() != page {
		t.Fatal("hold leaked")
	}
	c.SetIncoming(false)
	if offer() != 403 {
		t.Fatal("disabled incoming")
	}
	c.SetAutoAnswer(true)
	c.ToggleAnswerPeer("a")
	if !cfg.Answers("a") || cfg.Answers("b") || cfg.AutoVideo {
		t.Fatal("native audience or camera default")
	}
}
func findControl(v *glass.View, action string) bool {
	for y := 0; y < 800; y += 20 {
		for x := 0; x < 1280; x += 20 {
			if v.Tap(x, y) == action {
				return true
			}
		}
	}
	return false
}
