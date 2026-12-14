package glass

import (
	"slices"
	"time"

	"github.com/ygelfand/LANovo/internal/terminal"
)

type Administration struct {
	Everyday Everyday
	Diagnostics
	Now     time.Time
	Enabled bool
}

// ManagementPresentation is the allowlist for shared-display terminal data.
// Room and revision remain with the GUI owners that enforce household scope.
func ManagementPresentation(snapshot terminal.Snapshot) terminal.Snapshot {
	state := snapshot.State
	switch state {
	case "", terminal.Disabled, terminal.Connected:
	default:
		state = terminal.Offline
	}
	return terminal.Snapshot{State: state, Config: terminal.Config{
		Locale: snapshot.Config.Locale, Zone: snapshot.Config.Zone, Indicator: snapshot.Config.Indicator,
	}}
}

// The native PIN gate authorizes one native action. Glass has no protected
// Administration route. Normalize retained routes before action or drawing.
func (m *Model) EnforceAdministrationBoundary() {
	if m.Page == "admin" {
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
	case "admin":
		return "Administration", []homeCard{item("Unavailable in Glass", "Use the original LANovo interface")}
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
		switch key {
		case "Refresh metrics":
			return "local-metrics"
		case "filter0", "filter1", "filter2", "filter3":
			i := int(key[6] - '0')
			m.Admin.Filters[i] = (m.Admin.Filters[i] + 1) % len(filters[i])
			m.Nav.Offset = 0
		default:
			m.Nav.push(key)
		}
	}
	return ""
}
