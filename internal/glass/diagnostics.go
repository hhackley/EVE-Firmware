package glass

import (
	"fmt"
	"github.com/ygelfand/LANovo/internal/terminal"
	"time"
)

type Health uint8

const (
	UnknownHealth Health = iota
	Healthy
	Degraded
	Disconnected
	Unconfigured
	Unavailable
	NeedsAccess
	Unsupported
)

func (h Health) String() string {
	names := [...]string{"Unknown", "Healthy", "Degraded", "Disconnected", "Unconfigured", "Unavailable", "Authorization required", "Incompatible"}
	if int(h) >= len(names) {
		return names[0]
	}
	return names[h]
}

type Metrics struct {
	At                                                time.Time
	CPU, Memory, Storage, Temperature, Signal, Uptime string
	Busy, Total                                       float64
	HA, Wifi, Wake, Audio                             Health
}
type EventCode uint8

const (
	SyncOK EventCode = iota
	LostCore
	Expired
	VoiceTimeout
	VoiceCancelled
	DeliveryFailed
	LinkLost
)

var eventLabels = [...]struct{ component, severity, category string }{
	{"Core", "Info", "Synchronized"}, {"Core", "Error", "Disconnected"}, {"Core", "Error", "Authorization"}, {"Voice", "Error", "Timeout"}, {"Voice", "Info", "Cancelled"}, {"Voice", "Error", "Playback failed"}, {"Network", "Error", "Disconnected"},
}

type diagnosticEvent struct {
	at   time.Time
	code EventCode
}
type Diagnostics struct {
	Metrics
	Stale   bool
	History [24]diagnosticEvent
	Count   int
	Filters [4]int
	Timing  [6]int
	Stages  [7]Health
}

func (d *Diagnostics) Record(now time.Time, c EventCode) {
	if int(c) >= len(eventLabels) {
		return
	}
	d.Count = min(24, d.Count+1)
	copy(d.History[1:d.Count], d.History[:d.Count-1])
	d.History[0] = diagnosticEvent{now, c}
}

var filters = [4][]string{{"Any severity", "Error", "Info"}, {"All components", "Core", "Voice", "Network"}, {"All times", "Last 5 minutes", "Last hour"}, {"Any category", "Disconnected", "Authorization", "Timeout", "Cancelled", "Playback failed", "Synchronized"}}

func (d Diagnostics) events(now time.Time) []homeCard {
	var out []homeCard
	for i, f := range d.Filters {
		out = append(out, homeCard{[]string{"Severity", "Component", "Window", "Category"}[i], filters[i][f], fmt.Sprintf("filter%d", i), "lens"})
	}
	for _, e := range d.History[:d.Count] {
		l := eventLabels[e.code]
		f := d.Filters
		if f[0] != 0 && filters[0][f[0]] != l.severity || f[1] != 0 && filters[1][f[1]] != l.component || f[3] != 0 && filters[3][f[3]] != l.category {
			continue
		}
		if f[2] > 0 && now.Sub(e.at) > []time.Duration{0, 5 * time.Minute, time.Hour}[f[2]] {
			continue
		}
		out = append(out, item(l.component+" / "+l.severity, e.at.UTC().Format("15:04")+"  "+l.category))
	}
	if len(out) == 4 {
		out = append(out, item("No events", "Adjust filters"))
	}
	return out
}
func (m *Model) HealthTick(now time.Time, previous terminal.State) {
	d := &m.Admin.Diagnostics
	if m.Page != "diagnostics" {
		d.Metrics = Metrics{}
		d.Stale = false
		d.Filters = [4]int{}
		return
	}
	d.Stale = d.At.IsZero() || now.Sub(d.At) > time.Minute || now.Before(d.At)
	if previous != m.Management.State {
		switch m.Management.State {
		case terminal.Connected:
			d.Record(now, SyncOK)
		case terminal.Offline:
			d.Record(now, LostCore)
		case terminal.Revoked:
			d.Record(now, Expired)
		}
	}
	m.Admin.Now = now.UTC().Truncate(time.Minute)
}
func (m Model) diagnosticCards() (string, []homeCard) {
	d := m.Admin.Diagnostics
	r := m.Nav.route()
	if d.Stale {
		d.Wifi = UnknownHealth
		d.HA = UnknownHealth
		d.Wake = UnknownHealth
		d.Audio = UnknownHealth
	}
	metric := func(title, value string) homeCard {
		if d.Stale && value != "" {
			value = "Stale / refresh"
		}
		return item(title, fallback(value, "Unavailable"))
	}
	mic := choose(!m.Known, "Unknown", choose(m.Muted, "Hardware muted", "Available"))
	camera := choose(m.Line.Camera, "Available", "Covered or unavailable")
	switch r {
	case "System metrics":
		return r, []homeCard{metric("CPU utilization", d.CPU), metric("Memory used", d.Memory), metric("Storage free", d.Storage), metric("Uptime", d.Uptime), metric("CPU temperature", d.Temperature), link("Refresh metrics", "Sample local counters")}
	case "Network":
		return r, []homeCard{item("Wi-Fi", d.Wifi.String()), metric("Signal", d.Signal), item("Ethernet", "Unavailable"), item("IP configuration", "Protected settings"), link("Refresh metrics", "Local status only")}
	case "Audio and display":
		return r, []homeCard{item("Microphone", mic), item("Audio output", d.Audio.String()), item("Camera", camera), item("Display", "Glass active"), item("Capture", choose(m.Phase == "Listening", "Listening", "Idle"))}
	case "Services":
		core := UnknownHealth
		switch m.Management.State {
		case terminal.Connected:
			core = Healthy
		case terminal.Offline:
			core = Disconnected
		case terminal.Revoked:
			core = NeedsAccess
		case terminal.Incompatible:
			core = Unsupported
		case terminal.Disabled, terminal.Unenrolled:
			core = Unconfigured
		case terminal.Reconnecting:
			core = Degraded
		}
		return r, []homeCard{item("EVE Core", core.String()), item("Home Assistant", d.HA.String()), item("Assist", choose(m.Voice, "Ready", "Unavailable")), item("Wake engine", d.Wake.String()), item("Intercom", choose(m.Line.Enabled, "Configured", "Unavailable")), item("Media receivers", choose(m.Media.Enabled, "See Media", "Unavailable")), item("Camera viewer", choose(m.Viewer.Source != nil, "Synthetic only", "Unavailable")), item("Config sync", choose(m.Management.Config.Revision > 0, "Revision stored", "Unknown")), item("Trusted announcements", "Unconfigured")}
	case "Voice stages":
		var list []homeCard
		for i, n := range []string{"Wake detection", "Microphone", "Recognition", "Assistant request", "Response delivery", "Synthesis", "Playback"} {
			list = append(list, item(n, d.Stages[i].String()))
		}
		return r, append(list, link("Voice timing", "Independent milestones"))
	case "Voice timing":
		var list []homeCard
		for i, n := range []string{"Recognition", "Dispatch", "First text", "Synthesis ready", "First audible sound", "Total interaction"} {
			value := "Unavailable"
			if d.Timing[i] > 0 {
				value = fmt.Sprintf("%d ms", d.Timing[i])
			}
			list = append(list, item(n, value))
		}
		return r, list
	case "Event history":
		return r, d.events(m.Admin.Now)
	}
	return "Diagnostics", []homeCard{link("System metrics", choose(d.Stale, "Refresh required", "Local counters")), link("Network", d.Wifi.String()), link("Audio and display", mic), link("Services", "Connectivity and setup"), link("Voice stages", "No audio retained"), link("Event history", fmt.Sprintf("%d recent events", d.Count)), link("Refresh metrics", "Read local status")}
}
