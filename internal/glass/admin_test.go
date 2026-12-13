package glass

import (
	"fmt"
	"github.com/ygelfand/LANovo/internal/terminal"
	"strings"
	"testing"
	"time"
)

func adminModel() Model {
	var m Model
	m.Admin.Enabled = true
	m.Management = terminal.Snapshot{State: terminal.Connected, Config: terminal.Config{Name: "Display", Revision: 7}}
	m.Apply("Apps")
	m.Apply("admin")
	return m
}
func TestAdminDevice(t *testing.T) {
	m := adminModel()
	m.Apply("Device information")
	_, rows := m.cards()
	if rows[7].value != "7" {
		t.Fatal(rows)
	}
	m.Management.Config.Revision = 9
	_, rows = m.cards()
	if rows[7].value != "9" {
		t.Fatal(rows)
	}
	m.Apply("Back")
	m.Apply("Fleet")
	if m.Nav.Depth != 0 {
		t.Fatal("fleet access")
	}
	m.Apply("Enrollment")
	for e := NeedsGrant; e <= Intervention; e++ {
		l := EnrollmentLab{Sequence: [10]Enrollment{e}}
		m.Management = l.Next()
		m.Admin.Demo = e
		_, rows = m.cards()
		s, h := e.info()
		if rows[0].value != string(s) || rows[1].value != h {
			t.Fatal(e)
		}
	}
	m.Admin.Demo = 0
	m.Management.State = "Bearer private"
	_, rows = m.cards()
	if strings.Contains(fmt.Sprint(rows), "private") {
		t.Fatal("raw state")
	}
}
func TestAdminDiagnostics(t *testing.T) {
	m := adminModel()
	m.Apply("Apps")
	m.Apply("diagnostics")
	now := time.Unix(10000, 0)
	d := &m.Admin.Diagnostics
	d.Metrics = Metrics{At: now, Memory: "45%"}
	for range 29 {
		d.Record(now.Add(-time.Hour), SyncOK)
	}
	d.Record(now, VoiceTimeout)
	d.Record(now, 240)
	if d.Count != 24 {
		t.Fatal(d.Count)
	}
	d.Filters = [4]int{1, 2, 1, 3}
	if len(d.events(now)) != 5 || d.events(now)[4].title != "Voice / Error" {
		t.Fatal("filter")
	}
	m.HealthTick(now.Add(90*time.Second), terminal.Connected)
	m.Apply("System metrics")
	_, cards := m.cards()
	if cards[0].value != "Unavailable" || cards[1].value != "Stale / refresh" {
		t.Fatal(cards)
	}
	m.Apply("Back")
	m.Apply("Voice stages")
	m.Apply("Voice timing")
	d.Timing[2] = 200
	_, cards = m.cards()
	if cards[4].value != "Unavailable" {
		t.Fatal("audible")
	}
	m.Apply("Home")
	m.HealthTick(now, terminal.Connected)
	if !d.At.IsZero() {
		t.Fatal("cleanup")
	}
}
func TestAdminRelease(t *testing.T) {
	m := adminModel()
	m.Apply("Updates")
	m.Apply("Release simulation")
	for i := Available; i <= RestartNeeded; i++ {
		if m.Admin.Release.Phase != i {
			t.Fatal(i)
		}
		m.Apply("Advance simulation")
	}
	for _, r := range []Release{{Invalid: true}, {Interrupted: true}, {Mismatch: true}, {Unsigned: true}, {Incompatible: true}, {Denied: true}, {Failed: true}, {Recovery: true}} {
		r.Version = "1.2.3"
		for range 12 {
			r.Step()
		}
		s, ok := r.Status()
		if ok || r.Phase >= Installed {
			t.Fatal(s, r)
		}
	}
	r := Release{Version: "https://invalid.example"}
	if _, ok := r.Status(); ok {
		t.Fatal("metadata")
	}
}
func TestAdminGate(t *testing.T) {
	for _, cause := range []string{"incorrect", "expired", "revoked", "cancel", "away", "duplicate", "call", "failure", "return", "stale"} {
		m := adminModel()
		m.Apply("Maintenance")
		if m.Apply("Original LANovo") != "local-gate" {
			t.Fatal("gate")
		}
		id := m.Admin.Serial
		now := time.Now()
		m.Apply("Confirm simulation")
		if !m.Admin.Waiting || m.Apply("Reboot terminal") != "" {
			t.Fatal("bypass")
		}
		switch cause {
		case "expired":
			now = now.Add(time.Minute)
		case "revoked":
			m.Management.State = terminal.Revoked
		case "cancel":
			m.Apply("Cancel request")
		case "away":
			m.Apply("Home")
		case "call":
			m.Line.State = "ringing"
		case "stale":
			m.Apply("Cancel request")
			m.Apply("Restart application")
		case "failure":
			m.Admin.SimulateFailure = true
		}
		m.ResolveTask(id, cause != "incorrect", now)
		success := cause == "duplicate" || cause == "failure" || cause == "return"
		if m.Admin.Authorized != success {
			t.Fatal(cause)
		}
		if success {
			m.Apply("Confirm simulation")
			m.ResolveTask(id, true, now)
			m.Apply("Confirm simulation")
			if m.Admin.Authorized || m.Admin.Task != NoTask || m.Admin.Result == "" {
				t.Fatal("replayed")
			}
			if cause == "failure" && m.Admin.Result != "Simulation failed" {
				t.Fatal("failure")
			}
			if cause == "return" {
				m.Apply("Return to EVE")
				if m.Admin.Result != "" {
					t.Fatal("return")
				}
			}
		}
	}
}
func TestAdminApps(t *testing.T) {
	m := adminModel()
	m.Admin.Everyday = EverydayFixture()
	if m.Apply("About LANovo") != "local-gate" {
		t.Fatal("gate")
	}
	id := m.Admin.Serial
	now := time.Now()
	calls := 0
	open := func() bool { calls++; return true }
	if m.OpenAbout(id, now, open) {
		t.Fatal("unauthorized")
	}
	m.ResolveTask(id, true, now)
	if !m.OpenAbout(id, now, open) || m.OpenAbout(id, now, open) || calls != 1 || m.Page != "admin" {
		t.Fatal("handoff")
	}
	m.Apply("Apps")
	m.Apply("everyday")
	m.Apply("Shopping")
	m.Apply("check0")
	if !m.Admin.Everyday.Items[0].Done() {
		t.Fatal("item")
	}
	m.Apply("Back")
	m.Apply("Recipes")
	m.Apply("Recipe steps")
	_, list := m.cards()
	if len(list) != 3 {
		t.Fatal(list)
	}
	m.Admin.Everyday.Mode = NeedsAccess
	_, list = m.cards()
	if len(list) != 1 || list[0].action != "" {
		t.Fatal("access")
	}
	m.Apply("Back")
	m.Apply("Back")
	m.Apply("Privacy")
	_, list = m.cards()
	for _, row := range list {
		if row.action != "" {
			t.Fatal("restricted")
		}
	}
}
func TestAdminBoundaries(t *testing.T) {
	m := adminModel()
	m.Management.Config.Name = "Bearer private"
	m.Admin.ShortID = "eg_private"
	m.Apply("Device information")
	_, rows := m.cards()
	if strings.Contains(fmt.Sprint(rows), "private") {
		t.Fatal("redaction")
	}
	m.Apply("Back")
	m.Apply("About LANovo")
	id := m.Admin.Serial
	m.Apply("Connection")
	m.ResolveTask(id, true, time.Now())
	if m.Admin.Authorized {
		t.Fatal("stale")
	}
	m.Apply("Back")
	m.Apply("About LANovo")
	id = m.Admin.Serial
	m.ResolveTask(id, true, time.Now())
	if m.OpenAbout(id, time.Now(), func() bool { return false }) || m.Admin.Message == "" {
		t.Fatal("missing")
	}
	m.Apply("Apps")
	m.Apply("diagnostics")
	m.Apply("Services")
	m.Management.State = terminal.Offline
	_, rows = m.cards()
	if rows[0].value != "Disconnected" || rows[8].value != "Unconfigured" {
		t.Fatal("service state")
	}
	m.Day = &Daily{}
	m.Apply("Notifications")
	m.Apply("Back")
	if m.Page != "diagnostics" || m.Nav.route() != "Services" {
		t.Fatal(m.Page)
	}
}
func BenchmarkAdmin(b *testing.B) {
	now := time.Unix(1000, 0)
	m := adminModel()
	var v View
	v.Draw(m, now)
	bench := func(name string, fn func()) {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				fn()
			}
		})
	}
	bench("Administration", func() { v.Draw(m, now) })
	bench("NativeAbout", func() {
		m.Apply("About LANovo")
		id := m.Admin.Serial
		m.ResolveTask(id, true, time.Now())
		m.OpenAbout(id, time.Now(), func() bool { return true })
	})
	bench("Protected", func() {
		m.Apply("Maintenance")
		m.Apply("Reboot terminal")
		m.ResolveTask(m.Admin.Serial, true, time.Now())
		m.Apply("Cancel request")
		m.Apply("Back")
	})
	m.Apply("Updates")
	m.Apply("Release simulation")
	m.Apply("Advance simulation")
	bench("Progress", func() { v.Draw(m, now) })
	m.Apply("Apps")
	m.Apply("diagnostics")
	for range 24 {
		m.Admin.Record(now, LostCore)
	}
	bench("Metrics", func() { m.Admin.Metrics = Metrics{At: now, CPU: "23%"}; m.HealthTick(now, terminal.Connected) })
	m.Admin.Filters[0] = 1
	bench("Filter", func() { m.Admin.events(now) })
	bench("Diagnostics", func() { v.Draw(m, now) })
	m.Media.Active = true
	m.Day = &Daily{SyntheticMessage: true, MessageID: "lab", MessageTitle: "Test"}
	bench("MediaNotice", func() { m.ObserveDay(m.Day, now); v.Draw(m, now) })
}
func TestAdminInventoryAndTouches(t *testing.T) {
	// Owner-side mock collection only. Each model gets exactly its own snapshot.
	var central [5]DeviceSummary
	for i := range central {
		m := adminModel()
		m.Admin.ShortID = fmt.Sprintf("%08d", i+1)
		m.Management.Config.Name = fmt.Sprintf("Fixture %d", i+1)
		central[i] = m.LocalSummary()
		if i > 0 && central[i] == central[i-1] {
			t.Fatal("identity")
		}
	}
	for _, portrait := range []bool{false, true} {
		m := adminModel()
		m.Portrait = portrait
		m.Admin.Everyday = EverydayFixture()
		m.Apply("Apps")
		var v View
		for _, a := range []string{"admin", "Device information", "Back", "Updates", "Release simulation", "Advance simulation", "Apps", "diagnostics", "Event history", "filter1", "Apps", "everyday", "Calendar", "Back", "Privacy"} {
			v.Draw(m, time.Time{})
			if !findTap(&v, a) {
				t.Fatal(portrait, a, m.Page)
			}
			m.Apply(a)
		}
	}
}
