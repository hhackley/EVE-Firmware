package glass

import (
	"image"
	"strconv"
	"time"
	_ "time/tzdata"

	"github.com/ygelfand/LANovo/internal/terminal"
)

type Model struct {
	Admin                            Administration
	Hardware                         DiagnosticHardware
	Viewer                           Viewer
	House                            Household
	Prefs                            Preferences
	UI                               SettingsUI
	Bulletins                        Bulletin
	Media                            Playback
	Day                              *Daily
	everyday                         *everydayReview
	HouseApps                        HouseApps
	Tools                            Tools
	Launcher, AppCategory            int
	Nav                              Navigation
	Line                             Line
	Portrait                         bool
	Demo                             Demo
	FPS                              int
	success                          time.Time
	Management                       terminal.Snapshot
	Voice, Muted, Known, Reduced     bool
	Page, Phase, Firmware            string
	SettingsReturn, OperationsReturn string
	Generation                       uint64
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
		if m.Prefs.Native {
			return "Voice unavailable"
		}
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
	Soft                    bool
	SoftOrbBounds           image.Rectangle
	SoftAtlas               *image.RGBA
	layered                 bool
	viewport                *Viewport
	timeWidgets             []TimeWidget
	contentSwipes           [2]string
	motion                  orbMotion
	shellDrive, circulation orbMotion
	clockBase               *image.RGBA
	canvas
	targets          []target
	sliders          [2]houseSlider
	musicSliders     [2]string
	sliderCount      int
	preferenceSlider houseSlider
	previous         Model
	lastDraw         time.Time
	field            fieldID
	orbOnly          bool
	zone             string
	location         *time.Location
}

func (v *View) ContentSwipe(dy int) string { return v.contentSwipes[choose(dy < 0, 1, 0)] }

func (v *View) hit(x, y, w, h int, a string) {
	r := v.Rect.Intersect(image.Rect(x, y, x+w, y+h))
	if a != "" && !r.Empty() {
		v.targets = append(v.targets, target{r, a})
	}
}

// ButtonBounds follows Tap's first-match order and excludes sliders.
func (v *View) ButtonBounds(pt image.Point) image.Rectangle {
	for _, t := range v.targets {
		if pt.In(t.Rectangle) {
			return t.Rectangle
		}
	}
	return image.Rectangle{}
}
func (v *View) Tap(x, y int) string {
	for _, t := range v.targets {
		if image.Pt(x, y).In(t.Rectangle) {
			return t.action
		}
	}
	return v.SliderRelease(image.Pt(x, y), image.Pt(x, y))
}

// SliderRelease keeps the original slider captured until the finger lifts.
func (v *View) SliderRelease(start, end image.Point) string {
	if !v.ButtonBounds(start).Empty() {
		return ""
	}
	value := func(s houseSlider) int {
		width := s.Dx() - 1
		x := min(width, max(0, end.X-s.Min.X))
		return s.min + ((x*s.steps+width/2)/width)*s.step
	}
	for i, slider := range v.sliders[:v.sliderCount] {
		if start.In(slider.Rectangle) {
			if prefix := v.musicSliders[i]; prefix != "" {
				return prefix + strconv.Itoa(value(slider))
			}
			return houseSet(slider.op, value(slider))
		}
	}
	if start.In(v.preferenceSlider.Rectangle) {
		return "value/" + strconv.Itoa(value(v.preferenceSlider))
	}
	return ""
}

func (v *View) MusicSliderAt(pt image.Point) image.Rectangle {
	for i, track := range v.sliders[:v.sliderCount] {
		if v.musicSliders[i] != "" && pt.In(track.Rectangle) {
			return track.Rectangle
		}
	}
	return image.Rectangle{}
}
func (m *Model) Apply(a string) string {
	m.EnforceAdministrationBoundary()
	if protectedAdministrationRoute(a) {
		return ""
	}
	if m.Page == "litter" {
		defer func() {
			if m.Page != "litter" && m.House.Message == "Confirm" {
				m.House.Message = ""
			}
			if m.Page != "litter" && m.House.Catalog != nil && m.House.Catalog.Status == "Connected" {
				m.House.Restricted = false
			}
		}()
	}
	if m.Page == "house" {
		route := m.Nav.route()
		defer func() {
			if m.Page != "house" || m.Nav.route() != route {
				m.House.Command = Command{}
			}
			if m.Page != "house" && m.House.Catalog != nil && m.House.Catalog.Status == "Connected" {
				m.House.Restricted = false
			}
		}()
	}
	defer func() {
		if m.Page != "cameras" && (m.Viewer.Selected != 0 || m.Viewer.State != "") {
			m.StopVideo()
			m.Viewer.Selected = 0
		}
	}()
	if effect, ok := m.applicationAction(a); ok {
		return effect
	}
	if m.Page == "Recovery" {
		switch a {
		case "Back":
			m.Page = choose(m.Nav.route() == "Terminal", "Settings", "Enrollment")
			return ""
		case "Home", "Apps":
			m.Nav = Navigation{}
		}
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
		if m.Page == "Settings" && !m.Prefs.Enabled {
			return a
		}
	case "Cancel voice":
		if m.Page == "Microphone" || m.Page == "diagnostics" {
			return ""
		}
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

func (v *View) HouseSliderAt(pt image.Point) image.Rectangle {
	for i, track := range v.sliders[:v.sliderCount] {
		if v.musicSliders[i] == "" && pt.In(track.Rectangle) {
			return track.Rectangle
		}
	}
	return image.Rectangle{}
}

func Render(m Model, now time.Time) *View {
	return new(View).Draw(m, now)
}

// Draw reuses one caller-owned surface. Consume the pixels before the next draw.
func (v *View) Draw(m Model, now time.Time) *View {
	return v.DrawLevel(m, now, 0)
}

// DrawLevel samples a normalized, authorized scalar outside the screen cache key.
func (v *View) DrawLevel(m Model, now time.Time, level float64) *View {
	if pilotBuild {
		defer lockPainter()()
	}
	return v.drawLevel(m, now, level)
}

func (v *View) drawLevel(m Model, now time.Time, level float64) *View {
	m.EnforceAdministrationBoundary()
	m.Management = ManagementPresentation(m.Management)
	m = m.DetailPresentation()
	v.sliderCount = 0
	v.musicSliders = [2]string{}
	v.preferenceSlider = houseSlider{}
	v.orbOnly = false
	if m.Bulletins.Health != "" && !m.Line.busy() && !m.alerting() && m.Nav.Result == "" && m.Page != "Notifications" {
		defer func() {
			if !v.orbOnly {
				v.bulletinOverlay(m)
			}
		}()
	}
	if m.Page != "" && m.Page != "Conversation" || m.Line.busy() || m.Nav.Result != "" || m.alerting() {
		v.previous = Model{}
	}
	if m.Day != nil && !m.Line.busy() && m.Nav.Result == "" && (dailyPage(m.Page) || m.alerting()) {
		return v.dayView(m, now)
	}
	if (m.Page == "" || m.Page == "Conversation" || m.Page == "Apps") && !m.Line.busy() && m.Nav.Result == "" {
		return v.primary(m, now, level)
	}
	if !m.Line.busy() && m.Nav.Result == "" {
		switch {
		case m.Prefs.Enabled && m.Page == "Settings":
			v.resize(choose(m.Portrait, H, W), choose(m.Portrait, W, H))
			v.lastDraw = now
			v.settingsBackground(settingsShell, m.Portrait, 0)
			v.targets = v.targets[:0]
			v.preferences(m)
			return v
		case m.Page == "Recovery" || m.Page == "admin" && adminEnabled(m):
			v.resize(choose(m.Portrait, H, W), choose(m.Portrait, W, H))
			v.lastDraw = now
			recovery := m.Page == "Recovery"
			v.settingsBackground(guidanceShell, m.Portrait, choose(recovery, 1, 0)+choose(m.Prefs.Native, 2, 0))
			v.targets = v.targets[:0]
			v.headerControls(choose(recovery, "Recovery", "Administration"), "Back")
			return v
		}
	}
	if m.Page == "media" && !m.Line.busy() && m.Nav.Result == "" {
		v.resize(choose(m.Portrait, H, W), choose(m.Portrait, W, H))
		v.previous, v.lastDraw = m, now
		v.targets = v.targets[:0]
		if !m.Prefs.Native || m.Media.Enabled {
			v.musicBackground(m.Portrait)
		}
		v.media(m)
		return v
	}
	if (everydayPage(m.Page) || m.Page == "litter") && !m.Line.busy() && m.Nav.Result == "" {
		v.resize(choose(m.Portrait, H, W), choose(m.Portrait, W, H))
		v.lastDraw = now
		v.targets = v.targets[:0]
		if m.Page == "litter" {
			v.previous = Model{}
			v.litterApp(m)
		} else {
			v.everydayApp(m)
		}
		return v
	}
	if m.Portrait && (m.Page == "Microphone" || m.Page == "System" || m.Page == "Enrollment") && !m.Line.busy() && m.Nav.Result == "" {
		v.resize(H, W)
		v.lastDraw = now
		v.background(choose(m.Page == "Microphone", plain, chrome), 0)
		v.targets = v.targets[:0]
		v.detail(m)
		v.button(36, 35, 132, "Home", "Home")
		v.button(H-168, 35, 132, "Apps", "Apps")
		if m.Page == "Microphone" {
			v.button(186, 35, 132, "System", "System")
			v.button(H-356, 35, 170, "Notifications", "Notifications")
			v.button(H/2-176, W-164, 166, "Conversation", "Conversation")
			v.button(H/2+10, W-164, 166, "Settings", "Settings")
		}
		return v
	}
	if m.Portrait && (m.smart() || m.Page == "media" || m.Page == "intercom" || m.Line.busy() || m.Nav.Result != "") {
		if m.Page == "diagnostics" {
			v.lastDraw = now
		}
		return v.upright(m)
	}
	v.resize(W, H)

	v.previous, v.lastDraw = m, now
	v.targets = v.targets[:0]

	if m.smart() && !m.Line.busy() && m.Nav.Result == "" {
		for _, app := range applications {
			if m.Page == app.id && app.available(m) {
				v.household(m)
				return v
			}
		}
	}
	if m.Line.busy() || m.Nav.Result != "" {
		v.event(m)
		return v
	}
	if m.Page == "intercom" && m.Line.Enabled {
		v.intercom(m)
		return v
	}
	if m.smart() || m.Page == "media" {
		v.background(plain, 0)
	} else {
		v.background(chrome, 0)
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
		if s == "Link" || s == "Home" && !m.Prefs.Native {
			s = "System"
		}
		v.hit(x, 29, 62, 62, s)
	}
	if !v.appPage(m) {
		v.detail(m)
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
func (v *View) detail(m Model) {
	w := v.Rect.Dx()
	v.panel(choose(m.Portrait, 36, 93), 130, w-choose(m.Portrait, 72, 186), 467, 48)
	v.text(w/2, 198, 38, ink, w-132, true, m.Page)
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
		rows = []string{"Core  /  " + state, "Home Assistant  /  " + map[bool]string{true: "Connected", false: "Offline"}[houseEnabled(m) && m.House.Catalog.Status == "Connected"], "LANovo  " + firmware + "    /    Protocol 1"}
	case "Enrollment":
		rows = []string{"Welcome to EVE", "Enrollment requires a local administrator.", "Household enrollment is unavailable.", "Credential recovery"}
		actions = []string{"", "", "", "Recovery"}
	case "Microphone":
		mic, ready := m.microphoneLabels()
		rows = []string{"Microphone  /  " + mic, "Voice readiness  /  " + ready, "Use the physical microphone switch."}
	}
	for i, s := range rows {
		y := 246 + 81*i
		n := secondary
		if i < len(actions) && actions[i] != "" {
			inset := choose(m.Portrait, 72, 192)
			v.panel(inset, y, w-2*inset, 68, 27)
			v.hit(inset, y, w-2*inset, 68, actions[i])
			n = ink
			s += "   >"
		}
		v.text(w/2, y+34, 23, n, w-choose(m.Portrait, 152, 430), false, s)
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
