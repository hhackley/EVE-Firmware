package glass

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Preferences is a comparable projection. Never put a PIN, network name,
// credentials, raw HA response or configuration object into a frame.
type Preferences struct {
	VoiceTiming, VoiceStart, VoiceBuffer                 string
	WakeEnabled                                          bool
	WakeSensitivity                                      int
	SwitchKnown, SwitchMuted                             bool
	Native, Speaker, AllowMic                            bool
	Volume                                               int
	Commands, SpeechHelper                               bool
	CameraPresent, CameraKnown, CameraCovered            bool
	Gain, GainMax                                        int
	Night                                                string
	Enabled, Locked, Waiting                             bool
	Board, Sensor, Motion, Automatic                     bool
	Wireless, HA, Allowed                                bool
	Leveling, Denoise, Hours24, Alerts                   bool
	Brightness, Input                                    int
	Language, Zone, Size, Keyboard                       string
	Timeout, Saver, Face, Wake, Model, Weather, Forecast string
	Voices                                               [2]VoiceOptions
}
type VoiceOptions struct {
	Word                               string
	Sensitivity, Listen, Think, Buffer int
	Stream, Screen                     bool
}
type SettingsUI struct {
	Loading       bool
	Pending, Hint string
	Editing       Option
	Draft         int
	Slot          int
}
type Option struct {
	Key, Title, Value, Unit string
	Level, Min, Max, Step   int
	Toggle                  bool
	Choices                 string
}

func (o Option) Valid(n int) bool {
	return o.Step > 0 && n >= o.Min && n <= o.Max && (n-o.Min)%o.Step == 0
}
func (o Option) Display(n int) string {
	if o.Choices != "" {
		v := strings.Split(o.Choices, "|")
		if n >= 0 && n < len(v) {
			return v[n]
		}
		return "Unavailable"
	}
	return strconv.Itoa(n) + o.Unit
}
func row(key, title, value string) Option { return Option{Key: key, Title: title, Value: value} }
func rangeRow(key, title string, n, lo, hi, step int, u string) Option {
	o := Option{Key: key, Title: title, Level: n, Min: lo, Max: hi, Step: step, Unit: u}
	o.Value = o.Display(n)
	return o
}
func flagRow(key, title string, on bool) Option {
	o := rangeRow(key, title, choose(on, 1, 0), 0, 1, 1, "")
	o.Toggle = true
	o.Choices = "Off|On"
	o.Value = o.Display(o.Level)
	return o
}
func pickRow(key, title, value, choices string) Option {
	opts := strings.Split(choices, "|")
	o := rangeRow(key, title, slices.Index(opts, value), 0, len(opts)-1, 1, "")
	o.Choices = choices
	if o.Level < 0 {
		return row("", title, "Unavailable")
	}
	o.Value = value
	return o
}
func (m Model) options() []Option {
	p := m.Prefs
	line := m.Line
	mic := choose(m.Known, choose(m.Muted, "Muted by hardware or privacy", "Available"), "Unknown")
	connected := choose(p.HA, "Connected", "Disconnected")
	allowed := p.HA && p.Allowed
	link := func(ok bool, k, t, v string) Option {
		if !ok {
			return row("", t, "Unavailable")
		}
		return row(k, t, v)
	}
	native := func(k, t string) Option { return row(k, t, "Native editor") }
	level := func(i int, t string) Option {
		if !m.Media.Enabled {
			return row("", t, "Unavailable")
		}
		return rangeRow("level"+strconv.Itoa(i), t, m.Media.Levels[i], 0, 100, 1, "%")
	}
	if p.Native {
		switch m.Nav.route() {
		case "Audio":
			if !p.Speaker {
				return []Option{row("", "Speaker", "Unavailable")}
			}
			return []Option{rangeRow("volume", "Master volume", p.Volume, 0, 100, 1, "%"), row("tone", "Test speaker", "Play a short tone"), row("", "Voice queue / finish", fallback(p.VoiceTiming, "No turn yet")),
				row("", "Voice startup", fallback(p.VoiceStart, "No turn yet")),
				row("", "Queued / free · packet gap", fallback(p.VoiceBuffer, "No turn yet")),
				row("", "Speaker", "Available")}
		case "Privacy":
			sensitivity := rangeRow("wakeSensitivity", "Wake sensitivity", p.WakeSensitivity, 0, 2, 1, "")
			sensitivity.Choices = "Low|Normal|High"
			sensitivity.Value = sensitivity.Display(sensitivity.Level)
			return []Option{
				row("", "Physical switch", choose(p.SwitchKnown, choose(p.SwitchMuted, "Muted", "Open"), "Unknown")),
				row("", "Microphone input", choose(m.Known, "Detected", "Unconfirmed")),
				row("", "Effective privacy", choose(m.Muted, "Muted", "Unmuted")),
				flagRow("allow", "Allow when switch permits", p.AllowMic),
				flagRow("wakeEnabled", "Hey EVE", p.WakeEnabled),
				row("", "Wake status", fallback(p.Wake, "Off")),
				sensitivity,
				row("Assistant", "Assistant availability", assistantAvailability(m)),
			}
		case "Connectivity":
			return []Option{row("", "Wi-Fi", choose(p.Wireless, "Connected", "Disconnected")), row("", "Core management", fallback(string(m.Management.State), "Unavailable"))}
		case "Interface":
			return []Option{
				flagRow("hours", "24-hour clock", p.Hours24),
				flagRow("motion", "Reduced motion", m.Reduced),
				row("Appearance", "Rendering quality", choose(p.Locked, "Locked", "Motion cadence")),
			}
		case "Device status":
			return []Option{
				row("Terminal", "Terminal information", "Firmware, clock and recovery"),
				link(m.Admin.Enabled, "diagnostics", "Diagnostics summary", "Public terminal status"),
				link(m.Admin.Enabled, "admin", "Administration guide", "Updates and recovery guidance"),
				row("More preferences", "More preferences", "Additional settings availability"),
			}
		case "Accessibility":
			return []Option{flagRow("motion", "Reduced motion", m.Reduced)}
		case "More preferences":
			return []Option{row("", "Additional settings", "Unavailable")}
		case "Display":
			light := rangeRow("brightness", "Brightness", p.Brightness, 10, 100, 1, "%")
			if !p.Board {
				light = row("", "Brightness", "Unavailable")
			}
			return []Option{light, row("", "Orientation", choose(m.Portrait, "Portrait", "Landscape")+choose(p.Motion, " / sensor", " / fixed")), pickRow("after", "Idle timeout", p.Timeout, "Core|30s|1m|2m|5m|15m|never"), flagRow("hours", "24-hour clock", p.Hours24)}
		}
	}
	switch m.Nav.route() {
	case "", "More preferences":
		return []Option{
			row("General", "General", "Language and clock"),
			row("Display", "Display", "Light, sleep and rotation"),
			row("Accessibility", "Accessibility", "Motion and readability"),
			row("Voice", "Voice and assistant", "Wake words and replies"),
			row("Audio", "Sound and audio", "Mixer and output"),
			row("Alerts", "Notifications", "Announcements and alarms"),
			row("Home Assistant", "Home Assistant", connected),
			row("Connectivity", "Connectivity", "Wi-Fi and receivers"),
			row("Clock and weather", "Clock and weather", "Time and forecasts"),
			row("Intercom", "Intercom", "Calls and broadcasts"),
			row("Privacy", "Privacy and security", "Microphone and PIN"),
			row("Device", "Device information", "Firmware and recovery"),
		}
	case "General":
		return []Option{
			row("language", "Native language", p.Language),
			row("zone", "Time zone", p.Zone),
			flagRow("hours", "24-hour clock", p.Hours24),
			row("", "Weather units", "From the HA entity"),
		}
	case "Display":
		light := rangeRow("brightness", "Brightness", p.Brightness, 10, 100, 1, "%")
		if p.Automatic {
			light.Title = "Automatic brightness level"
		}
		if !p.Board {
			light = row("", "Brightness", "Unavailable")
		}
		auto := flagRow("auto", "Automatic brightness", p.Automatic)
		if !p.Board || !p.Sensor && !p.Automatic || p.Automatic && p.Brightness < 10 {
			auto = row("", "Automatic brightness", choose(p.Board && p.Automatic, "Raise level first", "Unavailable"))
		}
		return []Option{
			light, auto, pickRow("after", "Idle timeout", p.Timeout, "30s|1m|2m|5m|15m|never"),
			row("Sleep", "Sleep and screensaver", p.Saver),
			row("", "Orientation", choose(m.Portrait, "Portrait", "Landscape")+choose(p.Motion, " / sensor", " / fixed")),
			flagRow("hours", "24-hour clock", p.Hours24),
			pickRow("size", "Native interface size", p.Size, "mini|compact|medium|large|xlarge"),
		}
	case "Sleep":
		return []Option{
			row("idle", "Screensaver and wake", p.Saver),
			row("night", "Night mode", p.Night),
			link(p.Sensor, "presence", "Presence wake", "Sensor options"),
			native("visuals", "Visualizers"),
			native("photos", "Photo preferences"),
			native("saverWeather", "Weather on saver"),
		}
	case "Accessibility":
		return []Option{
			flagRow("motion", "Reduced motion", m.Reduced),
			pickRow("size", "Native interface size", p.Size, "mini|compact|medium|large|xlarge"),
			native("font", "Native font"),
			row("keyboard", "Keyboard size", p.Keyboard),
			native("sounds", "Audio feedback"),
			row("idle", "Wake gesture", p.Wake),
		}
	case "Voice":
		return []Option{
			row("", "Microphone", mic),
			row("Slot 1", "Assistant 1", p.Voices[0].Word),
			row("Slot 2", "Assistant 2", p.Voices[1].Word),
			row("Input", "Input tuning", "Audio and local commands"),
			level(2, "Assistant volume"),
			row("", "EVE intelligence", "Managed by Core"),
		}
	case "Slot 1", "Slot 2":
		w := p.Voices[m.UI.Slot]
		return []Option{
			link(allowed, "word", "Wake word", w.Word),
			rangeRow("threshold", "Wake sensitivity", w.Sensitivity, 50, 99, 1, "%"),
			link(allowed, "pipeline", "Assist pipeline", "Choose in HA"),
			row("Reply", "Reply and timeouts", choose(w.Stream, "Streaming", "Download first")),
			flagRow("wake_screen", "Wake screen", w.Screen),
			native("tone", "Wake tone"),
		}
	case "Reply":
		w := p.Voices[m.UI.Slot]
		return []Option{
			pickRow("delivery", "Reply delivery", choose(w.Stream, "Streaming", "Download first"), "Download first|Streaming"),
			rangeRow("max_listen", "Listening limit", w.Listen, 5, 60, 1, " s"),
			rangeRow("max_think", "Thinking limit", w.Think, 5, 300, 5, " s"),
			rangeRow("buffer", "Reply buffer", w.Buffer, 0, 3000, 50, " ms"),
			row("", "Language and voice", "HA Assist pipeline"),
			row("", "Follow-up", "Disabled by privacy policy"),
		}
	case "Input":
		if !p.Board {
			return []Option{
				row("", "Microphone tuning", "Unavailable"),
			}
		}
		gain := rangeRow("gain", "Input gain", p.Gain, 0, p.GainMax, 1, " dB")
		if p.GainMax <= 0 {
			gain = row("", "Input gain", "Unavailable")
		}
		return []Option{
			gain,
			flagRow("leveling", "Automatic leveling", p.Leveling),
			flagRow("denoise", "Noise reduction", p.Denoise),
			rangeRow("sensitivity", "Input sensitivity", p.Input, 4, 20, 1, ""),
			row("", "Microphone switch", mic),
			link(p.SpeechHelper, "commands", "Local voice commands", state(p.Commands)),
		}
	case "Audio":
		return []Option{
			level(0, "Master volume"),
			level(1, "Media volume"),
			level(2, "Assistant volume"),
			level(3, "Alerts and alarms"),
			level(4, "Feedback volume"),
			row("Outputs", "Output and playback", "Mixer and receivers"),
		}
	case "Outputs":
		return []Option{
			link(m.Media.Board, "Mixer", "Mixer and EQ", "Native mixer"),
			link(m.Media.Board, "Output", "Bluetooth output", "Select a speaker"),
			native("mediaPrefs", "Media preferences"),
			row("Receivers", "Receiver settings", "AirPlay, Cast and more"),
			native("sounds", "Sound feedback"),
			link(m.Day != nil, "announce", "Announcement volume", fmt.Sprint(m.Bulletins.Policy.Volume, "%")),
		}
	case "Alerts":
		return []Option{
			link(m.Day != nil, "announce", "Announcements", m.Bulletins.Health),
			link(m.Day != nil, "notices", "Notification history", "Open drawer"),
			native("sounds", "Notification sounds"),
			native("alarms", "Alarm names and sounds"),
			row("", "Dawn light", "In alarm editor"),
			row("", "Weather feed", m.Bulletins.Health),
		}
	case "Home Assistant":
		return []Option{
			row("", "HA connection", connected),
			row("", "Service access", choose(allowed, "Allowed", "Unavailable")),
			link(allowed, "pipeline", "Assist pipeline", "Assistant 1"),
			link(allowed, "entity", "Weather entity", p.Weather),
			link(allowed, "forecast", "Forecast entity", p.Forecast),
			native("mediaPrefs", "Playback preferences"),
		}
	case "Connectivity":
		return []Option{
			row("wifi", "Wi-Fi", choose(p.Wireless, "Connected", "Disconnected")),
			row("network", "Network and DHCP", "Native settings"),
			row("Receivers", "Receivers", "Bluetooth, AirPlay and Cast"),
		}
	case "Receivers":
		b := m.Media
		return []Option{
			link(b.Board && b.Helper, "AirPlay", "AirPlay", b.Air),
			link(b.Board, "Bluetooth", "Bluetooth input", b.Blue),
			link(b.Board, "Output", "Bluetooth output", "Scan and pair"),
			link(b.Board, "Services", "Cast", b.Cast),
			link(b.Board, "Services", "Sendspin", state(b.Sync)),
			link(b.Board, "DIAL", "DIAL", "Service preferences"),
		}
	case "Clock and weather":
		return []Option{
			row("zone", "Time zone", p.Zone),
			native("date", "Date and time"),
			row("face", "Clock face", p.Face),
			native("weather", "Weather display"),
			link(allowed, "entity", "Weather entity", p.Weather),
			flagRow("warnings", "Native visual alerts", p.Alerts),
		}
	case "Intercom":
		if !line.Enabled {
			return []Option{
				row("", "Calls", "Unavailable"),
			}
		}
		return []Option{
			flagRow("incoming", "Incoming calls", line.Incoming),
			row("calls", "Auto-answer and audience", state(line.Auto)),
			flagRow("broadcasts", "Receive broadcasts", line.Broadcasts),
			flagRow("pause", "Pause wake during calls", line.PauseWake),
			native("calls", "Call tones and video"),
			level(2, "Call and assistant volume"),
		}
	case "Privacy":
		return []Option{
			row("", "Microphone", mic),
			row("pin", "Settings PIN", choose(p.Locked, "Protected", "Not set")),
			row("", "Camera shutter", cameraPrivacy(p)),
			row("", "Assistant availability", assistantAvailability(m)),
			row("", "Assistant follow-up", "Disabled"),
		}
	case "Assistant":
		return []Option{
			row("", "Voice assistant", assistantAvailability(m)),
			row("", "Microphone", mic),
			row("", "Home Assistant connection", connected),
		}
	case "Terminal", "Device":
		guide := choose(m.Nav.route() == "Terminal", "recovery-guide", "enroll")
		return []Option{
			row("", "Model", p.Model),
			row("", "Firmware", fallback(m.Firmware, "Unavailable")),
			row("", "Core management", fallback(string(m.Management.State), "Offline")),
			row(guide, "Recovery guidance", "Public instructions"),
			row("", "Clock language", fallback(m.Management.Config.Locale, "Unavailable")),
			row("", "Time zone", fallback(p.Zone, fallback(m.Management.Config.Zone, "Unavailable"))),
			row("", "Voice indicator", fallback(m.Management.Config.Indicator, "Unavailable")),
		}
	}
	return nil
}

// SettingRequest re-resolves the compiled row at activation and again inside
// the native gate callback. The renderer never issues a storage key directly.
func (m Model) SettingRequest() (Option, bool) {
	if m.Page != "Settings" || !m.Prefs.Enabled || m.Prefs.Waiting || m.Line.busy() || m.Nav.Result != "" || m.alerting() || m.UI.Pending == "" || m.UI.Slot < 0 || m.UI.Slot > 1 {
		return Option{}, false
	}
	for _, o := range m.options() {
		if o.Key == m.UI.Pending {
			if m.UI.Editing.Key != "" && m.UI.Editing.Key != o.Key {
				return Option{}, false
			}
			if o.Step != 0 && (o != m.UI.Editing || !o.Valid(m.UI.Draft) || m.UI.Draft == o.Level) {
				return Option{}, false
			}
			return o, true
		}
	}
	return Option{}, false
}
func (m *Model) FinishSetting(message string) {
	slot := m.UI.Slot
	m.UI = SettingsUI{Slot: slot, Hint: message}
}
func (m *Model) AuthorizedSetting() (Option, bool) {
	o, ok := m.SettingRequest()
	if !ok {
		m.FinishSetting("Setting changed. Open it again.")
		return Option{}, false
	}
	if m.Nav.Depth == 0 || m.Nav.route() == "More preferences" || slices.Contains([]string{"Sleep", "Input", "Slot 1", "Slot 2", "Reply", "Outputs", "Receivers"}, o.Key) {
		if o.Key == "Slot 2" {
			m.UI.Slot = 1
		} else if o.Key != "Reply" {
			m.UI.Slot = 0
		}
		m.Nav.push(o.Key)
		m.FinishSetting("")
		return Option{}, false
	}
	switch o.Key {
	case "enroll":
		m.Page = "Enrollment"
		m.Nav = Navigation{}
	case "announce", "notices":
		m.showDay("Notifications")
		if o.Key == "announce" {
			m.Nav.push("Announcements")
		}
	default:
		return o, true
	}
	m.FinishSetting("")
	return Option{}, false
}
func (m *Model) prefAction(a string) string {
	u := &m.UI
	if a == "Home" || a == "Apps" {
		m.Nav = Navigation{}
		m.UI = SettingsUI{}
		m.Page = choose(a == "Home", "", a)
		return ""
	}
	if a == "Back" || a == "Cancel" {
		if a == "Cancel" && u.Pending == "" && u.Editing.Key == "" && !u.Loading {
			return ""
		}
		if u.Pending == "" && u.Editing.Key == "" && !u.Loading {
			if m.Nav.Depth == 0 {
				m.Page = m.SettingsReturn
			} else {
				m.Nav.pop()
			}
		}
		m.FinishSetting("")
		return ""
	}
	if u.Loading {
		return ""
	}
	if u.Pending != "" {
		if a == "Continue" && !m.Prefs.Waiting {
			return "protected-setting"
		}
		return ""
	}
	if o := u.Editing; o.Key != "" {
		switch a {
		case "Less":
			u.Draft = max(o.Min, u.Draft-o.Step)
		case "More":
			u.Draft = min(o.Max, u.Draft+o.Step)
		case "Apply":
			if !o.Valid(u.Draft) {
				u.Hint = "Invalid value"
				return ""
			}
			if o.Level != u.Draft {
				u.Pending = o.Key
				return "protected-setting"
			}
		default:
			if s, ok := strings.CutPrefix(a, "value/"); ok {
				n, err := strconv.Atoi(s)
				if err == nil && o.Valid(n) {
					u.Draft = n
				} else {
					u.Hint = "Invalid value"
				}
			}
		}
		return ""
	}
	if route, ok := strings.CutPrefix(a, "category/"); ok {
		_, found := findSettingsCategory(route)
		if found || m.Prefs.Native && (route == "Interface" || route == "Device status") {
			if route == "admin" || route == "diagnostics" {
				if m.Admin.Enabled {
					m.openSettingsOperation(route)
				}
			} else if m.Nav.route() != route {
				m.Nav = Navigation{}
				m.Nav.push(route)
				m.FinishSetting("")
			}
		}
		return ""
	}
	if m.Nav.route() == "Appearance" {
		for _, profile := range settingsProfiles {
			if a == profile.action && profile.fps != requestedSettingsFPS(m.FPS) {
				m.FPS = profile.fps
				m.FinishSetting("Updated for this session")
			}
		}
		return ""
	}
	for _, o := range m.options() {
		if o.Key == "" || a != "pref/"+o.Key {
			continue
		}
		u.Hint = ""
		if m.Prefs.Native {
			switch o.Key {
			case "Appearance", "Terminal", "Assistant", "More preferences":
				m.Nav.push(o.Key)
				m.FinishSetting("")
				return ""
			case "diagnostics", "admin":
				m.openSettingsOperation(o.Key)
				return ""
			}
		}
		if o.Key == "recovery-guide" {
			m.Page = "Recovery"
			return ""
		}
		if o.Step > 0 {
			u.Editing = o
			u.Draft = o.Min + ((max(o.Min, min(o.Max, o.Level))-o.Min)/o.Step)*o.Step
			if o.Toggle {
				u.Draft = 1 - o.Level
			}
			return ""
		}
		u.Pending = o.Key
		if m.Prefs.Locked && m.Nav.Depth == 0 {
			return ""
		}
		return "protected-setting"
	}
	return ""
}

func (m *Model) openSettingsOperation(route string) {
	m.Page, m.Nav, m.UI = "Apps", Navigation{}, SettingsUI{}
	m.applicationAction(route)
	m.OperationsReturn = "Settings"
}
func (m Model) VoicePanel() bool {
	return m.Page == "Settings" && m.Nav.Depth > 0 && m.Nav.Stack[0] == "Voice"
}
