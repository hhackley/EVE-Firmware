package announcement

import (
	"crypto/ed25519"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"github.com/ygelfand/libcountertop/pkg/fetch"
	"math/big"
	"net"
	"net/http"
	"testing"
	"time"
)

var seed = ed25519.NewKeyFromSeed(make([]byte, 32))
var clock = time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)

func sample() Event {
	return Event{ID: "urn:oid:2.49.0.1.840.0.fixture", Zone: "fixture", Name: "Tornado Warning", Area: "Test zone", Kind: "Alert", Status: "Actual", Sent: clock, Effective: clock, Expires: clock.Add(time.Hour)}
}
func terminal() *Engine {
	p := Defaults()
	p.Spoken = true
	p.Room = "A"
	return New("fixture", "A", seed.Public().(ed25519.PublicKey), p)
}
func submit(e *Engine, now time.Time, events ...Event) error {
	b, _ := json.Marshal(Snapshot{Origin, "fixture", now, false, events})
	return e.Accept(b, ed25519.Sign(seed, append([]byte(Domain), b...)), now)
}

type probe struct {
	busy               bool
	requests, releases int
	state              string
	last               Request
}

func (p *probe) Acquire() Lease {
	if p.busy {
		return nil
	}
	return p
}
func (p *probe) Poll() string           { return p.state }
func (p *probe) Release()               { p.releases++ }
func (p *probe) Request(r Request) bool { p.last = r; p.requests++; return true }
func TestTrusted(t *testing.T) {
	a := sample()
	for _, change := range []func(*Event){func(a *Event) { a.ID = "urn:oid:ctl.warning.1" }, func(a *Event) { a.Zone = "elsewhere" }, func(a *Event) { a.Status = "Test" }, func(a *Event) { a.Effective = clock.Add(time.Hour) }, func(a *Event) { a.Kind = "Update" }} {
		e := terminal()
		b := a
		change(&b)
		if submit(e, clock, b) == nil || len(e.queue) > 0 {
			t.Fatal("invalid")
		}
	}
	e := terminal()
	if e.Accept([]byte("Actual Extreme"), nil, clock) == nil {
		t.Fatal("unsigned")
	}
	if err := submit(e, clock, a); err != nil {
		t.Fatal(err)
	}
	p := &probe{state: "playing"}
	e.Step(clock, p)
	e.Step(clock, p)
	if e.Active == "" || !p.last.Tone {
		t.Fatal("speech")
	}
	e.Fail()
	if len(e.active) != 1 || e.Health == "Current" || p.releases != 1 {
		t.Fatal("failure")
	}
	submit(e, clock, a)
	e.Step(clock, p)
	if p.requests != 1 {
		t.Fatal("duplicate")
	}
	b := a
	b.Kind = "Update"
	b.Previous = a.ID
	b.ID += "2"
	b.Sent = clock.Add(time.Second)
	b.Area = "Fixture B"
	if submit(e, b.Sent, b) != nil {
		t.Fatal("revision")
	}
	e.Step(b.Sent, p)
	if p.requests != 2 {
		t.Fatal("update")
	}
	c := b
	c.Kind = "Cancel"
	c.Previous = b.ID
	c.ID += "3"
	c.Sent = b.Sent.Add(time.Second)
	if submit(e, c.Sent, c) != nil || len(e.active) > 0 || p.releases != 2 || e.History[0].State != "Cancel" {
		t.Fatal("cancel")
	}
}
func TestFive(t *testing.T) {
	for i := range 5 {
		e := terminal()
		e.room = string(rune('A' + i))
		e.Policy.Whole = true
		p := &probe{state: "complete"}
		for range 3 {
			if submit(e, clock, sample()) != nil {
				t.Fatal("feed")
			}
			e.Step(clock, p)
		}
		if p.requests != 1 || e.History[0].State != "Completed" {
			t.Fatal(i)
		}
	}
}
func TestFreshness(t *testing.T) {
	a := sample()
	e := terminal()
	p := &probe{}
	submit(e, clock, a)
	e.Step(clock.Add(Fresh), p)
	if p.requests != 0 || e.Health != "Stale feed" {
		t.Fatal("stale")
	}
	e.Fail()
	submit(e, a.Expires, a)
	e.Step(a.Expires, p)
	if p.requests != 0 || len(e.active) > 0 || e.History[0].State != "Expired" {
		t.Fatal("expiry")
	}
}
func TestPriority(t *testing.T) {
	e := terminal()
	p := &probe{state: "playing"}
	a := sample()
	a.Name = "Severe Thunderstorm Warning"
	a.ID += "other"
	submit(e, clock, a)
	e.Step(clock, p)
	submit(e, clock, sample())
	e.Step(clock, p)
	if p.requests != 2 || p.releases != 1 || !p.last.Tone {
		t.Fatal("preemption")
	}
	p.state = "failed"
	e.Step(clock, p)
	if e.History[0].State != "Stopped or failed" {
		t.Fatal("failure")
	}
	e.Test(p, clock)
	if !p.last.Test || p.last.Tone {
		t.Fatal("test isolation")
	}
}
func TestPolicy(t *testing.T) {
	p := terminal().Policy
	p.Quiet = true
	if p.allows("A", 23, 4, "Alert") || p.allows("B", 12, 4, "Alert") || p.allows("A", 12, 2, "Alert") {
		t.Fatal("policy")
	}
	p.Override = true
	if !p.allows("A", 23, 4, "Alert") || p.allows("A", 23, 3, "Alert") {
		t.Fatal("override")
	}
}
func TestStrict(t *testing.T) {
	fetch.Verify(false)
	defer fetch.Verify(true)
	tr := NewWeatherTransport()
	req, _ := http.NewRequest("GET", "https://example.invalid/alerts", nil)
	if _, err := tr.RoundTrip(req); err == nil {
		t.Fatal("origin")
	}
	// In-memory TLS only. No sockets, DNS or external requests.
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{"api.weather.gov"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(nil, cert, cert, seed.Public(), seed)
	if err != nil {
		t.Fatal(err)
	}
	l, r := net.Pipe()
	defer l.Close()
	defer r.Close()
	l.SetDeadline(time.Now().Add(3 * time.Second))
	go tls.Server(r, &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: seed}}}).Handshake()
	if err := tls.Client(l, tr.transport.TLSClientConfig).Handshake(); err == nil {
		t.Fatal("self signed")
	}
}
func TestLatency(t *testing.T) {
	e := terminal()
	p := &probe{}
	b, _ := json.Marshal(Snapshot{Origin, "fixture", clock, false, []Event{sample()}})
	sig := ed25519.Sign(seed, append([]byte(Domain), b...))
	start := time.Now()
	if e.Accept(b, sig, clock) != nil || e.History[0].ID == "" {
		t.Fatal("notice")
	}
	notice := time.Since(start)
	e.Step(clock, p)
	if p.requests != 1 {
		t.Fatal("request")
	}
	t.Log("signed fixture to record", notice, "to playback request", time.Since(start))
}
func TestStaleSignedSnapshot(t *testing.T) {
	a := sample()
	for _, s := range []Snapshot{{Origin, "fixture", clock, false, []Event{a}}, {"https://example.invalid", "fixture", clock.Add(Fresh), false, []Event{a}}, {Origin, "fixture", clock, true, nil}} {
		e := terminal()
		b, _ := json.Marshal(s)
		sig := ed25519.Sign(seed, append([]byte(Domain), b...))
		if e.Accept(b, sig, clock.Add(Fresh)) == nil || len(e.queue) != 0 || e.Health == "Current" {
			t.Fatal("invalid snapshot")
		}
	}
}
func TestNonmaterialAndConcurrent(t *testing.T) {
	a := sample()
	b := a
	b.ID += "2"
	b.Previous = a.ID
	b.Sent = clock.Add(time.Second)
	b.Kind = "Update"
	e := terminal()
	p := &probe{state: "complete"}
	if submit(e, clock, a) != nil {
		t.Fatal()
	}
	e.Step(clock, p)
	if submit(e, b.Sent, b) != nil {
		t.Fatal()
	}
	e.Step(b.Sent, p)
	if p.requests != 1 {
		t.Fatal("nonmaterial")
	}
	c := sample()
	c.ID += "3"
	c.Name = "Severe Thunderstorm Warning"
	d := sample()
	d.ID += "4"
	if submit(e, b.Sent, c, d) != nil {
		t.Fatal()
	}
	e.Step(b.Sent, p)
	if !p.last.Tone {
		t.Fatal("priority")
	}
	e.Step(b.Sent, p)
	if p.requests != 3 || p.last.Tone {
		t.Fatal("queue")
	}
}
