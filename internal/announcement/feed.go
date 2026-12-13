// Package announcement owns terminal policy. Its single owner serializes ingestion,
// timer ticks, policy changes and audio callbacks. No native warning import.
package announcement

import (
	"crypto/ed25519"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const Origin = "https://api.weather.gov"
const Domain = "EVE-NWS-1\n"
const Fresh = 150 * time.Second

// WeatherTransport belongs at the shared collector only. No inherited route,
// proxy, custom root, cookie jar, redirect or global TLS verification policy.
type WeatherTransport struct{ transport http.Transport }

func NewWeatherTransport() *WeatherTransport {
	t := &WeatherTransport{}
	t.transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, ServerName: "api.weather.gov"}
	t.transport.ResponseHeaderTimeout = 15 * time.Second
	return t
}
func (t *WeatherTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method != "GET" || r.URL.Scheme != "https" || r.URL.Host != "api.weather.gov" || r.URL.User != nil || r.Host != "" && r.Host != r.URL.Host || r.URL.Opaque != "" || r.URL.Path != "/alerts/active" && r.URL.Path != "/alerts" {
		return nil, errors.New("unexpected weather origin")
	}
	resp, err := t.transport.RoundTrip(r)
	if err == nil && resp.StatusCode >= 300 && resp.StatusCode < 400 && resp.StatusCode != 304 {
		resp.Body.Close()
		return nil, errors.New("weather redirect refused")
	}
	return resp, err
}

// Snapshot is a signed collector heartbeat with the last successful upstream
// fetch time. Missing events never imply cancellation. IDs refer to CAP messages.
type Snapshot struct {
	Origin, Zone string
	Retrieved    time.Time
	Failed       bool
	Events       []Event
}
type Event struct {
	ID, Previous, Kind, Status, Zone, Name, Area, Instructions string
	Sent, Effective, Expires                                   time.Time
}
type Policy struct {
	Spoken, Whole, Quiet, Override, Changes, Resolution, Tone bool
	Room                                                      string
	Threshold, Volume, Start, End                             int
}

func Defaults() Policy {
	return Policy{Threshold: 3, Volume: 35, Start: 22, End: 7, Changes: true, Tone: true}
}
func (p Policy) allows(room string, hour, priority int, kind string) bool {
	if !p.Spoken || priority == 0 || p.Volume <= 0 || p.Volume > 100 || p.Threshold < 1 || p.Threshold > 4 || priority < p.Threshold || !p.Whole && (room == "" || p.Room != room) || kind == "Update" && !p.Changes || (kind == "Cancel" || kind == "Expired") && !p.Resolution {
		return false
	}
	if !p.Quiet {
		return true
	}
	if p.Start < 0 || p.Start > 23 || p.End < 0 || p.End > 23 {
		return false
	}
	quiet := hour >= p.Start && hour < p.End
	if p.Start >= p.End {
		quiet = hour >= p.Start || hour < p.End
	}
	return !quiet || priority == 4 && p.Override
}
func (e Event) priority() int {
	switch {
	case e.Name == "Tornado Warning":
		return 4
	case strings.HasSuffix(e.Name, " Warning"):
		return 3
	case strings.HasSuffix(e.Name, " Watch"):
		return 2
	case strings.HasSuffix(e.Name, " Advisory"):
		return 1
	}
	return 0
}
func (e Event) text() string {
	if e.Kind == "Cancel" || e.Kind == "Expired" {
		return fmt.Sprintf("%s. %s. %s.", map[string]string{"Cancel": "Cancelled", "Expired": "Expired"}[e.Kind], e.Name, e.Area)
	}
	prefix := ""
	if e.Kind == "Update" {
		prefix = "Updated. "
	}
	return fmt.Sprintf("%sNational Weather Service. %s. %s. Until %s. %s", prefix, e.Name, e.Area, e.Expires.UTC().Format("January 2, 15:04 UTC"), e.Instructions)
}

var identifier = regexp.MustCompile(`^urn:oid:2\.49\.0\.1\.840\.0\.[A-Za-z0-9._-]+$`)

type Record struct {
	Resolved               bool
	ID, Title, Body, State string
	Priority               int
}
type View struct {
	Health  string
	Last    time.Time
	History [8]Record
	Active  string
}
type Engine struct {
	View
	Policy     Policy
	zone, room string
	key        ed25519.PublicKey
	seen       map[string]Event
	active     map[string]Event
	queue      []Event
	playing    Event
	lease      Lease
}

func New(zone, room string, key ed25519.PublicKey, p Policy) *Engine {
	return &Engine{View: View{Health: "Not configured"}, Policy: p, zone: zone, room: room, key: append(ed25519.PublicKey(nil), key...), seen: map[string]Event{}, active: map[string]Event{}}
}
func (e *Engine) Fail() { e.Health = "Feed unavailable"; e.clear("Unverified") }
func (e *Engine) Accept(body, signature []byte, now time.Time) error {
	var s Snapshot
	bad := func() error { e.Fail(); return errors.New("untrusted or invalid weather snapshot") }
	if len(body) > 256<<10 || len(e.key) != ed25519.PublicKeySize || !ed25519.Verify(e.key, append([]byte(Domain), body...), signature) || json.Unmarshal(body, &s) != nil || s.Origin != Origin || s.Zone == "" || s.Zone != e.zone || s.Failed || s.Retrieved.Before(e.Last) || s.Retrieved.After(now) || s.Retrieved.IsZero() || len(s.Events) > 128 {
		return bad()
	}
	if now.Sub(s.Retrieved) >= Fresh {
		e.Fail()
		e.Health = "Stale feed"
		return errors.New("stale weather snapshot")
	}
	// Validate the whole batch before mutating lifecycle state.
	known := map[string]Event{}
	live := map[string]Event{}
	for k, a := range e.active {
		live[k] = a
	}
	for _, a := range s.Events {
		if len(a.Name) > 160 || len(a.Area) > 2048 || len(a.Instructions) > 16384 || a.Status != "Actual" || a.Zone != e.zone || !identifier.MatchString(a.ID) || a.Name == "" || a.Area == "" || a.Sent.IsZero() || a.Sent.After(s.Retrieved) || a.Effective.IsZero() || a.Effective.After(s.Retrieved) || a.Expires.IsZero() || a.Kind != "Cancel" && !a.Expires.After(a.Effective) {
			return bad()
		}
		old, ok := e.seen[a.ID]
		if !ok {
			old, ok = known[a.ID]
		}
		if ok {
			if old != a {
				return bad()
			}
			continue
		}
		switch a.Kind {
		case "Alert":
			if a.Previous != "" {
				return bad()
			}
		case "Update", "Cancel":
			parent, ok := live[a.Previous]
			if !ok || !a.Sent.After(parent.Sent) {
				return bad()
			}
			delete(live, a.Previous)
		default:
			return bad()
		}
		known[a.ID] = a
		if a.Kind != "Cancel" {
			live[a.ID] = a
		}
	}
	if len(live) > 128 || len(known)+len(e.seen) > 4096 {
		return bad()
	}
	e.Last = s.Retrieved
	e.Health = "Current"
	for _, a := range s.Events {
		if _, ok := e.seen[a.ID]; ok {
			continue
		}
		e.seen[a.ID] = a
		parent := e.active[a.Previous]
		if a.Previous != "" {
			delete(e.active, a.Previous)
			e.remove(a.Previous, "Superseded")
		}
		if a.Kind != "Cancel" {
			if !now.Before(a.Expires) {
				a.Kind = "Expired"
				e.record(a, "Expired")
				continue
			}
			e.active[a.ID] = a
		}
		if a.Kind == "Update" && a.Name == parent.Name && a.Area == parent.Area && a.Instructions == parent.Instructions && a.Expires.Equal(parent.Expires) {
			e.record(a, "Unchanged")
			continue
		}
		e.offer(a, now)
	}
	e.Tick(now)
	return nil
}
func (e *Engine) record(a Event, state string) {
	copy(e.History[1:], e.History[:len(e.History)-1])
	e.History[0] = Record{a.Kind == "Cancel" || a.Kind == "Expired", a.ID, a.Name, a.text(), state, a.priority()}
}
func (e *Engine) offer(a Event, now time.Time) {
	if a.Kind == "Expired" {
		for i, r := range e.History {
			if r.ID == a.ID {
				e.History[i] = Record{true, a.ID, a.Name, a.text(), "Expired", a.priority()}
				break
			}
		}
	} else {
		e.record(a, a.Kind)
	}
	if e.Health != "Current" || now.Sub(a.Sent) >= Fresh || !e.Policy.allows(e.room, now.Hour(), a.priority(), a.Kind) {
		return
	}
	e.queue = append(e.queue, a)
	if e.lease != nil && a.priority() > e.playing.priority() {
		e.finish("Interrupted")
	}
}
func (e *Engine) Tick(now time.Time) {
	if e.Health == "Current" && (now.Before(e.Last) || now.Sub(e.Last) >= Fresh) {
		e.Health = "Stale feed"
		e.clear("Stale")
	}
	for id, a := range e.active {
		if !now.Before(a.Expires) {
			delete(e.active, id)
			e.remove(id, "Expired")
			a.Kind = "Expired"
			a.Sent = a.Expires
			e.offer(a, now)
		}
	}
	for id, a := range e.seen {
		if now.Sub(a.Expires) > 24*time.Hour && now.Sub(a.Sent) > 24*time.Hour {
			delete(e.seen, id)
		}
	}
}
