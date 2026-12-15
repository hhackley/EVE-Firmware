package glass

import (
	"testing"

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
	for _, route := range []string{"System metrics", "Network", "Audio and display", "Services", "Voice stages", "Voice timing", "Event history", "Refresh metrics", "filter0", "Next"} {
		if effect := m.Apply(route); effect != "" || m.Nav != (Navigation{}) {
			t.Fatalf("retired action %q returned %q or changed navigation", route, effect)
		}
	}
	_, cards := m.cards()
	if len(cards) != 7 {
		t.Fatal(cards)
	}
	for _, row := range cards {
		if row.action != "" {
			t.Fatal(row)
		}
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
	m.Day = &Daily{}
	m.Apply("Notifications")
	m.Apply("Back")
	if m.Page != "diagnostics" || m.Nav.route() != "" {
		t.Fatal(m.Page)
	}
}
