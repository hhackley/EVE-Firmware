package glass

import (
	"strconv"
	"time"

	"github.com/ygelfand/LANovo/internal/terminal"
)

type WiFiAssociation uint8

const (
	WiFiUnknown WiFiAssociation = iota
	WiFiUnavailable
	WiFiDisconnected
	WiFiConnected
)

type CameraCover uint8

const (
	CameraUnknown CameraCover = iota
	CameraUnavailable
	CameraUnsupported
	CameraCovered
	CameraUncovered
)

// DiagnosticHardware contains current, coarse observations from native owners.
type DiagnosticHardware struct {
	WiFi   WiFiAssociation
	Camera CameraCover
}

func (h DiagnosticHardware) public() DiagnosticHardware {
	if h.WiFi > WiFiConnected {
		h.WiFi = WiFiUnknown
	}
	if h.Camera > CameraUncovered {
		h.Camera = CameraUnknown
	}
	return h
}

type detailBulletin struct {
	health, active, id, title string
	at                        time.Time
}

type ordinaryDetails struct {
	page                string
	portrait, enabled   bool
	muted, known, ready bool
	hardware            DiagnosticHardware
	core                terminal.State
	fps                 int
	bulletin            detailBulletin
}

func (m *Model) OrdinaryDetail() bool {
	return (m.Page == "diagnostics" || m.Page == "Microphone") && !m.Line.busy() && m.Nav.Result == "" && !m.alerting()
}

func (m *Model) detailBulletin() detailBulletin {
	// A separately authorized weather bulletin can overlay ordinary screens.
	// Retain only the fields consulted by that existing overlay.
	b := &m.Bulletins
	if b.Health == "" {
		return detailBulletin{}
	}
	if b.Active != "" {
		return detailBulletin{health: b.Health, active: b.Active}
	}
	if r := &b.History[0]; m.Day != nil && r.Priority >= 3 && r.ID != "" {
		for _, n := range m.Tools.Inbox.items {
			if n.nativeID == r.ID && n.source == "Announcements" && n.pending() && !n.acknowledged && !n.viewed {
				return detailBulletin{health: b.Health, id: n.nativeID, title: n.title, at: n.at}
			}
		}
	}
	return detailBulletin{}
}

func (m *Model) OrdinaryDetailBulletin() bool {
	return m.detailBulletin().health != ""
}

func (m *Model) ordinaryDetails() ordinaryDetails {
	out := ordinaryDetails{page: m.Page, portrait: m.Portrait, muted: m.Muted}
	out.known = m.Known && !m.Muted
	out.ready = m.Voice && out.known
	if m.Page == "diagnostics" {
		out.enabled = m.Admin.Enabled
		out.hardware = m.Hardware.public()
		out.core = publicCoreState(m.Management.State)
		out.fps = requestedSettingsFPS(m.FPS)
	}
	out.bulletin = m.detailBulletin()
	return out
}

func (m *Model) SameOrdinaryDetails(other *Model) bool {
	return m.ordinaryDetails() == other.ordinaryDetails()
}

// DetailPresentation admits only the inputs consumed by the two ordinary
// details surfaces. Native call and alert takeovers retain their own owners.
func (m Model) DetailPresentation() Model {
	if m.Page != "diagnostics" && m.Page != "Microphone" {
		return m
	}
	if !m.OrdinaryDetail() {
		m.Phase, m.Generation, m.success = "", 0, time.Time{}
		return m
	}
	details := m.ordinaryDetails()
	out := Model{Page: details.page, Portrait: details.portrait, Muted: details.muted, Known: details.known, Voice: details.ready,
		FPS: details.fps, Hardware: details.hardware}
	out.Admin.Enabled = details.enabled
	out.Management.State = details.core
	b := details.bulletin
	out.Bulletins.Health, out.Bulletins.Active = b.health, b.active
	if b.id != "" {
		out.Bulletins.History[0].ID, out.Bulletins.History[0].Priority = b.id, 3
		out.Day = &detailsBulletinDay
		out.Tools.Inbox.items[0] = notice{nativeID: b.id, source: "Announcements", at: b.at, title: b.title}
	}
	return out
}

var detailsBulletinDay Daily

func (m Model) microphoneLabels() (availability, readiness string) {
	switch {
	case m.Muted:
		return "Blocked by privacy controls", "Unavailable"
	case !m.Known:
		return "Unknown hardware state", "Unknown"
	case !m.Voice:
		return "Available", "Unavailable"
	default:
		return "Available", "Ready"
	}
}

func (m Model) diagnosticCards() (string, []homeCard) {
	wifi := [...]string{"Unknown", "Unavailable", "Disconnected", "Connected"}
	camera := [...]string{"Unknown", "Unavailable", "Unsupported", "Covered", "Uncovered"}
	hardware := m.Hardware.public()
	core := "Unavailable"
	switch publicCoreState(m.Management.State) {
	case terminal.Connected:
		core = "Connected"
	case terminal.Offline:
		core = "Offline"
	case terminal.Disabled:
		core = "Locally disabled"
	}
	mic, ready := m.microphoneLabels()
	fps := requestedSettingsFPS(m.FPS)
	quality := "Performance"
	for _, profile := range settingsProfiles {
		if profile.fps == fps {
			quality = profile.title
			break
		}
	}
	return "Diagnostics", []homeCard{
		item("Wi-Fi", wifi[hardware.WiFi]),
		item("EVE Core", core),
		item("Voice readiness", ready),
		item("Microphone", mic),
		item("Camera cover", camera[hardware.Camera]),
		item("Rendering quality", quality),
		item("Requested cadence", strconv.Itoa(fps)+" Hz"),
	}
}
