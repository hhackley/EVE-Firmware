package glass

import (
	"slices"
	"strconv"
	"strings"
)

// Navigation stays on the GUI thread. A system event suspends, rather than
// replaces, the underlying route. Only compiled applications can own taps.
type Navigation struct {
	Audience                uint32
	Stack                   [8]string
	Offsets                 [8]int
	Depth                   int
	Sheet, Selected, Result string
	MusicRemainder          int
	Offset                  int
}

func (n *Navigation) push(route string) {
	if n.Depth < len(n.Stack) {
		n.Offsets[n.Depth] = n.Offset
		n.Stack[n.Depth] = route
		n.Depth++
		n.MusicRemainder = 0
		n.Offset = 0
	}
}
func (n *Navigation) route() string {
	if n.Depth > 0 {
		return n.Stack[n.Depth-1]
	}
	return ""
}
func (n *Navigation) pop() {
	if n.Depth > 0 {
		n.MusicRemainder = 0
		n.Depth--
		n.Stack[n.Depth] = ""
		n.Offset = n.Offsets[n.Depth]
	}
}

type application struct {
	id, title string
	available func(Model) bool
	draw      func(*View, Model)
	apply     func(*Model, string) string
}

var applications = []application{
	{"memory", "Memory", nativeAvailable, (*View).everydayApp, (*Model).memoryAction},
	{"browser", "Reader", func(m Model) bool { return m.Prefs.Native }, (*View).everydayApp, (*Model).everydayAction},
	{"litter", "Litter-Robot", alwaysAvailable, (*View).litterApp, (*Model).litterAction},
	{"calendar", "Agenda", alwaysAvailable, (*View).everydayApp, (*Model).everydayAction},
	{"calendar-view", "Calendar", nativeAvailable, (*View).everydayApp, (*Model).everydayAction},
	{"reminders", "Reminders", nativeAvailable, (*View).everydayApp, (*Model).everydayAction},
	{"recipes", "Recipes", alwaysAvailable, (*View).everydayApp, (*Model).everydayAction},
	{"everyday", "Everyday apps", adminEnabled, (*View).household, (*Model).utilityAction},
	{"diagnostics", "Diagnostics", adminEnabled, (*View).household, (*Model).adminAction},
	{"admin", "Administration", adminEnabled, (*View).household, (*Model).adminAction},
	{"cameras", "Cameras", func(m Model) bool { return m.Viewer.Enabled }, (*View).household, (*Model).cameraAction},
	{"house", "Smart home", func(m Model) bool { return m.Prefs.Native || houseEnabled(m) }, (*View).household, (*Model).houseAction},
	{"media", "Music", func(m Model) bool { return m.Prefs.Native || m.Media.Enabled }, (*View).media, (*Model).mediaAction},

	{"intercom", "Intercom", func(m Model) bool { return m.Prefs.Native || m.Line.Enabled }, (*View).intercom, (*Model).intercomAction},
	{"weather", "Weather", dayEnabled, (*View).daily, (*Model).dailyAction},
	{"clock", "Clock", dayEnabled, (*View).daily, (*Model).dailyAction},
	{"timers", "Timers", dayEnabled, (*View).daily, (*Model).dailyAction},
	{"alarms", "Alarms", dayEnabled, (*View).daily, (*Model).dailyAction},
}

func (m Model) SoftformApp() bool {
	return m.Prefs.Native && (m.Page == "Conversation" || m.Page == "Settings" && m.Prefs.Enabled)
}

func (m Model) KitchenHouse() bool { return m.Prefs.Native && m.Page == "house" }

func (m Model) KitchenPetsWeather() bool {
	return m.Prefs.Native && (m.Page == "litter" || m.Page == "weather" && m.Day != nil)
}

func (m Model) KitchenContent() bool {
	return m.Prefs.Native && (m.Page == "browser" || m.Page == "recipes")
}

func (m Model) KitchenDevice() bool {
	return m.Prefs.Native && (m.Page == "Microphone" || m.Page == "System" || m.Page == "diagnostics" && m.Admin.Enabled)
}

func (m Model) SameDeviceNavigation(old Model, action string) bool {
	if !old.KitchenDevice() || !m.KitchenDevice() || m.Page != old.Page || m.Portrait != old.Portrait ||
		m.Nav.Result != "" || m.Line.busy() || m.alerting() {
		return false
	}
	switch action {
	case "System", "Conversation", "Notifications", "Microphone", "Settings", "Home", "Apps", "Back",
		"Microphone settings", "Diagnostics summary":
		return true
	}
	return strings.HasPrefix(action, "soft/open/")
}

func (m Model) KitchenSecondary() bool {
	return m.Prefs.Native && (m.KitchenReminders() || m.KitchenMemory() || m.Page == "Recovery" || m.Page == "Enrollment" ||
		m.Page == "admin" && m.Admin.Enabled || m.Day != nil && m.Page == "Notifications" &&
		(m.Nav.route() == "" || m.Nav.route() == "Details"))
}

func (m Model) KitchenTime() bool {
	return m.Prefs.Native && m.Day != nil && timePage(m.Page)
}

func (m Model) KitchenCommunication() bool {
	return m.Prefs.Native && (m.Page == "cameras" || m.Page == "intercom" && !m.Line.Enabled)
}

func (m Model) KitchenCalendar() bool {
	return m.Prefs.Native && (m.Page == "calendar" || m.Page == "calendar-view") &&
		(m.Nav.Depth == 0 || m.Nav.Stack[0] != "Tasks")
}

func (m *Model) applicationAction(a string) (string, bool) {
	if m.Line.busy() || m.Nav.Result != "" {
		return m.intercomAction(a), true
	}
	if m.Day != nil {
		if m.alerting() {
			return m.dailyAction(a), true
		}
		if a == "Announcements" {
			m.showDay("Notifications")
			m.Nav.push(a)
			return "", true
		}
		if a == "Notifications" || m.Page == "" && dailyPage(a) {
			m.showDay(a)
			return "", true
		}
		if dailyPage(m.Page) && !((m.KitchenPetsWeather() || m.KitchenTime() || m.KitchenSecondary()) && m.Nav.Sheet == "" &&
			(strings.HasPrefix(a, "soft/open/") || a == "System" || a == "Settings" || a == "Conversation" || a == "Microphone")) {
			return m.dailyAction(a), true
		}
	}
	if m.Prefs.Native && (m.Page == "" || m.Page == "Apps" || m.SoftformApp() || m.KitchenMusic() || m.KitchenHouse() || m.KitchenContent() || m.KitchenPetsWeather() || m.KitchenCalendar() || m.KitchenCommunication() || m.KitchenTime() || m.KitchenDevice() || m.KitchenSecondary()) {
		if id, ok := strings.CutPrefix(a, "soft/open/"); ok {
			for _, t := range m.tiles() {
				if t.id == id && t.enabled {
					if m.KitchenMusic() && id == "media" {
						return m.musicAction("shelf/0")
					}
					if m.KitchenHouse() && id == "house" {
						return m.houseAction("Overview"), true
					}
					if m.SoftformApp() || m.KitchenMusic() || m.KitchenHouse() || m.KitchenContent() || m.KitchenPetsWeather() || m.KitchenCalendar() || m.KitchenCommunication() || m.KitchenTime() || m.KitchenDevice() || m.KitchenSecondary() {
						m.Nav, m.UI = Navigation{}, SettingsUI{}
					}
					m.Page = "Apps"
					return m.Apply(id), true
				}
			}
			return "", true
		}
		if f, ok := strings.CutPrefix(a, "soft/filter/"); ok && m.Page == "Apps" {
			i, err := strconv.Atoi(f)
			if err == nil && i >= 0 && i < 4 {
				m.AppCategory = i
				m.Launcher = 0
			}
			return "", true
		}
	}
	if m.KitchenMusic() || m.KitchenHouse() || m.KitchenContent() || m.KitchenPetsWeather() || m.KitchenCalendar() || m.KitchenCommunication() || m.KitchenTime() || m.KitchenDevice() || m.KitchenSecondary() {
		switch a {
		case "Conversation", "System", "Microphone":
			m.Page, m.Nav = a, Navigation{}
			return "", true
		}
	}

	if m.KitchenDevice() && a == "Diagnostics summary" && m.Page == "System" && m.Admin.Enabled {
		m.Page, m.OperationsReturn = "diagnostics", "System"
		m.Nav = Navigation{}
		return "", true
	}
	if m.Prefs.Enabled {
		if a == "Microphone settings" && m.Prefs.Native && m.Page == "Microphone" {
			m.Page, m.SettingsReturn = "Settings", "Microphone"
			m.Nav, m.UI = Navigation{}, SettingsUI{}
			m.Nav.push("Privacy")
			return "", true
		}
		if m.Page == "Settings" {
			if m.SoftformApp() {
				switch a {
				case "Conversation", "System", "Microphone":
					m.Page, m.Nav, m.UI = a, Navigation{}, SettingsUI{}
					return "", true
				}
			}
			return m.prefAction(a), true
		}
		if a == "Settings" && (m.Page == "" || m.Page == "Apps" || m.Page == "System" || m.Page == "Conversation" || m.Page == "Enrollment" || m.Page == "Recovery" || m.Page == "Microphone" || m.KitchenMusic() || m.KitchenHouse() || m.KitchenContent() || m.KitchenPetsWeather() || m.KitchenCalendar() || m.KitchenCommunication() || m.KitchenTime() || m.KitchenDevice() || m.KitchenSecondary()) {
			m.SettingsReturn = m.Page
			m.Page = "Settings"
			m.Nav = Navigation{}
			m.UI = SettingsUI{}
			return "", true
		}
	}
	if m.Page == "Apps" {
		if houseEnabled(*m) && (a == "lights" || a == "climate") {
			m.Nav = Navigation{}
			m.Page = "house"
			m.Nav.push(choose(a == "lights", "Lighting", "Climate"))
			return "", true
		}
		if m.Media.Provider(a) >= 0 {
			return "stream/" + a, true
		}
		switch a {
		case "Back":
			if m.Prefs.Native {
				m.Page, m.Nav = "", Navigation{}
				return "", true
			}
		case "More apps":
			total := len(m.tiles())
			m.Launcher = launcherPage(launcherPage(m.Launcher, total)+1, total)
			return "", true
		case "Earlier apps":
			m.Launcher = max(0, launcherPage(m.Launcher, len(m.tiles()))-1)
			return "", true
		}
	}
	if a == "litter" && m.Page == "Apps" && !m.Prefs.Native && !m.Demo.Enabled {
		if _, ok := m.House.Catalog.LitterCount(); !ok {
			return "", true
		}
	}
	if a == "litter" && (m.Page == "Apps" || m.Demo.Enabled && (m.Page == "" || m.Page == "Notifications")) {
		m.Demo.back = m.Page
		m.Page = a
		m.Nav = Navigation{}
		return "", true
	}
	for _, app := range applications {
		if (m.Page == "Apps" || m.Page == "" && slices.Contains(favoritesApps, a)) && a == app.id && app.available(*m) {
			m.OperationsReturn = ""
			if dailyPage(a) {
				m.showDay(a)
			} else {
				m.Page = a
				m.Nav = Navigation{}
			}
			return "", true
		}
		if m.Page == app.id {
			if a == "Home" || a == "Apps" || a == "Back" && (m.Nav.Depth == 0 || m.Page == "reminders" && m.Nav.route() == "Tasks") && m.Nav.Sheet == "" {
				m.Nav = Navigation{}
				m.Page = "Apps"
				if a == "Home" {
					m.Page = ""
				} else if a == "Back" && app.id == "litter" {
					m.Page = m.Demo.back
				} else if a == "Back" && m.OperationsReturn != "" && (app.id == "admin" || app.id == "diagnostics") {
					m.Page, m.OperationsReturn = m.OperationsReturn, ""
				}
				return "", true
			}
			if app.available(*m) {
				return app.apply(m, a), true
			}
			return "", true
		}
	}
	return "", false
}

type Room struct {
	ID, Name                             string
	Available, Video, Broadcast, Allowed bool
}
type Line struct {
	Restricted, Timed                                                                        bool
	Epoch                                                                                    int64
	Enabled, Loading, Camera, Incoming, Auto, SelectedOnly, AutoVideo, PauseWake, Broadcasts bool
	Rooms                                                                                    [32]Room
	Count, Volume, Seconds                                                                   int
	ID, Name, State, Notice                                                                  string
	Video, CameraOff, Muted, RemoteMuted, RemoteOff, Reconnecting                            bool
}

func (l Line) busy() bool { return l.State != "" }
func (l Line) Room(id string) Room {
	for _, r := range l.Rooms[:l.Count] {
		if r.ID == id {
			return r
		}
	}
	return Room{}
}
func (m *Model) Observe(l Line) {
	if (m.Nav.Sheet == "Record" || m.Nav.Audience != 0 || m.Nav.route() == "Recipient") && (l.Rooms != m.Line.Rooms || l.Count != m.Line.Count) {
		m.Nav.Audience = 0
		m.Nav.Selected = ""
		if m.Nav.route() == "Recipient" {
			m.Nav.pop()
		}
		m.Nav.Sheet = ""
		m.Nav.Result = "Rooms changed. Please retry"
	}
	if l.busy() {
		m.Nav.Result = ""
		m.Nav.Sheet = ""
	} else if m.Line.busy() {
		m.Nav.Result = "Call ended"
		if m.Line.State == "calling" {
			m.Nav.Result = "Call did not connect"
		}
		if m.Line.ID == "" && l.Notice != "" {
			m.Nav.Result = l.Notice
		}
	}
	m.Line = l
}
func (m *Model) intercomAction(a string) string {
	if m.Prefs.Native && !m.Line.Enabled {
		return m.houseAppAction(a)
	}
	n := &m.Nav
	if n.Result != "" {
		if a == "Done" {
			n.Result = ""
		}
		return ""
	}
	if m.Line.busy() {
		switch a {
		case "Answer audio", "Answer video", "End", "Mute", "Camera", "Louder", "Quieter", "Send", "Discard":
			return a
		}
		return ""
	}
	if n.Sheet == "Devices" {
		n.Sheet = ""
		if a == "Sync" || a == "Trust" {
			return a
		}
		return ""
	}
	if n.Sheet != "" {
		if a == "Confirm" {
			effect := n.Sheet
			n.Sheet = ""
			return effect
		}
		if a == "Back" {
			n.Sheet = ""
		}
		return ""
	}
	switch a {
	case "Back":
		n.Audience = 0
		n.pop()
	case "Multiple":
		if n.route() == "Broadcast" {
			n.push(a)
			n.Selected = ""
			n.Audience = 0
		}
	case "Review":
		if n.route() == "Multiple" && n.Audience != 0 {
			n.Sheet = "Record"
		}
	case "Rooms", "Broadcast", "Call settings", "Auto-answer", "Allowed rooms":
		n.push(a)
	case "More":
		if n.Offset+4 < m.Line.Count {
			n.Offset += 4
		}
	case "Earlier":
		n.Offset = max(0, n.Offset-4)
	case "Audio call", "Video call", "Advanced", "Sync":
		return a
	case "Devices", "Incoming", "Automatic", "Audience", "Wake", "Receive", "Auto camera":
		n.Sheet = a
	default:
		for i, r := range m.Line.Rooms[:m.Line.Count] {
			if a == roomActions[i] {
				if n.route() == "Multiple" {
					if r.Available && r.Broadcast && r.ID != "" {
						n.Audience ^= 1 << i
					}
					break
				}
				n.Selected = r.ID
				switch n.route() {
				case "Broadcast":
					if r.ID != "" && r.Broadcast && r.Available {
						n.Sheet = "Record"
					}
				case "Allowed rooms":
					if r.Available {
						n.Sheet = "Permission"
					}
				default:
					n.push("Recipient")
				}
				break
			}
		}
		if a == "All rooms" && n.route() == "Broadcast" {
			n.Audience = 0
			for i, r := range m.Line.Rooms[:m.Line.Count] {
				if r.ID != "" && r.Available && r.Broadcast {
					n.Audience |= 1 << i
				}
			}
			n.Selected = ""
			if n.Audience != 0 {
				n.Sheet = "Record"
			}
		}
	}
	return ""
}

type tile struct {
	id, name, status string
	enabled          bool
}

func (m Model) tiles() []tile {
	items := make([]tile, 0, 28)
	if m.Prefs.Enabled {
		items = append(items, tile{"Settings", "Settings", "Device", true})
	}
	for _, a := range applications {
		if a.id != "litter" && a.available(m) {
			status := "Available"
			if m.Prefs.Native && a.id == "everyday" {
				items = append(items, tile{a.id, a.title, "Unavailable", false})
				continue
			}
			if a.id == "admin" {
				status = choose(m.Prefs.Native, "Operator guide", "LANovo only")
			}
			if a.id == "house" || a.id == "cameras" || a.id == "everyday" {
				status = choose(m.Prefs.Native, "Home Assistant", "Simulation")
			}
			if m.Prefs.Native && a.id == "house" && !houseEnabled(m) {
				status = "Unavailable"
			}
			if everydayPage(a.id) && m.everyday == nil && !m.Prefs.Native {
				status = "Unavailable"
			}
			if a.id == "weather" {
				status = m.Day.Weather.Temperature
				if status == "" {
					status = m.Day.Weather.State
				}
			}
			if a.id == "timers" && !m.Day.Connected {
				status = "Offline"
			}
			items = append(items, tile{a.id, a.title, status, true})
		}
	}
	for i, p := range providers {
		if m.Media.Enabled && m.Media.Providers[i] {
			items = append(items, tile{"Open " + p, p, "Native app", true})
		}
	}
	for _, a := range registry {
		if a.id == "music" && (m.Prefs.Native || m.Media.Enabled) || a.id == "reminders" && m.Prefs.Native {
			continue
		}
		if m.Day != nil && a.id == "weather" {
			continue
		}
		if a.id == "litter" {
			_, available := m.House.Catalog.LitterCount()
			status := "Unavailable"
			if available {
				status = choose(m.Prefs.Native, "Home Assistant", "Simulation")
			} else if m.Demo.Enabled {
				status = choose(m.Demo.Stale, "Stale", "Demo")
			}
			items = append(items, tile{a.id, a.name, status, available || m.Demo.Enabled || m.Prefs.Native})
			continue
		}
		enabled := a.demo && m.Demo.Enabled
		if houseEnabled(m) && (a.id == "lights" || a.id == "climate") {
			items = append(items, tile{a.id, a.name, choose(m.Prefs.Native, "Home Assistant", "Simulation"), true})
			continue
		}
		status := "Unavailable"
		if enabled {
			status = choose(m.Demo.Stale, "Stale", "Demo")
		}
		items = append(items, tile{a.id, a.name, status, enabled})
	}
	// Stable groups keep configured favorites first and disabled entries last.
	group := func(t tile) int {
		if t.quiet() {
			return 4
		}
		switch t.id {
		case "Settings", "admin", "diagnostics":
			return 3
		case "house", "lights", "climate", "litter", "laundry", "delivery":
			return 1
		case "media", "weather", "intercom", "cameras":
			return 0
		}
		return 2
	}
	slices.SortStableFunc(items, func(a, b tile) int { return group(a) - group(b) })
	for _, id := range m.House.Apps {
		if id == "" {
			continue
		}
		for i, a := range items {
			if a.id == id && !a.quiet() {
				copy(items[1:i+1], items[:i])
				items[0] = a
				break
			}
		}
	}
	return items
}

func alwaysAvailable(Model) bool { return true }

func nativeAvailable(m Model) bool { return m.Prefs.Native }

func dayEnabled(m Model) bool { return m.Day != nil }

// A refresh can replace display data during a press. Navigation remains
// valid while the displayed route, confirmation and takeover still match.
func (m Model) SameNavigationTarget(old Model, action string) bool {
	switch action {
	case "Home", "Back", "Apps":
		return m.Portrait == old.Portrait && m.Page == old.Page && m.Nav == old.Nav &&
			!m.alerting() && !old.alerting() && !m.Line.busy() && !old.Line.busy() &&
			m.UI.Editing.Key == old.UI.Editing.Key && m.UI.Pending == old.UI.Pending && m.UI.Loading == old.UI.Loading &&
			m.Viewer.Full == old.Viewer.Full
	}
	return false
}
