package glass

import (
	"fmt"
	"github.com/ygelfand/LANovo/internal/terminal"
	"regexp"
	"strings"
	"time"
)

var shortID = regexp.MustCompile("^[a-f0-9]{8}$")

func localLabel(s string) string {
	lower := strings.ToLower(s)
	if len(s) > 48 || strings.ContainsAny(s, ":/@?=\\\n\r") || strings.Contains(lower, "bearer ") || strings.HasPrefix(lower, "eg_") || strings.HasPrefix(lower, "et_") {
		return "Redacted"
	}
	return s
}

type Administration struct {
	Everyday Everyday
	Maintenance
	Channel string
	Release Release
	Diagnostics
	Now               time.Time
	Enabled           bool
	Hardware, ShortID string
	LastSync          time.Time
	Demo              Enrollment
	Message           string
}
type Enrollment uint8

const (
	LocalStatus Enrollment = iota
	NeedsGrant
	InProgress
	Enrolled
	ExpiredGrant
	NoConnection
	BadCertificate
	WrongProtocol
	Removed
	Inactive
	Intervention
)

func (e Enrollment) info() (terminal.State, string) {
	switch e {
	case NeedsGrant:
		return terminal.Unenrolled, "Administrator required"
	case InProgress:
		return terminal.Enrolling, "Waiting for Core"
	case Enrolled:
		return terminal.Connected, "Enrollment successful"
	case ExpiredGrant:
		return terminal.Unenrolled, "Invalid or expired grant"
	case NoConnection:
		return terminal.Offline, "Connection unavailable"
	case BadCertificate:
		return terminal.Offline, "Certificate verification failed"
	case WrongProtocol:
		return terminal.Incompatible, "Protocol incompatible"
	case Removed:
		return terminal.Revoked, "Revoke and re-enroll"
	case Inactive:
		return terminal.Disabled, "Terminal disabled"
	}
	return terminal.Invalid, "Administrator review"
}

// EnrollmentLab projects scripted v1 transport outcomes without handling grants.
type EnrollmentLab struct {
	Sequence [10]Enrollment
	Step     int
}

func (l *EnrollmentLab) Next() terminal.Snapshot {
	if l.Step >= len(l.Sequence) {
		return terminal.Snapshot{State: terminal.Invalid}
	}
	state, _ := l.Sequence[l.Step].info()
	l.Step++
	return terminal.Snapshot{State: state}
}
func (m Model) operations() bool {
	return m.Page == "admin" || m.Page == "diagnostics" || m.Page == "everyday"
}
func adminEnabled(m Model) bool         { return m.Admin.Enabled }
func item(title, value string) homeCard { return homeCard{title, value, "", "box"} }
func link(title, value string) homeCard { return homeCard{title, value, title, "lens"} }
func (m Model) adminCards() (string, []homeCard) {
	if m.Page == "everyday" {
		return m.utilityCards()
	}
	if m.Page == "diagnostics" {
		return m.diagnosticCards()
	}
	a := m.Admin
	c := m.LocalSummary()
	status := c.State
	state := string(status)
	sync := "Unavailable"
	if !a.LastSync.IsZero() {
		sync = a.LastSync.UTC().Format("02 Jan 15:04 UTC")
	}
	compatibility := "Unknown"
	if status == terminal.Connected {
		compatibility = "Compatible"
	} else if status == terminal.Incompatible {
		compatibility = "Incompatible"
	}
	r := m.Nav.route()
	if r == "Maintenance" {
		return m.maintenanceCards()
	}
	if r == "Updates" || r == "Release simulation" {
		return m.updateCards()
	}
	switch r {
	case "":
		return "Administration", []homeCard{link("Device information", fallback(c.Name, "This terminal")), link("Connection", state), link("Enrollment", "Local status"), link("Device settings", "Local preferences"), link("Updates", "Version and trust"), link("Maintenance", "Protected simulations"), link("About LANovo", "Protected native page")}
	case "Device information":
		rev := "Unavailable"
		if c.Revision > 0 {
			rev = fmt.Sprint(c.Revision)
		}
		return r, []homeCard{item("Display name", fallback(c.Name, "Unconfigured")), item("Room", fallback(c.Room, "Unassigned")), item("Terminal ID suffix", fallback(c.IDSuffix, "Unavailable")), item("Hardware", fallback(a.Hardware, "Unknown")), item("LANovo", fallback(m.Firmware, "Unavailable")), item("EVE Glass", "v0.5 development"), item("Core protocol", "v1 / "+compatibility), item("Config revision", rev), item("Last sync", sync)}
	case "Connection":
		return r, []homeCard{item("EVE Core", state), item("Protocol v1", compatibility), item("Last successful sync", sync), item("Configuration", "Managed in Core"), item("Fleet", "Central access only"), link("Enrollment", "Review local status")}
	case "Enrollment":
		hint := "Local administrator required"
		if a.Demo != LocalStatus {
			s, text := a.Demo.info()
			state = string(s)
			hint = text
		} else {
			switch status {
			case terminal.Connected:
				hint = "Enrolled"
			case terminal.Enrolling:
				hint = "Waiting for Core"
			case terminal.Revoked:
				hint = "New enrollment required"
			case terminal.Incompatible:
				hint = "Check protocol version"
			case terminal.Offline, terminal.Reconnecting:
				hint = "Check connectivity"
			}
		}
		cards := []homeCard{item("Terminal", state), item("Enrollment", hint), item("Access", "Core administrator only"), item("Transport", "TLS verification required"), item("Rotation", "Requires new enrollment")}
		if a.Demo == LocalStatus {
			cards = append(cards, link("Preview lifecycle", "Offline simulation"))
		} else {
			cards = append(cards, link("Next simulation", "No credentials used"))
		}
		return r, cards
	}
	return "Unavailable", nil
}
func (m *Model) adminAction(key string) string {
	if m.Admin.Task == NativeAbout {
		m.clearTask("")
	}
	if key == "Back" {
		m.clearTask("")
		m.Admin.Demo = LocalStatus
		m.Nav.pop()
		m.Admin.Message = ""
		return ""
	}
	_, list := m.adminCards()
	if key == "Next" && m.Nav.Offset+9 < len(list) {
		m.Nav.Offset += 9
		return ""
	}
	if key == "Previous" {
		m.Nav.Offset = max(0, m.Nav.Offset-9)
		return ""
	}
	for _, row := range list {
		if key == "" || row.action != key {
			continue
		}
		if m.Nav.route() == "Maintenance" {
			return m.maintenanceAction(key, time.Now())
		}
		switch key {
		case "About LANovo":
			return m.beginAbout(time.Now())
		case "Release simulation":
			m.Admin.Release = Release{Version: "0.5.1"}
			m.Nav.push(key)
		case "Advance simulation":
			m.Admin.Release.Step()
		case "Refresh metrics":
			return "local-metrics"
		case "filter0", "filter1", "filter2", "filter3":
			i := int(key[6] - 48)
			m.Admin.Filters[i] = (m.Admin.Filters[i] + 1) % len(filters[i])
			m.Nav.Offset = 0
		case "Device settings":
			if m.Prefs.Enabled {
				m.Page = "Settings"
				m.Nav = Navigation{}
				m.UI = SettingsUI{}
			}
		case "Preview lifecycle":
			m.Admin.Demo = NeedsGrant
		case "Next simulation":
			m.Admin.Demo = m.Admin.Demo%Intervention + 1
		default:
			m.Nav.push(key)
		}
		break
	}
	return ""
}

// DeviceSummary is a single-record presentation contract. A future central
// console must supply its own independently authorized inventory. Glass has
// neither an inventory reader nor a terminal selector.
type DeviceSummary struct {
	Name, Room, IDSuffix string
	Revision             int64
	State                terminal.State
	LastSync             time.Time
}

func (m Model) LocalSummary() DeviceSummary {
	c := m.Management.Config
	id := m.Admin.ShortID
	if !shortID.MatchString(id) {
		id = ""
	}
	s := m.Management.State
	switch s {
	case terminal.Connected, terminal.Unenrolled, terminal.Enrolling, terminal.Reconnecting, terminal.Offline, terminal.Disabled, terminal.Revoked, terminal.Incompatible, terminal.Invalid:
	default:
		s = terminal.Invalid
	}
	return DeviceSummary{localLabel(c.Name), localLabel(c.Room), id, c.Revision, s, m.Admin.LastSync}
}
