//go:build linux && tsv01_pilot && payload && (eve_synthetic || eve_native) && !eve_glass_primary

package glass

import (
	"image"
	"time"

	"github.com/ygelfand/LANovo/internal/terminal"
)

func (m Model) LayeredDevice(now time.Time) bool {
	return m.KitchenDevice() && !m.Line.busy() && !m.alerting() && m.Nav.Result == "" &&
		m.bannerAt(now).key == 0 && m.bulletinTitle(now) == ""
}

// Device screens consume only public device status and the pending notice count
// used by the shared header. The dock still knows whether local apps are enabled.
func (m Model) DeviceFrame() Model {
	out := Model{
		Page: m.Page, Portrait: m.Portrait, Known: m.Known, Muted: m.Muted, Voice: m.Voice,
		FPS: requestedSettingsFPS(m.FPS), Hardware: m.Hardware.public(), Firmware: m.Firmware,
		Management: terminal.Snapshot{State: publicCoreState(m.Management.State)},
	}
	out.Admin.Enabled = m.Admin.Enabled
	out.Prefs = Preferences{Native: true, Enabled: m.Prefs.Enabled, HA: m.Prefs.HA}
	_, out.Tools.Inbox.count = m.Tools.Inbox.pending("")
	if m.Day != nil {
		out.Day = &deviceDockDay
	}
	if m.Page == "Microphone" {
		out.Firmware = ""
		out.Hardware = DiagnosticHardware{}
		out.Management = terminal.Snapshot{}
		out.Prefs.AllowMic, out.Prefs.SwitchKnown, out.Prefs.SwitchMuted = m.Prefs.AllowMic, m.Prefs.SwitchKnown, m.Prefs.SwitchMuted
		out.Prefs.WakeEnabled, out.Prefs.WakeSensitivity, out.Prefs.Wake = m.Prefs.WakeEnabled, m.Prefs.WakeSensitivity, m.Prefs.Wake
	}
	return out
}

var deviceDockDay Daily

func (s *softScene) microphone(v *View, now time.Time) {
	m, p := s.m, s.m.Prefs
	heading, hero, options := appRegions(m.Portrait)
	s.appHeading(heading, "Microphone", "", "", "")
	privacy, ready := m.microphoneLabels()
	title, detail, tone := "Microphone available", "Voice is ready on this terminal.", softMint
	switch {
	case m.Muted:
		title, tone = "Microphone blocked", softRose
		switch {
		case p.SwitchKnown && p.SwitchMuted:
			detail = "The physical switch blocks audio capture."
		case !p.AllowMic:
			detail = "The software privacy preference blocks audio capture."
		case !m.Known:
			detail = "The microphone could not be confirmed. Audio capture is blocked."
		default:
			detail = "Privacy controls are blocking audio capture."
		}
	case !m.Known || !m.Voice:
		title, detail, tone = "Voice unavailable", choose(m.Known, "Microphone available. The voice service is unavailable.", privacy), softPeach
	}
	s.layer(hero, [3]string{title, detail, ready}, func(v *View) {
		softSolidCard(v, hero, softCanvas)
		cx := hero.Min.X + hero.Dx()/2
		label(v, cx, hero.Max.Y-115, 41, hero.Dx()-50, true, true, softInk, title)
		centeredSoftParagraph(v, rect(hero.Min.X+21, hero.Max.Y-82, hero.Dx()-42, 61), 23, softNav, detail)
	})
	orb := rect(hero.Min.X+(hero.Dx()-310)/2, hero.Min.Y+20, 310, 291)
	s.livingOrb(v, orb, now)
	status := p.Wake
	if !p.WakeEnabled {
		status = "Off"
	} else if m.Muted {
		status = "Blocked by privacy"
	} else if ready != "Ready" {
		status = "Unavailable"
	} else {
		status = fallback(status, "Unavailable")
	}
	sensitivity := [...]string{"Low", "Normal", "High"}[max(0, min(2, p.WakeSensitivity))]
	rows := [][2]string{
		{"Physical switch", choose(p.SwitchKnown, choose(p.SwitchMuted, "Muted", "Open"), "Unknown")},
		{"Software access", choose(p.AllowMic, "Allowed when switch permits", "Blocked")},
		{"Effective privacy", choose(m.Muted, "Capture blocked", choose(m.Known, "Capture permitted", "Unavailable"))},
		{"Voice readiness", ready},
		{"Hey EVE", choose(p.WakeEnabled, "On · "+status, "Off")},
		{"Wake sensitivity", sensitivity},
	}
	s.layer(options, struct {
		state    [6][2]string
		tone     int
		settings bool
	}{[6][2]string(rows), tone, p.Enabled}, func(v *View) {
		softSolidCard(v, options, tone)
		x, y, w := options.Min.X+20, options.Min.Y+19, options.Dx()-45
		label(v, x, y+18, 29, w, true, false, softInk, "Voice & privacy")
		for i, row := range rows {
			yy := y + 56 + i*choose(m.Portrait, 48, 57)
			if i > 0 {
				v.line(x, yy-14, x+w, yy-14, 1, 0xa996b9)
			}
			label(v, x, yy+4, 22, w*46/100, true, false, softInk, row[0])
			softParagraph(v, rect(x+w*48/100, yy-10, w*52/100, 50), 22, softNav, false, row[1])
		}
		if p.Enabled {
			softChip(v, rect(x, options.Max.Y-63, min(238, w), 49), "Privacy settings", "Microphone settings", 21, true)
		}
	})
}

type deviceReading struct {
	title, value, icon string
	tone               int
}

func deviceTone(status string) int {
	switch status {
	case "Connected", "Available", "Ready", "Uncovered":
		return softMint
	case "Blocked by privacy controls", "Covered", "Locally disabled":
		return softRose
	case "Disconnected", "Offline":
		return softPeach
	case "Unknown", "Unknown hardware state", "Unavailable", "Unsupported":
		return softLavender
	default:
		return softSkyBlue
	}
}

func (s *softScene) deviceCards(area image.Rectangle, rows []deviceReading) {
	pitch := area.Dy() / 4
	for i, row := range rows {
		r := rect(area.Min.X, area.Min.Y+i*pitch, area.Dx(), pitch-8)
		s.layer(r, row, func(v *View) {
			softSolidCard(v, r, row.tone)
			x, y := r.Min.X, r.Min.Y
			softArt(v, row.icon, x+43, y+r.Dy()/2-3, 65)
			label(v, x+86, y+26, 25, r.Dx()-111, true, false, softInk, row.title)
			softParagraph(v, rect(x+87, y+47, r.Dx()-111, r.Dy()-53), 19, softNav, false, row.value)
		})
	}
}

func (s *softScene) diagnostics() {
	m := s.m
	heading, left, right := appRegions(m.Portrait)
	if m.Page == "System" {
		s.appHeading(heading, "System", "", choose(m.Admin.Enabled, "Diagnostics", ""), "Diagnostics summary")
		_, cards := m.diagnosticCards()
		core := cards[1].value
		ha := choose(m.Prefs.HA, "Connected", "Offline")
		s.layer(left, [2]string{core, ha}, func(v *View) {
			softStatusCard(v, left, "System", "EVE Core · "+core, "Home Assistant · "+ha, deviceTone(core))
		})
		s.deviceCards(right, []deviceReading{
			{"Firmware & application", fallback(m.Firmware, "Unavailable"), "diagnostics", softSkyBlue},
			{"Protocol", "1", "Settings", softLavender},
		})
		return
	}
	s.appHeading(heading, "Diagnostics", "", "", "")
	_, cards := m.diagnosticCards()
	reading := func(i int, icon string) deviceReading {
		card := cards[i]
		return deviceReading{card.title, card.value, icon, deviceTone(card.value)}
	}
	core := reading(1, "System")
	if core.value == "Offline" {
		core.value = "Disconnected"
	}
	readiness := choose(m.Management.State == terminal.Connected, "Ready", "Unavailable")
	s.deviceCards(left, []deviceReading{
		reading(0, "System"),
		core,
		{"Terminal readiness", readiness, "Home", deviceTone(readiness)},
		reading(3, "Microphone"),
	})
	quality := reading(5, "Settings")
	quality.value += " · " + reading(6, "Settings").value + " requested"
	s.deviceCards(right, []deviceReading{
		reading(2, "Conversation"),
		reading(4, "cameras"),
		quality,
		{"Firmware & application", fallback(m.Firmware, "Unavailable"), "diagnostics", softSkyBlue},
	})
}
