package glass

import (
	"fmt"
	"math"
	"time"
)

// Marks are local drawings. Unknown identifiers get a neutral placeholder.
func (c canvas) mark(x, y int, id string, n int) {
	l := func(a, b, u, v int) { c.line(x+a, y+b, x+u, y+v, 3, n) }
	dot := func(a, b, r int) { c.box(x+a-r, y+b-r, 2*r, 2*r, r, n, 1, false) }
	ring := func(a, b, r int) { dot(a, b, r); c.box(x+a-r+3, y+b-r+3, 2*r-6, 2*r-6, r-3, 0xe4e8ff, 1, false) }
	switch id {
	case "cat":
		l(-14, -5, -15, -17)
		l(-15, -17, -5, -10)
		l(14, -5, 15, -17)
		l(15, -17, 5, -10)
		ring(0, 2, 15)
		dot(-6, 1, 2)
		dot(6, 1, 2)
		l(-2, 7, 2, 7)
	case "bulb":
		ring(0, -5, 12)
		l(-5, 10, 5, 10)
		l(-3, 15, 3, 15)
	case "sun":
		ring(0, 0, 10)
		for k := range 8 {
			a := float64(k) * math.Pi / 4
			dot(int(17*math.Cos(a)), int(17*math.Sin(a)), 2)
		}
	case "cloud":
		dot(-10, 3, 8)
		dot(0, -3, 12)
		dot(11, 3, 8)
		c.box(x-11, y, 22, 11, 3, n, 1, false)
	case "washer", "date":
		c.box(x-16, y-17, 32, 34, 6, n, 1, false)
		c.box(x-13, y-10, 26, 24, 3, 0xf3f5fc, 1, false)
		if id == "washer" {
			ring(0, 2, 10)
		} else {
			c.text(x, y+2, 17, n, 26, true, "12")
		}
	case "box":
		l(-15, -8, 0, -15)
		l(0, -15, 15, -8)
		l(-15, -8, -15, 8)
		l(15, -8, 15, 8)
		for _, k := range []int{-1, 1} {
			l(15*k, -8, 0, 0)
			l(15*k, 8, 0, 16)
		}
		l(0, 0, 0, 16)
	case "bell":
		c.box(x-11, y-13, 22, 23, 11, n, 1, false)
		c.box(x-11, y-3, 22, 11, 2, n, 1, false)
		l(-14, 8, 14, 8)
		dot(0, 13, 3)
		dot(0, -13, 3)
	case "note":
		l(-7, 9, -7, -11)
		l(-7, -11, 12, -15)
		l(12, -15, 12, 6)
		dot(-11, 10, 6)
		dot(8, 7, 6)
	case "lens":
		ring(-4, -4, 12)
		l(5, 5, 16, 16)
	default:
		c.text(x, y, 24, secondary, 42, true, "?")
	}
}
func (v *View) button(x, y, w int, title, action string) {
	v.panel(x, y, w, 62, 25)
	n := violet
	if action != "" {
		v.hit(x, y, w, 62, action)
	} else {
		n = secondary
	}
	v.text(x+w/2, y+31, 18, n, w-18, true, title)
}
func (c canvas) availability(x, y int, on bool, s string) {
	n := secondary
	if on {
		n = green
	}
	c.box(x-74, y-5, 10, 10, 5, n, 1, false)
	c.text(x+7, y, 17, n, 140, false, s)
}
func (c canvas) freshness(x, y int, stale bool, s string) {
	n := secondary
	if stale {
		s = "Offline / last known " + s
		n = amber
	}
	c.text(x, y, 18, n, 315, false, s)
}
func (c canvas) progress(x, y, w, value, n int) {
	c.box(x, y, w, 12, 6, white, .8, false)
	if value > 0 {
		c.box(x, y, max(12, w*min(100, value)/100), 12, 6, n, 1, false)
	}
}
func (c canvas) gauge(x, y, value, n int) {
	for i := range 270 {
		a := float64(i+135) * math.Pi / 180
		t := white
		if i*100 < 270*value {
			t = n
		}
		c.box(x+int(43*math.Cos(a))-4, y+int(43*math.Sin(a))-4, 8, 8, 4, t, 1, false)
	}
	c.text(x, y, 23, ink, 78, true, fmt.Sprintf("%d%%", value))
}
func (c canvas) metric(x, y int, title string, value, n int) {
	c.panel(x, y, 329, 149, 31)
	c.gauge(x+73, y+77, value, n)
	c.text(x+207, y+57, 20, ink, 174, true, title)
	c.progress(x+136, y+91, 151, value, n)
}
func (c canvas) activityRow(x, y int, stamp, s string) {
	c.text(x, y, 17, secondary, 101, false, stamp)
	c.text(x+219, y, 18, ink, 315, false, s)
}
func (c canvas) statusCard(x, y, w int, title, body string) {
	c.panel(x, y, w, 132, 32)
	c.text(x+w/2, y+29, 23, ink, w-25, true, title)
	c.text(x+w/2, y+67, 19, secondary, w-25, false, body)
}
func (c canvas) message(s string, failed bool) {
	n := secondary
	if failed {
		n = red
	}
	c.panel(325, 290, 630, 137, 38)
	c.text(640, 358, 24, n, 580, true, s)
}
func (c canvas) toggle(x, y int, on bool) {
	n := secondary
	offset := 4
	if on {
		n = violet
		offset = 32
	}
	c.box(x, y, 60, 32, 16, n, 1, false)
	c.box(x+offset, y+4, 24, 24, 12, white, 1, false)
}
func (v *View) settings(m Model) {
	v.button(173, 247, 526, "Wi-Fi, display, HA and pipeline", "Device settings")
	v.button(720, 247, 380, "System information", "System")
	v.button(173, 330, 526, "Enrollment and recovery", "Enrollment")
	v.button(720, 330, 380, "Microphone switch", "Microphone")
	v.button(173, 413, 526, "Reduced motion", "Motion")
	v.toggle(595, 428, m.Reduced)
	v.button(720, 413, 380, fmt.Sprintf("Active target  /  %d Hz", m.rate()), "Quality")
	note := "Pulse enabled"
	if m.Management.Config.Indicator != "pulse" || m.Reduced {
		note = "Static presentation"
	}
	v.text(640, 569, 17, secondary, 900, false, note+"   /   Local preferences reset on restart")
	if m.Demo.Enabled {
		v.button(173, 489, 526, "Reload synthetic notifications", "Reload")
		v.button(720, 489, 380, map[bool]string{true: "Restore demo connection", false: "Simulate app offline"}[m.Demo.Stale], "Stale")
	}
}
func (v *View) header(m Model, now time.Time) {
	_, k := m.Demo.pending("")
	if m.Day != nil {
		_, k = m.Tools.Inbox.pending("")
	}
	v.panel(858, 29, 68, 62, 23)
	v.mark(890, 60, "bell", ink)
	v.hit(858, 29, 68, 62, "Notifications")
	if k > 0 {
		v.box(902, 21, 32, 30, 15, violet, 1, false)
		v.text(918, 36, 17, white, 30, true, fmt.Sprint(k))
	}
	if m.Demo.Enabled && m.Day == nil {
		v.text(320, 60, 16, secondary, 137, true, "SYNTHETIC")
		if m.Phase != "" && m.Phase != "Error" && m.Page != "" && m.Page != "Conversation" && m.Voice && m.Known && !m.Muted {
			v.button(616, 29, 215, "Stop voice", "Cancel voice")
		} else if n := m.bannerAt(now); n.key != 0 {
			v.panel(404, 29, 428, 62, 24)
			v.hit(404, 29, 428, 62, "Notifications")
			label := "New"
			color := violet
			if n.kind == urgent {
				label = "Urgent"
				color = red
			}
			v.text(618, 60, 18, color, 403, true, label+"  /  "+n.title)
		}
	}
}
func (v *View) ambient(m Model) {
	n, k := m.Demo.pending("")
	a, _ := lookup(n.source)
	v.panel(61, 405, 374, 89, 31)
	v.mark(99, 449, a.icon, violet)
	v.text(241, 433, 19, ink, 224, true, n.title)
	s := a.name
	if m.Demo.Stale {
		s += " / stale"
	}
	v.text(241, 468, 17, secondary, 221, false, s)
	v.hit(61, 405, 300, 89, a.id)
	label := ">"
	if k > 1 {
		label = fmt.Sprintf("+%d", k-1)
	}
	v.text(398, 449, 20, violet, 62, true, label)
	v.hit(361, 405, 74, 89, "Notifications")
}
func (v *View) notificationCard(n notice, y int) {
	a, _ := lookup(n.source)
	v.panel(58, y, 1164, 115, 34)
	v.mark(111, y+57, a.icon, violet)
	v.text(331, y+36, 21, ink, 360, true, a.name+"  /  "+n.title)
	v.text(331, y+79, 17, secondary, 370, false, n.body)
	v.hit(58, y, 478, 115, a.id)
	severity := []string{"Routine", "Banner", "Urgent"}[n.kind]
	v.text(660, y+36, 17, secondary, 225, false, n.at.Format("3:04 PM")+"  /  "+severity)
	v.text(660, y+78, 18, violet, 232, true, n.state())
	if n.pending() {
		if !n.acknowledged {
			v.button(796, y+26, 212, "Acknowledge", "Ack/"+n.id())
		}
		v.button(1025, y+26, 168, "Dismiss", "Dismiss/"+n.id())
	}
}
func (v *View) center(m Model) {
	d := m.Demo
	_, k := d.pending("")
	v.text(296, 146, 30, ink, 465, true, fmt.Sprintf("Notifications  /  %d pending", k))
	if d.Enabled {
		v.freshness(680, 146, d.Stale, "Demo snapshot")
	}
	if d.offset > 0 {
		v.button(889, 114, 147, "Previous", "Previous")
	}
	if d.offset+3 < d.count {
		v.button(1053, 114, 147, "Next", "Next")
	}
	if d.count == 0 {
		v.message("No notifications", false)
		if d.Enabled {
			v.button(475, 455, 330, "Load demo events", "Load demo")
		}
		return
	}
	for i, n := range d.items[d.offset:min(d.count, d.offset+3)] {
		v.notificationCard(n, 195+134*i)
	}
}
func (v *View) apps(m Model) {
	portrait := v.Rect.Dx() == H
	cols, startX, startY, dx, dy := 6, 43, 192, 201, 208
	if portrait {
		cols, startX, startY, dx, dy = 3, 38, 170, 244, 222
	}
	items := m.tiles()
	first := min(m.Launcher*12, (len(items)-1)/12*12)
	v.text(v.Rect.Dx()/2, startY-52, 32, ink, 400, true, "EVE Apps")
	if first > 0 {
		v.button(44, startY-88, 154, "Previous", "Earlier apps")
	}
	if first+12 < len(items) {
		v.button(v.Rect.Dx()-198, startY-88, 154, "Next", "More apps")
	}
	for i, a := range items[first:min(first+12, len(items))] {
		x, y := startX+i%cols*dx, startY+i/cols*dy
		w := dx - 16
		c := x + w/2
		v.panel(x, y, w, 191, 38)
		n := secondary
		if a.enabled {
			n = violet
			v.hit(x, y, w, 191, a.id)
		}
		v.panel(c-36, y+18, 72, 69, 24)
		if a.icon == "Settings" {
			v.icon(c, y+52, n, "Settings")
		} else if a.icon == "clock" || a.icon == "timer" {
			v.dial(c, y+52, n, a.icon == "timer")
		} else if a.icon == "wave" {
			for k, h := range []int{12, 25, 38, 22, 12} {
				v.box(c-20+9*k, y+52-h/2, 5, h, 2, n, 1, false)
			}
		} else {
			v.mark(c, y+52, a.icon, n)
		}
		v.text(c, y+116, 22, ink, w-14, true, a.name)
		v.availability(c, y+155, a.enabled && a.status != "Stale", a.status)
		if _, k := m.Demo.pending(a.id); k > 0 {
			v.box(x+w-44, y+14, 34, 34, 17, violet, 1, false)
			v.text(x+w-27, y+31, 17, white, 31, true, fmt.Sprint(k))
		}
	}
}
func (v *View) appPage(m Model) bool {
	switch m.Page {
	case "Notifications":
		v.center(m)
	case "Apps":
		v.apps(m)
	case "Settings", "Enrollment", "System", "Recovery", "Microphone":
		return false
	default:
		a, ok := lookup(m.Page)
		if !ok || !a.demo || !m.Demo.Enabled {
			v.message("App unavailable", true)
			return true
		}
		v.button(65, 119, 135, "< Back", "Back")
		v.mark(487, 151, a.icon, violet)
		v.text(649, 151, 30, ink, 277, true, a.name)
		v.freshness(1022, 151, m.Demo.Stale, "10:54 AM")
		if a.id == "litter" {
			v.litter(m.Demo)
		} else {
			v.statusCard(303, 269, 674, a.name, a.status+"  /  Synthetic example")
		}
	}
	return true
}
func (v *View) litter(d Demo) {
	n := d.drawer()
	if n.key == 0 {
		v.message("No demo snapshot", false)
		v.button(455, 455, 370, "Load demo events", "Load demo")
		return
	}
	value := 100
	label := "Waste drawer full"
	tone := amber
	if n.resolved {
		value = 0
		label = "Resolved  /  Drawer empty"
		tone = green
	}
	v.statusCard(64, 216, 425, "Litter-Robot 4", "Laundry Room")
	v.availability(277, 324, !d.Stale, map[bool]string{true: "Offline", false: "Demo online"}[d.Stale])
	v.metric(522, 204, "Waste drawer", value, tone)
	v.metric(879, 204, "Litter level", 76, violet)
	v.panel(64, 376, 581, 223, 37)
	v.text(354, 413, 22, ink, 450, true, "Activity")
	v.activityRow(160, 460, "10:52 AM", "Drawer reached capacity")
	v.activityRow(160, 507, "10:46 AM", "Last cleaning cycle")
	v.activityRow(160, 554, "10:41 AM", "Visit recorded")
	v.panel(664, 376, 544, 223, 37)
	v.text(936, 418, 22, tone, 500, true, label)
	v.text(936, 461, 18, secondary, 487, false, "Notification  /  "+n.state())
	v.button(682, 505, 240, "Cycle unavailable", "")
	if !n.resolved && !d.Stale {
		v.button(940, 505, 248, "Simulate empty", "Resolve")
	} else {
		v.button(940, 505, 248, "Notifications", "Notifications")
	}
}
