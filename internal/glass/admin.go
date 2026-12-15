package glass

import (
	"slices"

	"github.com/ygelfand/LANovo/internal/terminal"
)

type Administration struct {
	Everyday Everyday
	Enabled  bool
}

// ManagementPresentation is the allowlist for shared-display terminal data.
// Room and revision remain with the GUI owners that enforce household scope.
func ManagementPresentation(snapshot terminal.Snapshot) terminal.Snapshot {
	return terminal.Snapshot{State: publicCoreState(snapshot.State), Config: terminal.Config{
		Locale: snapshot.Config.Locale, Zone: snapshot.Config.Zone, Indicator: snapshot.Config.Indicator,
	}}
}

func publicCoreState(state terminal.State) terminal.State {
	switch state {
	case terminal.Disabled, terminal.Connected, terminal.Offline:
		return state
	case terminal.Unenrolled, terminal.Enrolling, terminal.Reconnecting, terminal.Revoked, terminal.Incompatible, terminal.Invalid:
		return terminal.Offline
	default:
		return ""
	}
}

// The native PIN gate authorizes one native action. Glass has no protected
// Administration route. Normalize retained routes before action or drawing.
func (m *Model) EnforceAdministrationBoundary() {
	if m.Page == "diagnostics" && !m.Admin.Enabled || retiredDiagnosticsRoute(m.Page) {
		m.Page = "Apps"
		m.Nav = Navigation{Result: m.Nav.Result}
		m.UI = SettingsUI{}
	} else if m.Page == "diagnostics" || m.Page == "Microphone" {
		m.Nav = Navigation{Result: m.Nav.Result}
		m.UI = SettingsUI{}
	} else if m.Page == "admin" {
		m.Nav = Navigation{}
		m.UI = SettingsUI{}
	} else if protectedAdministrationRoute(m.Page) {
		m.Page = "Apps"
		m.Nav = Navigation{}
		m.UI = SettingsUI{}
	} else if slices.ContainsFunc(m.Nav.Stack[:], protectedAdministrationRoute) {
		m.Nav = Navigation{}
		m.UI = SettingsUI{}
	}
}

func retiredDiagnosticsRoute(route string) bool {
	switch route {
	case "System metrics", "Network", "Audio and display", "Services", "Voice stages", "Voice timing", "Event history", "Refresh metrics":
		return true
	}
	return false
}

func protectedAdministrationRoute(route string) bool {
	switch route {
	case "Administration", "Device information", "Connection", "Updates", "Release simulation", "Maintenance", "About LANovo":
		return true
	}
	return false
}

func (m Model) operations() bool {
	return m.Page == "admin" || m.Page == "diagnostics" || m.Page == "everyday"
}
func adminEnabled(m Model) bool         { return m.Admin.Enabled }
func item(title, value string) homeCard { return homeCard{title, value, "", "box"} }
func link(title, value string) homeCard { return homeCard{title, value, title, "lens"} }
func (m Model) adminCards() (string, []homeCard) {
	switch m.Page {
	case "everyday":
		return m.utilityCards()
	case "diagnostics":
		return m.diagnosticCards()
	}
	return "Unavailable", nil
}

func (m *Model) adminAction(key string) string {
	switch key {
	case "Back":
		m.Nav.pop()
	case "Next":
		_, rows := m.adminCards()
		if m.Nav.Offset+9 < len(rows) {
			m.Nav.Offset += 9
		}
	case "Previous":
		m.Nav.Offset = max(0, m.Nav.Offset-9)
	default:
		_, rows := m.adminCards()
		if key == "" || !slices.ContainsFunc(rows, func(row homeCard) bool { return row.action == key }) {
			return ""
		}
		m.Nav.push(key)
	}
	return ""
}
