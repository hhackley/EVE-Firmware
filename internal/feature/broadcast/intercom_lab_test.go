//go:build eve_synthetic

package broadcast

import (
	"context"
	"github.com/ygelfand/libcountertop/pkg/audio/tone"
	shared "github.com/ygelfand/libcountertop/pkg/media/broadcast"
	"github.com/ygelfand/libcountertop/pkg/network/peer"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
)

type group []peer.Peer

func (group) Self() peer.Peer      { return peer.Peer{ID: "self"} }
func (g group) Peers() []peer.Peer { return g }
func (g group) Find(id string) (peer.Peer, bool) {
	for _, p := range g {
		if p.ID == id {
			return p, true
		}
	}
	return peer.Peer{}, false
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type chime struct{}

func (chime) Sound(schema.Chime, schema.Chime) tone.Sound { return tone.Sound{} }
func TestNativeBroadcastDelivery(t *testing.T) {
	a := peer.Peer{ID: "a", Secure: 444, Standing: peer.Home, Caps: []string{"broadcast"}, Addrs: []net.IP{net.IPv4(192, 0, 2, 1)}}
	b := a
	b.ID = "b"
	b.Secure = 445
	g := group{a, b}
	client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		buf, _ := io.ReadAll(r.Body)
		if r.URL.Scheme != "https" || r.URL.Port() != "444" || r.URL.Path != shared.Path || string(buf) != "abcd" {
			t.Errorf("wrong native request %v", r.URL)
		}
		return &http.Response{StatusCode: 202, Body: io.NopCloser(strings.NewReader(""))}, nil
	})}
	d := shared.Dependencies{Peers: audience{g, []string{"a", "gone"}}, Sound: silent{}, Tones: chime{}, Client: client}
	if n, e := deliver(d, []byte("abcd")); e != nil || n != 1 {
		t.Fatalf("%v %d", e, n)
	}
	g[0].Caps = nil
	if _, e := deliver(d, []byte("abcd")); e == nil {
		t.Fatal("stale peer")
	}
}
func TestRecordingReleaseAndMute(t *testing.T) {
	for _, mode := range []string{"send", "mute", "cancel", "closed"} {
		frames := make(chan []int16)
		send := make(chan struct{})
		ctx, cancel := context.WithCancel(context.Background())
		go func() {
			frames <- []int16{1, 2}
			switch mode {
			case "send":
				close(send)
			case "cancel":
				cancel()
			case "closed":
				close(frames)
			}
		}()
		pcm, e := record(ctx, frames, send, func() bool { return mode != "mute" })
		cancel()
		if mode == "send" {
			if e != nil || string(pcm) != "\x01\x00\x02\x00" {
				t.Fatal("pcm")
			}
		} else if e == nil || pcm != nil {
			t.Fatal(mode)
		}
	}
}

func TestCommunicationAudience(t *testing.T) {
	p := peer.Peer{ID: "one", Standing: peer.Home, Secure: 444, Caps: []string{"broadcast"}, Addrs: []net.IP{net.IPv4(192, 0, 2, 1)}}
	g := group{p, p}
	g[1].ID = "new"
	a := audience{g, []string{"one", "missing"}}
	if got := a.Peers(); len(got) != 1 || got[0].ID != "one" {
		t.Fatal("expanded")
	}
	g[0].Standing = peer.Open
	if len(a.Peers()) != 0 {
		t.Fatal("revoked")
	}
}
