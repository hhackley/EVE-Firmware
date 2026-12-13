package glass

import (
	"github.com/ygelfand/LANovo/internal/terminal"
	"time"
)

type LocalTask uint8

const (
	NoTask LocalTask = iota
	RestartApp
	RebootPanel
	Reconnect
	ResetLayout
	Original
	RecoveryGuide
	NativeAbout
)

var tasks = [...]struct{ name, consequence string }{
	{}, {"Restart application", "Ends calls and playback"}, {"Reboot terminal", "Interrupts all local services"}, {"Reconnect services", "Drops current connections"}, {"Reset dashboard", "Erases local pins and layout"}, {"Original LANovo", "Leaves the Glass interface"}, {"Recovery guide", "Review same-device recovery"},
}

type Maintenance struct {
	Serial              uint64
	Task                LocalTask
	Waiting, Authorized bool
	Deadline            time.Time
	Binding             terminal.Snapshot
	Result              string
	SimulateFailure     bool
}

func (m *Model) clearTask(result string) {
	a := &m.Admin.Maintenance
	*a = Maintenance{Serial: a.Serial + 1, Result: result, SimulateFailure: a.SimulateFailure}
}
func (m *Model) CheckTask(now time.Time) {
	a := m.Admin.Maintenance
	if a.Task == NoTask {
		return
	}
	switch {
	case m.Page != "admin" || (m.Nav.route() != "Maintenance" && !(a.Task == NativeAbout && m.Nav.Depth == 0)) || m.Line.busy() || m.Nav.Result != "" || m.alerting():
		m.clearTask("")
	case m.Management != a.Binding || m.Management.State == terminal.Revoked:
		m.clearTask("Authorization revoked")
	case !now.Before(a.Deadline):
		m.clearTask("Authorization expired")
	}
}
func (m *Model) ResolveTask(id uint64, allowed bool, now time.Time) {
	m.CheckTask(now)
	a := &m.Admin.Maintenance
	if id != a.Serial || !a.Waiting {
		return
	}
	if !allowed {
		m.clearTask("Authorization denied")
		return
	}
	a.Waiting = false
	a.Authorized = true
}
func (m *Model) maintenanceAction(key string, now time.Time) string {
	m.CheckTask(now)
	a := &m.Admin.Maintenance
	if key == "Cancel request" {
		m.clearTask("Cancelled")
		return ""
	}
	if key == "Return to EVE" {
		m.clearTask("")
		return ""
	}
	if key == "Confirm simulation" && a.Authorized {
		result := "Simulation complete"
		switch a.Task {
		case Original:
			result = "Original interface preview"
		case RecoveryGuide:
			result = "Recovery checklist"
		}
		if a.SimulateFailure {
			result = "Simulation failed"
		}
		m.clearTask(result)
		return ""
	}
	if a.Task != NoTask || m.Management.State == terminal.Revoked {
		return ""
	}
	for i, t := range tasks {
		if i != 0 && key == t.name {
			m.clearTask("")
			a.Task = LocalTask(i)
			a.Waiting = true
			a.Deadline = now.Add(45 * time.Second)
			a.Binding = m.Management
			return "local-gate"
		}
	}
	return ""
}
func (m Model) maintenanceCards() (string, []homeCard) {
	a := m.Admin.Maintenance
	if a.Task != NoTask {
		t := tasks[a.Task]
		list := []homeCard{item(t.name, t.consequence), item("Scope", "This terminal only"), link("Cancel request", "Keep current settings")}
		if a.Authorized {
			return "Confirm simulation", append(list, link("Confirm simulation", "No real operation"))
		}
		return "Authorization required", append(list, item("Local access", "Use native PIN gate"))
	}
	switch a.Result {
	case "Recovery checklist":
		return a.Result, []homeCard{item("Original interface", "Use native launcher"), item("Backup", "Same terminal only"), item("Failed update", "Stop and seek review"), item("Core recovery", "Separate admission required"), link("Return to EVE", "Close guide")}
	case "Original interface preview":
		return a.Result, []homeCard{item("Native handoff", "Simulation only"), item("Original settings", "Native protection retained"), link("Return to EVE", "Resume administration")}
	}
	var list []homeCard
	if a.Result != "" {
		list = append(list, item("Outcome", a.Result))
	}
	for _, t := range tasks[1:] {
		if m.Management.State == terminal.Revoked {
			list = append(list, item(t.name, "Authorization revoked"))
		} else {
			list = append(list, link(t.name, t.consequence))
		}
	}
	return "Maintenance", append(list, item("Import and export", "Native administrator only"), item("Factory reset", "Unavailable in Glass"))
}

// Only the read-only native About page can consume this specific continuation.
func (m *Model) beginAbout(now time.Time) string {
	if m.Page != "admin" || m.Nav.Depth != 0 || m.Admin.Task != NoTask || m.Management.State == terminal.Revoked {
		return ""
	}
	m.clearTask("")
	a := &m.Admin.Maintenance
	a.Task = NativeAbout
	a.Binding = m.Management
	a.Deadline = now.Add(45 * time.Second)
	a.Waiting = true
	return "local-gate"
}
func (m *Model) OpenAbout(id uint64, now time.Time, open func() bool) bool {
	m.CheckTask(now)
	if m.Admin.Serial != id || m.Admin.Task != NativeAbout || !m.Admin.Authorized || m.Nav.Depth != 0 {
		return false
	}
	m.clearTask("")
	if !open() {
		m.Admin.Message = "Native page unavailable"
		return false
	}
	return true
}
