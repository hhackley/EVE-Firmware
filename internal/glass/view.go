package glass

import (
	"fmt"
	"image"
	"sync"
	"time"
	_ "time/tzdata"

	"github.com/ygelfand/LANovo/internal/terminal"
)

type Model struct {
	Admin                        Administration
	Viewer                       Viewer
	House                        Household
	Prefs                        Preferences
	UI                           SettingsUI
	Bulletins                    Bulletin
	Media                        Playback
	Day                          *Daily
	Tools                        Tools
	Launcher                     int
	Nav                          Navigation
	Line                         Line
	Portrait                     bool
	Demo                         Demo
	FPS                          int
	success                      time.Time
	Management                   terminal.Snapshot
	Voice, Muted, Known, Reduced bool
	Page, Phase, Firmware        string
	Generation                   uint64
}

func (m *Model) Cancel() { m.Generation++; m.Phase = ""; m.success = time.Time{} }
func (m *Model) Connect(voice, muted, known bool) {
	if !voice || muted || !known {
		if m.Phase != "" || !m.success.IsZero() || m.Voice && m.Known && !m.Muted {
			m.Cancel()
		}
	}
	m.Voice, m.Muted, m.Known = voice, muted, known
}
func (m *Model) Event(id uint64, phase string) {
	if id != m.Generation || !m.Voice || !m.Known || m.Muted {
		return
	}
	switch phase {
	case "Listening":
		if m.Phase == "" {
			m.success = time.Time{}
			m.Phase = phase
		}
	case "Thinking", "Replying", "Speaking", "Confirm on a private device":
		if m.Phase != "" {
			m.Phase = phase
		}
	case "Error":
		m.Cancel()
		m.Phase = phase
	case "":
		m.Cancel()
	}
}
func (m Model) Status() string {
	switch {
	case m.Muted:
		return "Microphone muted"
	case !m.Known:
		return "Voice unavailable"
	case !m.Voice:
		return "Offline"
	case m.Phase == "Error":
		return "Please try again"
	case m.Phase != "":
		return m.Phase
	case m.Management.State == terminal.Unenrolled:
		return "Welcome to EVE"
	}
	return "Ready when you are"
}
func (m Model) Frame(t time.Time) int {
	if m.successAt(t) {
		if m.Reduced {
			return 1
		}
		return 1 + int(t.Sub(m.success)/time.Millisecond)*m.rate()/1000
	}
	if m.FrameActive() {
		rate := m.rate()
		return int(((t.UnixMilli()%3000 + 3000) % 3000) * int64(rate) / 1000)
	}
	return 0
}

type target struct {
	image.Rectangle
	action string
}
type View struct {
	canvas
	targets  []target
	previous Model
	lastDraw time.Time
}

func (v *View) hit(x, y, w, h int, a string) {
	v.targets = append(v.targets, target{image.Rect(x, y, x+w, y+h), a})
}
func (v *View) Tap(x, y int) string {
	for _, t := range v.targets {
		if image.Pt(x, y).In(t.Rectangle) {
			return t.action
		}
	}
	return ""
}
func (m *Model) Apply(a string) string {
	defer func() {
		if m.Page != "admin" {
			m.Admin.Demo = LocalStatus
		}
		if m.Page != "admin" || (m.Nav.route() != "Maintenance" && !(m.Admin.Task == NativeAbout && m.Nav.Depth == 0)) {
			if m.Admin.Task != NoTask || m.Admin.Result != "" {
				m.clearTask("")
			}
		}
	}()
	defer func() {
		if m.Page != "cameras" {
			m.StopVideo()
		}
	}()
	if effect, ok := m.applicationAction(a); ok {
		return effect
	}
	if m.navigate(a) {
		return ""
	}
	switch a {
	case "Home":
		m.Page = ""
	case "Conversation", "Settings", "System", "Enrollment", "Microphone", "Recovery":
		m.Page = a
	case "Motion":
		m.Reduced = !m.Reduced
	case "Device settings":
		return a
	case "Cancel voice":
		if m.Phase != "" {
			m.Cancel()
			return "Stop"
		}
	case "Talk":
		if m.Page != "" && m.Page != "Conversation" {
			return ""
		}
		if m.Known && m.Voice && !m.Muted {
			if m.Phase == "Error" {
				m.Cancel()
				return "Talk"
			}
			if m.Phase != "" {
				m.Cancel()
				return "Stop"
			}
			return a
		}
	}
	return ""
}
func (c canvas) icon(x, y, n int, kind string) {
	l := func(a, b, d, e int) { c.line(x+a, y+b, x+d, y+e, 3, n) }
	switch kind {
	case "Apps":
		for i := range 4 {
			c.box(x-15+i%2*17, y-15+i/2*17, 13, 13, 4, n, 1, false)
		}
	case "Home":
		l(-16, -1, 0, -15)
		l(0, -15, 16, -1)
		l(-12, -4, -12, 13)
		l(12, -4, 12, 13)
		l(-12, 13, -4, 13)
		l(12, 13, 4, 13)
		l(-4, 13, -4, 3)
		l(4, 13, 4, 3)
		l(-4, 3, 4, 3)
	case "Conversation":
		l(-15, -13, 15, -13)
		l(-15, -13, -15, 9)
		l(15, -13, 15, 9)
		l(15, 9, -2, 9)
		l(-2, 9, -10, 16)
		l(-10, 16, -10, 9)
		l(-10, 9, -15, 9)
	case "Microphone":
		c.box(x-6, y-15, 12, 21, 6, n, 1, false)
		l(-11, -3, -10, 5)
		l(-10, 5, -5, 10)
		l(-5, 10, 5, 10)
		l(5, 10, 10, 5)
		l(10, 5, 11, -3)
		l(0, 10, 0, 15)
		l(-5, 15, 5, 15)
	case "Link":
		for i := range 3 {
			for j := -12 + i*4; j <= 12-i*4; j++ {
				c.box(x+j-2, y-10+7*i+j*j/30, 4, 4, 2, n, 1, false)
			}
		}
		c.box(x-2, y+11, 5, 5, 2, n, 1, false)
	case "Settings":
		for k, d := range []int{7, -7, 4} {
			j := k*11 - 11
			l(-15, j, 15, j)
			c.box(x+d-5, y+j-5, 10, 10, 5, n, 1, false)
			c.box(x+d-2, y+j-2, 4, 4, 2, white, 1, false)
		}
	case "System":
		c.box(x-16, y-16, 32, 32, 16, n, 1, false)
		c.box(x-13, y-13, 26, 26, 13, 0xe0e5ff, 1, false)
		c.text(x, y, 23, n, 30, true, "i")
	}
}

// Cache fixed home geometry once. Animation scales the original glass
// layers and adds light locally without repeating the polar calculations.
var homeBase = sync.OnceValue(func() *image.RGBA {
	c := canvas{image.NewRGBA(image.Rect(0, 0, W, H))}
	copy(c.Pix, backdrop().Pix)
	c.panel(38, 137, 420, 386, 51)
	for i := range 3 {
		y := 137 + 130*i
		c.panel(876, y, 366, 108, 35)
		c.panel(898, y+23, 60, 62, 21)
	}
	c.orb(656, 273, 200)
	return c.RGBA
})

func Render(m Model, now time.Time) *View {
	return new(View).Draw(m, now)
}

// Draw reuses one caller-owned surface. Consume the pixels before the next draw.
func (v *View) Draw(m Model, now time.Time) *View {
	if m.Bulletins.Health != "" && !m.Line.busy() && !m.alerting() && m.Nav.Result == "" && m.Page != "Notifications" {
		defer v.bulletinOverlay(m)
	}
	if m.Day != nil && !m.Line.busy() && m.Nav.Result == "" && (dailyPage(m.Page) || m.alerting()) {
		return v.dayView(m, now)
	}
	if m.Prefs.Enabled && m.Page == "Settings" && !m.Line.busy() && m.Nav.Result == "" {
		if m.Portrait {
			return v.upright(m)
		}
		if v.RGBA == nil || v.Rect.Dx() != W {
			v.canvas = canvas{image.NewRGBA(image.Rect(0, 0, W, H))}
		}
		copy(v.Pix, wallpaper().Pix)
		v.targets = v.targets[:0]
		v.previous = m
		v.lastDraw = now
		v.preferences(m)
		return v
	}
	if m.Portrait && (m.smart() || m.Page == "media" || m.Page == "Apps" || m.Page == "intercom" || m.Line.busy() || m.Nav.Result != "") {
		return v.upright(m)
	}
	if v.RGBA == nil || v.Rect.Dx() != W {
		v.canvas = canvas{image.NewRGBA(image.Rect(0, 0, W, H))}
	}
	// A phase-only tick changes no touch geometry or surrounding labels.
	if m.FrameActive() && m == v.previous && m.bannerAt(now) == m.bannerAt(v.lastDraw) && now.Truncate(time.Minute) == v.lastDraw.Truncate(time.Minute) && !now.IsZero() {
		v.activity(m.Status(), m.Frame(now), m.rate())
		return v
	}
	v.previous, v.lastDraw = m, now
	v.targets = v.targets[:0]
	home := m.Page == "" || m.Page == "Conversation"
	if m.smart() || m.Line.busy() || m.Nav.Result != "" || m.Page == "intercom" || m.Page == "media" {
		copy(v.Pix, wallpaper().Pix)
	} else if home {
		copy(v.Pix, homeBase().Pix)
	} else {
		copy(v.Pix, backdrop().Pix)
	}

	if m.Line.busy() || m.Nav.Result != "" {
		if m.Line.State == "ringing" && m.Page != "intercom" {
			base := m
			base.Line.State = ""
			base.Reduced = true
			v.Draw(base, now)
			v.previous = m
			v.targets = v.targets[:0]
			v.canvas.box(0, 0, W, H, 0, ink, .34, false)
		}
		v.event(m)
		return v
	}
	for _, app := range applications {
		if m.Page == app.id && app.available(m) {
			app.draw(v, m)
			return v
		}
	}
	v.header(m, now)
	for i, s := range []string{"Link", "Home", "Microphone", "Settings"} {
		x := 945 + i*79

		v.icon(x+31, 60, ink, s)
		if s == "Microphone" && m.Muted {
			v.line(x+15, 44, x+47, 76, 4, red)
		}
		if s == "Home" || s == "Link" {
			s = "System"
		}
		v.hit(x, 29, 62, 62, s)
	}
	if m.Page == "" || m.Page == "Conversation" {
		v.home(m, now)
	} else {
		if !v.appPage(m) {
			v.detail(m)
		}
	}
	for i, s := range []string{"Conversation", "Home", "Apps", "Settings"} {
		x := 234 + i*207

		n := secondary
		if m.Page == s || m.Page == "" && s == "Home" {
			n = violet
		}
		v.icon(x+95, 675, n, s)
		v.text(x+95, 721, 20, ink, 174, false, s)
		v.hit(x, 636, 190, 119, s)
	}
	return v
}
func (v *View) home(m Model, now time.Time) {
	cfg := m.Management.Config

	clock, date := clockText(cfg, now)
	if m.Day != nil {
		clock, date = m.localTime(now)
		v.hit(56, 220, 376, 171, "clock")
	}

	v.text(248, 293, 73, ink, 350, true, clock)
	v.text(248, 363, 26, secondary, 380, false, date)
	if m.Day != nil && m.Page == "" {
		v.dailyHome(m)
		if b := m.Media; b.Active {
			v.panel(61, 508, 374, 70, 28)
			v.mark(101, 543, "note", violet)
			v.text(266, 543, 20, ink, 284, true, fallback(b.Title, b.Source))
			v.hit(61, 508, 374, 70, "media")
		}
	} else if _, count := m.Demo.pending(""); count > 0 {
		v.ambient(m)
	} else if m.Page == "Conversation" {
		v.text(248, 443, 20, secondary, 379, false, "Voice only  /  No transcript")
	}
	status := m.Status()
	if m.successAt(now) {
		status = "Success"
	}
	v.activity(status, m.Frame(now), m.rate())
	n := secondary
	if m.Phase == "Error" {
		n = red
	}
	if m.Phase == "Confirm on a private device" {
		n = amber
	}
	v.text(656, 482, 26, n, 380, false, status)
	if m.Known && m.Voice && !m.Muted {
		v.box(586, 519, 140, 74, 37, violet, 1, true)
		if m.Phase == "" || m.Phase == "Error" {
			v.icon(656, 556, white, "Microphone")
		} else {
			v.text(656, 556, 21, ink, 130, true, "Stop")
		}
		v.hit(586, 519, 140, 74, "Talk")
	} else {
		v.panel(563, 519, 186, 74, 37)
		v.text(656, 556, 20, secondary, 170, true, "Unavailable")
	}
	device := cfg.Name + " / " + cfg.Room
	if cfg.Name == "" {
		device = "No configuration"
	}
	state := string(m.Management.State)
	if state == "" {
		state = "Disabled"
	}
	if state == "Unenrolled" {
		device = "Administrator setup"
	}
	ha := "Offline"
	if m.Voice {
		ha = "Connected"
	}
	mic := "Unknown"
	if m.Known {
		mic = "Active"
		if m.Muted {
			mic = "Muted"
		}
	}
	for i, title := range []string{state, "Home Assistant", "Microphone"} {
		y := 137 + i*130

		switch i {
		case 0:
			dot := amber
			if state == "Connected" {
				dot = green
			} else if state == "Revoked" || state == "Configuration error" {
				dot = red
			}
			v.box(918, y+44, 20, 20, 10, dot, 1, false)
		case 1:
			v.icon(928, y+54, violet, "Home")
		case 2:
			v.icon(928, y+54, violet, "Microphone")
		}
		if i == 1 && houseEnabled(m) {
			label := "Smart home  /  Lab"
			value := fmt.Sprintf("%s  /  %d shared", m.House.Catalog.Status, m.House.Catalog.Count)
			if key := m.House.Widgets[0]; key != "" {
				card := m.widget(key)
				label = card.title + "  /  Lab"
				value = card.value
			}
			v.text(1093, y+37, 21, ink, 244, true, label)
			v.text(1093, y+73, 18, secondary, 246, false, value)
			v.hit(876, y, 366, 108, "house")
			continue
		}
		v.text(1093, y+37, 21, ink, 244, true, title)
		v.text(1093, y+73, 19, secondary, 246, false, []string{device, ha, mic + "   >"}[i])
		action := "System"
		if i == 2 {
			action = "Microphone"
		} else if i == 0 && state == "Unenrolled" {
			action = "Enrollment"
		}
		v.hit(876, y, 366, 108, action)
	}
}
func (v *View) detail(m Model) {
	v.panel(93, 130, 1094, 467, 48)
	v.text(640, 198, 38, ink, 960, true, m.Page)
	cfg := m.Management.Config
	rows := []string{}
	var actions []string
	switch m.Page {
	case "Settings":
		v.settings(m)
		return
	case "System":
		state := string(m.Management.State)
		if state == "" {
			state = "Disabled"
		}
		firmware := m.Firmware
		if firmware == "" {
			firmware = "Unavailable"
		}
		rev := "No settings"
		if cfg.Revision > 0 {
			rev = fmt.Sprintf("Revision %d    /    %s    /    %s", cfg.Revision, cfg.Name, cfg.Room)
		}
		rows = []string{"Core  /  " + state, "Home Assistant  /  " + map[bool]string{true: "Connected", false: "Offline"}[m.Voice], "LANovo  " + firmware + "    /    Protocol 1", rev}
	case "Enrollment":
		rows = []string{"Welcome to EVE", "Enrollment requires a local administrator.", "Household enrollment is unavailable.", "Credential recovery"}
		actions = []string{"", "", "", "Recovery"}
	case "Recovery":
		rows = []string{"Administrator only", "Revoke the old credential in Core.", "Stop the client before local reset and rotation.", "Device settings"}
		actions = []string{"", "", "", "Device settings"}
	case "Microphone":
		rows = []string{m.Status(), "Use the physical microphone switch.", "On-screen mute is unavailable."}
	}
	for i, s := range rows {
		y := 246 + 81*i
		n := secondary
		if i < len(actions) && actions[i] != "" {
			v.panel(192, y, 896, 68, 27)
			v.hit(192, y, 896, 68, actions[i])
			n = ink
			s += "   >"
		}
		v.text(640, y+34, 23, n, 850, false, s)
	}
}

func clockText(cfg terminal.Config, now time.Time) (string, string) {
	clock, date := "--:--", "Waiting for clock"
	if !now.IsZero() {
		if z, e := time.LoadLocation(cfg.Zone); e == nil && cfg.Zone != "" {
			now = now.In(z)
		}
		clock, date = now.Format("3:04 PM"), now.Format("Monday, January 2")
		if cfg.Locale == "en-GB" {
			clock, date = now.Format("15:04"), now.Format("Monday, 2 January")
		}
	}

	return clock, date
}
