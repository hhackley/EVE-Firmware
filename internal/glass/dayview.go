package glass

import (
	"fmt"
	"image"
	"image/draw"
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
func (v *View) dailyHome(m Model) {
	d := m.Day
	c := d.Weather
	x, y := choose(m.Portrait, 214, 244), choose(m.Portrait, 911, 449)
	v.sky(x-125, y, 1, c.Title)
	v.text(x+24, y-16, 24, ink, 218, true, fallback(c.Temperature, "Weather"))
	v.text(x+24, y+19, 18, ink, 235, false, fallback(c.State, fallback(c.Title, "Unavailable")))
	v.hit(x-170, y-42, 340, 84, "weather")
	y = choose(m.Portrait, 820, 190)
	if d.Count > 0 {
		t := d.Times[0]
		v.dial(x-125, y, accent, true)
		v.text(x+25, y, 21, ink, 260, true, choose(t.Paused, "Paused  ", fallback(t.Name, "Timer")+"  ")+duration(t.Seconds))
		v.hit(x-170, y-32, 340, 64, "timers")
	} else if d.Upcoming != "" {
		v.mark(x-125, y, "bell", accent)
		v.text(x+25, y, 21, ink, 260, true, "Alarm   "+d.Upcoming)
		v.hit(x-170, y-32, 340, 64, "alarms")
	}
	if n, _ := m.Tools.Inbox.pending(""); n.key != 0 && !n.acknowledged && !n.viewed && m.Phase == "" && n.kind == urgent {
		if m.Portrait {
			v.box(222, 24, 320, 62, 24, frost, .98, false)
			v.text(382, 55, 18, red, 298, true, n.title)
			v.hit(222, 24, 320, 62, "Notifications")
			return
		}
		v.panel(394, 29, 434, 62, 24)
		v.text(611, 60, 19, red, 398, true, n.title)
		v.hit(394, 29, 434, 62, "Notifications")
	}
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
		if timePage(m.Page) {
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
			v.Draw(base, now)
		}
		v.previous = m
		v.targets = v.targets[:0]
		v.box(0, 0, w, h, 0, ink, .38, false)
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
	if m.Tools.Hint == "Alarm changed or could not be saved" || m.Tools.Hint == "Timer changed or unavailable" {
		v.text(c, y+77, 17, red, 610, true, m.Tools.Hint)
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
		v.text(c, 36, 23, ink, w-390, true, title)
		v.button(c-164, 59, 328, "Announcements / "+m.Bulletins.Health, "Announcements")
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
		v.weatherOverview(m.Day.Weather)
		return
	}
	if !timePage(m.Page) && (m.Page != "weather" || m.Nav.route() != "Daily forecast") {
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
			l.row(1, "Time zone", fallback(m.Day.Zone, "Automatic"), "Time zone")
			l.row(2, "Native clock face", m.Day.Face, "Clock face")
			l.row(3, "Idle display", "Sleep and wake", "Idle display")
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
		l.text(c, h/2-57, 30, ink, 630, true, m.Nav.Sheet+"?")
		v.button(c-287, h/2+25, 266, "Keep", "Back")
		v.key(c+21, h/2+23, 266, "Confirm", "Confirm", red)
	}
}
func (l dayLayout) weather(m Model) {
	a := m.Day.Weather
	switch m.Nav.route() {
	case "Weather settings":
		l.row(0, "Conditions", fallback(a.Entity, "Choose entity"), "Weather entity")
		l.row(1, "Forecast", fallback(a.Forecast, "Choose entity"), "Forecast entity")
		l.row(2, "Weather warnings", state(a.Alerts), "Weather alerts")
		l.pair(322, "Dashboard display", "Weather display", "Idle weather", "Saver weather")
		l.label(425, 19, secondary, false, "Location and units follow Home Assistant")
		l.button(l.c-155, l.y+480, 310, "Refresh entities", "Refresh weather")
	case "Daily forecast":
		if a.DayCount == 0 {
			l.label(216, 28, secondary, true, "No daily forecast available")
		}
		for i, d := range a.Days[:a.DayCount] {
			if i < m.Nav.Offset || i >= m.Nav.Offset+4 {
				continue
			}
			y := l.y + 44 + (i-m.Nav.Offset)*105
			l.box(l.x, y-44, l.w, 88, 29, white, .45, false)
			l.text(l.x+85, y, 22, ink, 135, true, d.Date)
			l.sky(l.x+199, y, 1, d.Condition)
			l.text(l.c, y, 21, secondary, l.w-480, false, skyName(d.Condition))
			l.text(l.x+l.w-122, y, 21, ink, 224, true, "High "+fallback(d.High, "--")+"   Low "+fallback(d.Low, "--"))
		}
		l.label(438, 19, ink, true, fallback(a.Forecast, "Daily forecast"))
		l.label(472, 19, ink, false, choose(a.State == "Stale", "Stale conditions - forecast age unknown", "Forecast age unknown"))
		l.pages(m, a.DayCount)
	case "Radar":
		if a.Radar != nil {
			draw.Draw(l.RGBA, image.Rect(l.c-320, l.y+8, l.c+320, l.y+368), a.Radar, a.Radar.Bounds().Min, draw.Over)
		}
		l.label(405, 19, ink, true, a.RadarStatus)
		l.label(444, 17, secondary, false, a.Credit)
		l.button(l.c-185, l.y+492, 370, "Open native radar controls", "Radar options")
	case "Warning":
		if a.WarningID == "" {
			l.label(207, 28, secondary, true, "Warning no longer active")
			return
		}
		l.label(52, 31, red, true, a.Warning)
		l.label(108, 21, ink, true, a.Headline)
		l.label(153, 19, secondary, false, a.Area)
		lines := wrap(a.Instruction, l.w/13)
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
		l.pair(498, "Radar", "Radar", "Dismiss warning", "Dismiss warning")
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
		l.pair(427, "Native timer options", "Timer options", "Alert sounds", "Alert sounds")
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
		if a.ID != "" && a != t.Original {
			entry += "   /   Save changes before editing sounds"
		}
		l.label(321, 18, secondary, false, entry)
		l.pair(351, "Repeat   /   "+a.Repeat(), "Repeat", choose(a.Enabled, "Enabled", "Disabled"), "Enabled")
		l.pair(429, "Volume   /   "+a.Volume, "Volume", fmt.Sprintf("Snooze   /   %d min", a.Snooze), "Snooze length")
		if a.ID != "" {
			l.button(l.x, l.y+510, l.w/3-10, "Delete", "Delete alarm")
			l.button(l.x+l.w/3, l.y+510, l.w/3-10, "Sound and dawn", choose(a == t.Original, "Alarm options", ""))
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
	q := m.Tools.Inbox
	if m.Nav.route() == "Details" {
		for _, n := range q.items[:q.count] {
			if n.id() != m.Tools.SelectedNotice {
				continue
			}
			l.label(71, 24, violet, true, n.source+"   /   "+n.state())
			l.label(145, 32, ink, true, n.title)
			l.paragraph(n.body, 222)
			if n.pending() {
				l.pair(487, "Acknowledge", choose(n.acknowledged, "", "Ack/"+n.id()), "Dismiss", "Dismiss/"+n.id())
			}
			return
		}
		l.label(225, 22, secondary, false, "Notification expired")
		return
	}
	if q.count == 0 {
		l.label(231, 29, secondary, true, "No notifications")
	}
	for i, n := range q.items[:q.count] {
		if i < m.Nav.Offset || i >= m.Nav.Offset+4 {
			continue
		}
		y := l.y + (i-m.Nav.Offset)*117
		l.panel(l.x, y, l.w, 102, 28)
		w := l.w - 342
		l.text(l.x+w/2, y+34, 22, ink, w-24, true, n.title)
		l.text(l.x+w/2, y+71, 17, choose(n.kind == urgent && n.pending(), red, secondary), w-20, false, n.source+"   /   "+n.state())
		l.hit(l.x, y, w, 102, "View/"+n.id())
		if n.pending() {
			if !n.acknowledged {
				l.button(l.x+w, y+20, 174, "Acknowledge", "Ack/"+n.id())
			}
			l.button(l.x+w+185, y+20, 142, "Dismiss", "Dismiss/"+n.id())
		} else {
			l.text(l.x+w+160, y+50, 19, secondary, 280, false, n.at.Format("Mon 15:04"))
		}
	}
	l.button(l.c-145, l.y+503, 290, "Alert settings", "Alert sounds")
	l.pages(m, q.count)
}
