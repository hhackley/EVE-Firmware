package glass

import (
	"fmt"
	"image"
	"image/draw"
	"strconv"
	"strings"
	"time"
)

func (m Model) RadarVisible() bool {
	return m.Page == "weather" && m.Nav.route() == "Radar" && !m.Line.busy() && !m.alerting()
}
func (c canvas) dial(x, y, n int, timer bool) {
	c.box(x-18, y-18, 36, 36, 18, n, 1, false)
	c.box(x-15, y-15, 30, 30, 15, 0xe8ebff, 1, false)
	c.line(x, y, x, y-10, 3, n)
	c.line(x, y, x+8, y+4, 3, n)
	if timer {
		c.box(x-6, y-24, 12, 4, 2, n, 1, false)
	}
}
func (c canvas) sky(x, y, s int, name string) {
	circle := func(dx, dy, r, n int) { c.box(x+(dx-r)*s, y+(dy-r)*s, 2*r*s, 2*r*s, r*s, n, 1, false) }
	if strings.Contains(name, "sun") || strings.Contains(name, "partly") || name == "clear" {
		u := x
		if strings.Contains(name, "partly") {
			u -= 10 * s
		}
		for _, p := range [][2]int{{1, 0}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}, {0, -1}, {1, -1}} {
			d := 15
			if p[0]*p[1] != 0 {
				d = 11
			}
			c.line(u+d*p[0]*s, y+d*p[1]*s, u+(d+4)*p[0]*s, y+(d+4)*p[1]*s, 2*s, 0xeca020)
		}
		circle((u-x)/s, 0, 11, 0xffb333)
		if !strings.Contains(name, "partly") {
			return
		}
	}
	if name == "clear night" {
		circle(0, 0, 16, violet)
		circle(6, -6, 13, 0xd6ddff)
		return
	}
	if name == "" || name == "unknown" || name == "unavailable" {
		c.mark(x, y, "cloud", secondary)
		return
	}
	n := 0x879ae5
	if strings.Contains(name, "lightning") {
		n = secondary
	}
	circle(-10, 1, 8, n)
	circle(0, -4, 11, n)
	circle(10, 2, 7, n)
	c.box(x-10*s, y, 20*s, 9*s, 1, n, 1, false)
	if strings.Contains(name, "lightning") {
		c.line(x+2*s, y+2*s, x-3*s, y+10*s, 3*s, 0xffbc35)
		c.line(x-3*s, y+10*s, x+3*s, y+10*s, 3*s, 0xffbc35)
		c.line(x+3*s, y+10*s, x-2*s, y+18*s, 3*s, 0xffbc35)
		return
	}
	for i := -1; i <= 1; i++ {
		if strings.Contains(name, "snow") {
			circle(8*i, 15, 2, white)
		} else if strings.Contains(name, "rain") || name == "pouring" || strings.Contains(name, "lightning") {
			c.line(x+(9*i+1)*s, y+13*s, x+(9*i-2)*s, y+18*s, 2*s, 0x3465d5)
		}
	}
}

// Give the larger Home weather glyph the same directional light as the icon wells.
func (c canvas) homeSky(x, y, size int, title string) {
	if title == "" || title == "unknown" || title == "unavailable" {
		c.well(rect(x-35, y-35, 60, 60), 30, 0xdde4ff, 0xacbaec)
		c.well(rect(x-57, y-11, 114, 45), 22, 0xeef1ff, 0xa2afe3)
		return
	}
	if size < 2 || !strings.Contains(title, "partly") {
		c.sky(x, y, size, title)
		return
	}
	sun := 13 * size
	c.well(rect(x-3*size, y-18*size, sun*2, sun*2), sun, 0xffdf89, 0xff9d41)
	cloud := 10 * size
	c.well(rect(x-14*size, y-10*size, cloud*2, cloud*2), cloud, white, 0xbac8fc)
	c.well(rect(x-23*size, y-2*size, 41*size, 16*size), 8*size, 0xf8fbff, 0x9daff2)
}

func (v *View) urgentHome(m Model, title string) {
	if m.Portrait {
		v.box(222, 24, 320, 62, 24, frost, .98, false)
		v.text(382, 55, 18, red, 298, true, title)
		v.hit(222, 24, 320, 62, "Notifications")
		return
	}
	v.panel(394, 29, 434, 62, 24)
	v.text(611, 60, 19, red, 398, true, title)
	v.hit(394, 29, 434, 62, "Notifications")
}
func fallback(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

func (v *View) dayView(m Model, now time.Time) *View {
	w, h := W, H
	if m.Portrait {
		w, h = H, W
	}
	v.resize(w, h)
	v.targets = v.targets[:0]
	v.lastDraw = now
	v.previous = m
	if m.Page == "weather" && (m.Nav.route() == "" || m.Nav.route() == "Daily forecast") {
		v.weatherBackground(m.Day.Weather, m.Nav.route() == "Daily forecast")
	} else {
		if m.centerOpen() {
			v.centerBackground(m)
		} else if timePage(m.Page) {
			v.timeBackground(m)
		} else {
			v.background(plain, 0)
		}
	}
	if m.alerting() {
		base := m
		d := *m.Day
		d.TimerRinging = false
		d.AlarmRinging = false
		base.Day = &d
		base.Reduced = true
		if !m.Portrait || dailyPage(base.Page) || base.Page == "Apps" || base.Page == "intercom" {
			v.drawLevel(base, now, 0) // Nested draw already owns the pilot painter.
		}
		v.previous = m
		v.targets = v.targets[:0]
		v.box(0, 0, w, h, 0, ink, .38, false)
		v.sliderCount = 0
		v.preferenceSlider = houseSlider{}
		v.clockBase = nil
		v.ringOverlay(m)
		return v
	}
	v.daily(m)
	return v
}

func (v *View) ringOverlay(m Model) {
	d := m.Day
	c, y := v.Rect.Dx()/2, v.Rect.Dy()/2
	v.box(c-340, y-208, 680, 416, 54, 0xf0f3ff, 1, true)
	v.box(c-45, y-172, 90, 90, 45, 0xdedaff, 1, false)
	if m.Tools.Hint == "Could not confirm clock storage" || m.Tools.Hint == "Alarm changed or could not be saved" || m.Tools.Hint == "Timer changed or unavailable" {
		v.text(c, y+77, 17, red, 610, true, m.Tools.Hint)
	}
	if m.Prefs.Native && m.Voice && !m.Muted {
		v.key(c+119, y-178, 186, choose(m.Phase == "", "Speak", "Stop voice"), "Ring voice", violet)
	}
	if d.AlarmRinging {
		v.mark(c, y-127, "bell", violet)
		v.text(c, y-18, 60, ink, 610, true, d.Ring.Clock(d.Hours24))
		v.text(c, y+45, 23, secondary, 610, false, fallback(d.Ring.Name, "Alarm"))
		if d.Ring.Snooze > 0 {
			v.key(c-295, y+98, 280, fmt.Sprintf("Snooze %d min", d.Ring.Snooze), "Snooze", violet)
		}
		v.button(choose(d.Ring.Snooze > 0, c+15, c-140), y+100, 280, "Dismiss", "Dismiss alarm")
	} else {
		v.dial(c, y-127, violet, true)
		v.text(c, y-18, 41, ink, 610, true, "Timer complete")
		v.text(c, y+45, 23, secondary, 610, false, d.TimerName)
		v.key(c-164, y+98, 328, "Stop ringing", "Stop timers", violet)
	}
}

type dayLayout struct {
	*View
	c, y, x, w int
}

func (l dayLayout) label(y, size, color int, bold bool, text string) {
	l.text(l.c, l.y+y, size, color, l.w-56, bold, text)
}
func (l dayLayout) row(i int, title, value, a string) {
	y := l.y + i*105
	l.panel(l.x, y, l.w, 88, 30)
	l.text(l.x+l.w/4, y+44, 22, ink, l.w/2-44, true, title)
	l.text(l.x+3*l.w/4-20, y+44, 19, secondary, l.w/2-68, false, value)
	if a != "" {
		l.text(l.x+l.w-36, y+44, 23, violet, 34, true, ">")
		l.hit(l.x, y, l.w, 88, a)
	}
}
func (l dayLayout) pair(y int, t1, a1, t2, a2 string) {
	bw := l.w/2 - 10
	l.button(l.x, l.y+y, bw, t1, a1)
	l.button(l.c+10, l.y+y, bw, t2, a2)
}
func (l dayLayout) pages(m Model, count int) {
	if m.Nav.Offset > 0 {
		l.button(l.x, l.y+503, 148, "Previous", "Earlier")
	}
	if m.Nav.Offset+4 < count {
		l.button(l.x+l.w-148, l.y+503, 148, "Next", "More")
	}
}
func (v *View) daily(m Model) {
	w, h := v.Rect.Dx(), v.Rect.Dy()
	c := w / 2
	span := min(984, w-96)
	l := dayLayout{v, c, 155 + (h-H)/3, c - span/2, span}
	title := map[string]string{"weather": "Weather", "timers": "Timers", "alarms": "Alarms", "clock": "Clock", "Notifications": "Notifications"}[m.Page]
	title = fallback(m.Nav.route(), title)
	v.button(40, 38, 149, "< Back", "Back")
	if timePage(m.Page) && m.Nav.route() == "" {
		tabs := []control{{title: "Clock", action: "show/clock"}, {title: "Timers", action: "show/timers"}, {title: "Alarms", action: "show/alarms"}}
		for i := range tabs {
			if tabs[i].action == "show/"+m.Page {
				tabs[i].state = selected
			}
		}
		v.segment(rect(c-choose(m.Portrait, 200, 280), 32, choose(m.Portrait, 326, 560), 74), tabs)
	} else if m.Bulletins.Health != "" && m.Page == "Notifications" && m.Nav.route() == "" {
		v.text(c, 32, 31, ink, w-390, true, title)
		caption := "Announcements"
		if m.Bulletins.Health != "Current" {
			caption += " / " + strings.TrimPrefix(m.Bulletins.Health, "Feed ")
		}
		v.button(c-190, 59, 380, caption, "Announcements")
	} else {
		if m.Portrait && m.Page == "weather" {
			v.text(c-36, 69, 26, ink, w-476, true, title)
		} else {
			v.text(c, 69, 33, ink, w-392, true, title)
		}
	}
	if m.Page != "Notifications" {
		_, count := m.Tools.Inbox.pending("")
		v.panel(w-264, 38, 66, 62, 23)
		v.mark(w-231, 69, "bell", choose(count > 0, violet, secondary))
		if count > 0 {
			v.box(w-222, 29, 30, 30, 15, violet, 1, false)
			v.text(w-207, 44, 16, white, 30, true, fmt.Sprint(count))
		}
		v.hit(w-264, 38, 66, 62, "Notifications")
	}
	v.button(w-182, 38, 140, "Home", "Home")
	if m.Page == "weather" && m.Nav.route() == "" {
		v.weatherOverview(m.Day)
		return
	}
	if !m.centerOpen() && !timePage(m.Page) && (m.Page != "weather" || m.Nav.route() != "Daily forecast") {
		v.panel(l.x-22, l.y-23, l.w+44, 615, 48)
	}
	switch m.Page {
	case "weather":
		l.weather(m)
	case "clock":
		if m.Nav.route() == "" {
			v.clockOverview(m, v.lastDraw)
		} else {
			l.row(0, "Time format", choose(m.Day.Hours24, "24 hour", "12 hour"), "Time format")
			if m.Prefs.Native {
				l.row(1, "Time zone", fallback(m.Day.Zone, "Waiting for sync"), "")
				l.row(2, "Clock face", "System default", "")
				l.row(3, "Idle timeout", m.Prefs.Timeout+" · Settings / Display", "")
			} else {
				l.row(1, "Time zone", fallback(m.Day.Zone, "Automatic"), "Time zone")
				l.row(2, "Native clock face", m.Day.Face, "Clock face")
				l.row(3, "Idle display", "Sleep and wake", "Idle display")
			}
			l.label(492, 21, secondary, false, choose(m.Day.ClockValid, "System time available", "Waiting for time sync"))
		}
	case "timers":
		l.timers(m)
	case "alarms":
		l.alarms(m)
	case "Notifications":
		l.notifications(m)
	}
	if m.Tools.Hint != "" {
		v.text(c, l.y+615, 18, ink, l.w, true, m.Tools.Hint)
	}
	if m.Nav.Sheet != "" {
		v.targets = v.targets[:0]
		v.box(0, 0, w, h, 0, ink, .35, false)
		v.box(c-340, h/2-142, 680, 284, 42, 0xf1f4ff, 1, true)
		l.text(c, h/2-57, 30, ink, 630, true, choose(m.Prefs.Native && m.Nav.Sheet == "Dismiss warning", "Acknowledge warning", m.Nav.Sheet)+"?")
		v.button(c-287, h/2+25, 266, "Keep", "Back")
		v.key(c+21, h/2+23, 266, "Confirm", "Confirm", red)
	}
}
func (l dayLayout) weather(m Model) {
	a := m.Day.Weather
	switch m.Nav.route() {
	case "Day details":
		for _, d := range a.Days[:a.DayCount] {
			if d.Date != "" && d.Date == m.Nav.Selected {
				l.label(54, 30, ink, true, d.Date)
				l.weatherArt(l.c, l.y+179, 85, d.Condition)
				l.label(296, 25, ink, true, skyName(d.Condition))
				l.highLow(l.c+8, l.y+362, 34, ink, secondary, d)
				l.label(418, 18, secondary, false, a.Forecast)
				for i, hour := range a.Hours[:a.HourCount] {
					if strings.HasPrefix(hour.Time, strings.SplitN(d.Date, " ", 2)[0]+" ") {
						l.button(l.c-140, l.y+480, 280, "Hourly from "+hour.Time, "from/"+strconv.Itoa(i))
						break
					}
				}
				return
			}
		}
		l.label(220, 24, secondary, true, "Forecast no longer available")
	case "Weather settings":
		if m.Prefs.Native {
			l.row(0, "Conditions", fallback(a.Entity, fallback(a.State, "Unavailable")), "")
			l.row(1, "Forecast", fallback(a.Forecast, "Unavailable"), "")
			l.row(2, "Weather warnings", choose(a.WarningID != "", "Active", choose(a.AlertsCurrent, "None active", "Feed unavailable")), choose(a.WarningID != "", "Warning", ""))
			l.row(3, "Observed high / low", fallback(a.Station, "Unavailable"), "")
			l.label(439, 17, secondary, false, "Sources and location managed by Core and Home Assistant")
			l.button(l.c-155, l.y+480, 310, "Refresh weather", "Refresh weather")
			return
		}
		l.row(0, "Conditions", fallback(a.Entity, "Choose entity"), "Weather entity")
		l.row(1, "Forecast", fallback(a.Forecast, "Choose entity"), "Forecast entity")
		l.row(2, "Weather warnings", state(a.Alerts), "Weather alerts")
		l.pair(322, "Dashboard display", "Weather display", "Idle weather", "Saver weather")
		l.label(425, 19, secondary, false, "Location and units follow Home Assistant")
		l.button(l.c-155, l.y+480, 310, "Refresh entities", "Refresh weather")
	case "Daily forecast":
		l.forecast(m)
	case "Hourly":
		if a.HourCount == 0 {
			l.label(220, 24, secondary, true, "Hourly forecast unavailable")
		}
		for i := 0; i < 4 && i+m.Nav.Offset < a.HourCount; i++ {
			hour := a.Hours[i+m.Nav.Offset]
			y := l.y + 68 + i*108
			l.cardGlass(rect(l.c-318, y-46, 636, 92), 24)
			l.weatherText(l.c-212, y, 20, ink, 200, true, hour.Time)
			l.weatherArt(l.c-70, y, 38, hour.Condition)
			l.weatherText(l.c+60, y, 20, ink, 172, true, skyName(hour.Condition))
			l.temperature(l.c+193, y, 24, 84, ink, hour.Temperature, false)
			l.weatherText(l.c+274, y, 19, ink, 70, true, fallback(hour.Chance, "--"))
		}
		l.label(468, 17, secondary, false, "Local time     /     Forecast temperature     /     Precipitation chance")
		if m.Nav.Offset > 0 {
			l.button(l.c-298, l.y+502, 180, "Previous", "Earlier")
		}
		if m.Nav.Offset+4 < a.HourCount {
			l.button(l.c+118, l.y+502, 180, "Next", "More")
		}
	case "Radar":
		if a.Radar != nil {
			draw.Draw(l.RGBA, image.Rect(l.c-320, l.y+8, l.c+320, l.y+368), a.Radar, a.Radar.Bounds().Min, draw.Over)
		}
		l.label(400, 21, ink, true, fallback(a.RadarStatus, "Radar unavailable"))
		if m.Prefs.Native && a.Radar == nil && a.RadarStatus != "Loading radar" {
			l.button(l.c-108, l.y+501, 216, "Retry radar", "Retry radar")
		}
		if a.Radar != nil {
			for i, tone := range []int{0x31a7d8, 0x1ca666, 0xf8c22d, 0xe7453d, 0xa83ac2} {
				l.box(l.c-145+i*58, l.y+436, 56, 14, 6, tone, 1, false)
			}
			l.text(l.c-216, l.y+443, 17, ink, 134, true, "Light")
			l.text(l.c+216, l.y+443, 17, ink, 134, true, "Heavy")
			l.label(478, 15, secondary, false, a.Credit)
			if a.Animated {
				l.button(l.c-108, l.y+501, 216, choose(m.Nav.Selected == "paused", "Play", "Pause"), "Radar playback")
			}
		}
	case "Warning":
		if a.WarningID == "" {
			l.label(207, 28, secondary, true, "Warning no longer active")
			return
		}
		l.label(52, 31, red, true, a.Warning)
		l.label(108, 21, ink, true, a.Headline)
		l.label(153, 19, secondary, false, a.Area)
		lines := wrap(strings.TrimSpace(a.Headline+" "+a.Instruction), l.w/13)
		start := min(m.Nav.Offset*6, max(0, (len(lines)-1)/6*6))
		for i := start; i < min(start+6, len(lines)); i++ {
			l.label(202+(i-start)*33, 20, secondary, false, lines[i])
		}
		if start > 0 {
			l.button(l.x, l.y+412, 185, "Previous", "Prior text")
		}
		if start+6 < len(lines) {
			l.button(l.x+l.w-185, l.y+412, 185, "Read more", "More text")
		}
		l.pair(498, "Radar", "Radar", choose(m.Prefs.Native, "Acknowledge", "Dismiss warning"), "Dismiss warning")
	}
}
func wrap(s string, width int) []string {
	var lines []string
	for _, word := range strings.Fields(s) {
		if len(lines) > 0 && len(lines[len(lines)-1])+len(word) < width {
			lines[len(lines)-1] += " " + word
			continue
		}
		for len(word) > width {
			lines = append(lines, word[:width])
			word = word[width:]
		}
		lines = append(lines, word)
	}
	return lines
}
func (l dayLayout) paragraph(s string, y int) {
	lines := wrap(s, l.w/13)
	for i, line := range lines {
		if i == 7 {
			break
		}
		if i == 6 && len(lines) > 7 {
			line += "..."
		}
		l.label(y+i*34, 20, secondary, false, line)
	}
}

func (l dayLayout) stepper(values []int) {
	width := l.w / len(values)
	for i, val := range values {
		x := l.x + i*width + width/2
		unit := []string{"Hour", "Minute", "Second"}[i]
		l.text(x, l.y+26, 18, secondary, width-36, true, unit)
		l.button(x-74, l.y+58, 148, "+", unit+" +")
		l.text(x, l.y+175, 65, ink, width-30, true, fmt.Sprintf("%02d", val))
		l.button(x-74, l.y+232, 148, "-", unit+" -")
	}
}
func (l dayLayout) timers(m Model) {
	d, t := m.Day, m.Tools
	switch m.Nav.route() {
	case "New timer":
		if t.Pending {
			l.label(244, 32, ink, true, "Requesting timer")
			l.label(310, 24, secondary, false, duration(t.Duration))
			return
		}
		s := t.Duration
		l.stepper([]int{s / 3600, s / 60 % 60, s % 60})
		for i, min := range []int{1, 5, 10, 15} {
			l.button(l.x+i*l.w/4+6, l.y+341, l.w/4-12, fmt.Sprintf("%d min", min), fmt.Sprintf("preset/%d", min*60))
		}
		l.button(l.x+12, l.y+465, l.w/2-24, "Label   /   "+fallback(t.TimerLabel, "None"), "Timer label")
		l.key(l.c+12, l.y+465, l.w/2-24, choose(!d.Connected, "Home Assistant offline", "Start timer"), choose(s > 0 && s < 86400 && d.Connected, "Start timer", ""), violet)
	case "Timer":
		for _, r := range d.Times[:d.Count] {
			if r.ID != t.Timer.ID {
				continue
			}
			l.progressRing(l.c, l.y+208, 195, r)
			l.label(122, 28, accent, true, fallback(r.Name, "Timer"))
			l.text(l.c, l.y+206, 78, ink, 334, true, remainingText(r.Seconds))
			waiting := t.WaitID != ""
			l.label(291, 22, secondary, true, choose(waiting, choose(t.WaitID == r.ID, "Request pending", "Another timer request is pending"), r.status(d.Connected)))
			op := choose(r.Paused, "Resume", "Pause")
			l.pair(432, op, choose(d.Connected && !waiting, op, ""), "Cancel timer", choose(d.Connected && !waiting, "Cancel timer", ""))
			return
		}
		l.label(220, 26, secondary, true, "Timer no longer active")
	default:
		if d.Count == 0 {
			l.dial(l.c, l.y+115, violet, true)
			l.label(205, 31, ink, true, "No active timers")
			l.label(272, 22, secondary, false, choose(d.Connected, "Choose a preset or set a duration", "Home Assistant offline"))
		}
		for i, r := range d.Times[:d.Count] {
			if i < m.Nav.Offset || i >= m.Nav.Offset+4 {
				continue
			}
			y := l.y + (i-m.Nav.Offset)*105

			l.progressRing(l.x+64, y+46, 36, r)
			l.text(l.x+l.w/3, y+32, 23, ink, l.w/3, true, fallback(r.Name, "Timer"))
			l.text(l.x+l.w/3, y+64, 18, secondary, l.w/3, false, r.status(d.Connected))
			l.text(l.x+3*l.w/4, y+46, 36, ink, l.w/3, true, remainingText(r.Seconds))
			l.hit(l.x, y, l.w, 92, fmt.Sprintf("timer/%d", i))
		}
		if m.Prefs.Native {
			l.label(460, 19, secondary, false, choose(m.Prefs.Speaker && m.Prefs.Volume > 0, "Chime · volume follows Sound", "Chime unavailable or muted"))
		} else {
			l.pair(427, "Native timer options", "Timer options", "Alert sounds", "Alert sounds")
		}
		l.key(l.c-156, l.y+507, 312, "New timer", "New timer", violet)
		l.pages(m, d.Count)
	}
}
func (l dayLayout) alarms(m Model) {
	d, t := m.Day, m.Tools
	switch m.Nav.route() {
	case "New alarm", "Edit alarm":
		a := t.Draft
		l.stepper([]int{a.Hour, a.Minute})
		l.button(l.c-94, l.y+145, 188, fallback(a.Name, "Label"), "Alarm label")
		entry := "24-hour entry   /   " + a.Clock(d.Hours24)
		if !m.Prefs.Native && a.ID != "" && a != t.Original {
			entry += "   /   Save changes before editing sounds"
		}
		l.label(321, 18, secondary, false, entry)
		l.pair(351, "Repeat   /   "+a.Repeat(), "Repeat", choose(a.Enabled, "Enabled", "Disabled"), "Enabled")
		l.pair(429, "Volume   /   "+choose(m.Prefs.Native && a.Volume == "static", "louder", a.Volume), "Volume", fmt.Sprintf("Snooze   /   %d min", a.Snooze), "Snooze length")
		if a.ID != "" {
			l.button(l.x, l.y+510, l.w/3-10, "Delete", "Delete alarm")
			if !m.Prefs.Native {
				l.button(l.x+l.w/3, l.y+510, l.w/3-10, "Sound and dawn", choose(a == t.Original, "Alarm options", ""))
			}
		}
		l.key(l.x+2*l.w/3, l.y+508, l.w/3, "Save alarm", "Save alarm", violet)
	case "Repeat":
		l.label(63, 25, ink, true, t.Draft.Repeat())
		for i, name := range weekday {
			w := l.w/4 - 14
			x := l.x + i%4*l.w/4 + 6
			y := l.y + 159 + i/4*105
			action := fmt.Sprintf("day/%d", i)
			if t.Draft.Days&(1<<i) != 0 {
				l.key(x, y, w, name, action, violet)
			} else {
				l.button(x, y, w, name, action)
			}
		}
		l.button(l.c-136, l.y+445, 272, "Done", "Back")
	default:
		if d.AlarmCount == 0 {
			l.mark(l.c, l.y+145, "bell", violet)
			l.label(243, 32, ink, true, "No alarms set")
		}
		for i, a := range d.Alarms[:d.AlarmCount] {
			if i < m.Nav.Offset || i >= m.Nav.Offset+4 {
				continue
			}
			y := l.y + (i-m.Nav.Offset)*107
			l.panel(l.x, y, l.w, 90, 29)
			l.text(l.x+136, y+45, 32, choose(a.ID != "" && a.ID == d.NextID, accent, choose(a.Enabled, ink, secondary)), 240, true, a.Clock(d.Hours24))
			hint := a.Repeat()
			if a.Snoozed != "" {
				hint = "Snoozed until " + a.Snoozed
			}
			l.text(l.c+44, y+29, 21, ink, l.w-438, true, fallback(a.Name, "Alarm"))
			l.text(l.c+44, y+61, 18, secondary, l.w-438, false, hint)
			l.hit(l.x, y, l.w-135, 90, fmt.Sprintf("alarm/%d", i))
			l.toggle(l.x+l.w-105, y+29, a.Enabled)
			l.hit(l.x+l.w-132, y, 132, 90, fmt.Sprintf("enable/%d", i))
		}
		if !d.ClockValid {
			l.label(461, 19, amber, true, "Waiting for system time")
		} else if d.Upcoming != "" {
			l.label(461, 19, secondary, false, "Next alarm   /   "+d.Upcoming)
		}
		l.key(l.c-156, l.y+507, 312, "New alarm", "New alarm", violet)
		l.pages(m, d.AlarmCount)
	}
}
func (l dayLayout) notifications(m Model) {
	if m.Bulletins.Health != "" {
		if l.prefs(m) {
			return
		}
	}
	l.center(m)
}
