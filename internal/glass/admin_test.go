package glass

import (
	"testing"
	"time"

	"github.com/ygelfand/LANovo/internal/terminal"
)

func adminModel() Model {
	var m Model
	m.Admin.Enabled = true
	m.Management.State = terminal.Connected
	m.Apply("Apps")
	m.Apply("admin")
	return m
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
func TestAdminEverydayRoutes(t *testing.T) {
	m := adminModel()
	m.Admin.Everyday = EverydayFixture()
	m.Apply("Apps")
	m.Apply("everyday")
	m.Apply("Shopping")
	m.Apply("check0")
	if !m.Admin.Everyday.Items[0].Done() {
		t.Fatal("item")
	}
	m.Apply("Back")
	m.Apply("Privacy")
	_, list := m.cards()
	for _, row := range list {
		if row.action != "" {
			t.Fatal("restricted")
		}
	}
}
func TestAdminDiagnosticsReturn(t *testing.T) {
	m := adminModel()
	m.Apply("Apps")
	m.Apply("diagnostics")
	m.Apply("Services")
	m.Management.State = terminal.Offline
	_, rows := m.cards()
	if rows[0].value != "Disconnected" || rows[7].value != "Unconfigured" {
		t.Fatal("service state")
	}
	m.Day = &Daily{}
	m.Apply("Notifications")
	m.Apply("Back")
	if m.Page != "diagnostics" || m.Nav.route() != "Services" {
		t.Fatal(m.Page)
	}
}
