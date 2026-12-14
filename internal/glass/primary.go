package glass

import (
	"image"
	"strconv"
	"time"
)

// OrbOnly reports that the last Draw changed only AnimationBounds.
func (v *View) OrbOnly() bool { return v.orbOnly }

func orbCenter(p bool) (int, int) {
	if p {
		return 400, 408
	}
	return 656, 273
}

// AnimationBounds encloses every moving sample, including antialiasing.
func AnimationBounds(p bool) image.Rectangle {
	x, y := orbCenter(p)
	return rect(x-112, y-112, 224, 224)
}

func homeField(m Model, t time.Time) fieldID {
	if t.IsZero() || m.Day != nil && !m.Day.ClockValid {
		return neutralField
	}
	switch h := t.Hour(); {
	case h < 5 || h >= 22:
		return night
	case h < 12:
		return dawn
	case h < 18:
		return daylight
	default:
		return dusk
	}
}

// Directional highlights over the underlying field, without a blur pass.
func (c canvas) veil(r image.Rectangle, radius int) {
	w, h := r.Dx(), r.Dy()
	for j := -1; j < h+9; j++ {
		for i := -1; i < w+1; i++ {
			d := edge(i, j, w, h, radius)
			x, y := r.Min.X+i, r.Min.Y+j
			t := float64(j) / float64(h)
			if d > .5 {
				if j >= h && d < 9 && i >= radius && i < w-radius {
					c.blend(x, y, col(0x514387), .045*sq(1-d/9)*clip(float64(min(i-radius, w-radius-i))/32))
				}
				continue
			}
			light := .18 + .15*sq(1-t) + .46*clip(d+1.7)*(1-.65*t)
			c.blend(x, y, col(white), light*clip(.5-d))
		}
	}
}

func (c canvas) primaryBase(k layerKey) {
	w, h := c.Rect.Dx(), c.Rect.Dy()
	c.orb(65, 54, 34)
	c.text(154, 54, 36, ink, 110, true, "EVE")
	c.veil(rect(w/2-choose(k.portrait, 364, 424), h-162, choose(k.portrait, 728, 848), 124), 46)
	if k.layout == launcherShell {
		for i := range k.cards {
			c.veil(tileRect(i, k.portrait), 32)
		}
		return
	}
	x, y := orbCenter(k.portrait)
	c.orb(x, y, 194)
	if k.portrait {
		c.veil(rect(34, 766, 360, 288), 36)
		c.veil(rect(408, 766, 358, 288), 36)
	} else {
		c.veil(rect(42, 237, 404, 154), 42)
		c.veil(rect(882, 138, 356, 390), 42)
	}
}

func (v *View) primary(m Model, now time.Time, level float64) *View {
	p := m.Portrait
	w, h := choose(p, H, W), choose(p, W, H)
	v.resize(w, h)
	key := layerKey{portrait: p, layout: homeShell, field: v.field}
	var items []tile
	first, total := 0, 0
	if m.Page == "Apps" {
		items = m.tiles()
		total = len(items)
		first = max(0, min(m.Launcher*12, (len(items)-1)/12*12))
		items = items[first:min(first+12, len(items))]
		key.layout, key.cards = launcherShell, len(items)
	}
	status := m.Status()
	if m.successAt(now) {
		status = "Success"
	}
	tick := m.FrameActive() && m == v.previous && !now.IsZero() &&
		now.Unix()/60 == v.lastDraw.Unix()/60 &&
		m.bannerAt(now) == m.bannerAt(v.lastDraw) &&
		m.successAt(now) == m.successAt(v.lastDraw) &&
		m.bulletinTitle(now) == m.bulletinTitle(v.lastDraw)
	v.orbOnly = tick
	if !tick {
		if m.Day == nil && !now.IsZero() {
			z := m.Management.Config.Zone
			if z != v.zone {
				v.zone = z
				v.location, _ = time.LoadLocation(z)
			}
			if z != "" && v.location != nil {
				now = now.In(v.location)
			}
		}
		key.field = homeField(m, now)
		if m.Day == nil && m.Management.Config.Zone != "" && v.location == nil {
			key.field = neutralField
		}
		v.field = key.field
	}
	layers.Lock()
	src := layers.load(key)
	if tick {
		r := AnimationBounds(p)
		for y := r.Min.Y; y < r.Max.Y; y++ {
			at := v.PixOffset(r.Min.X, y)
			copy(v.Pix[at:at+r.Dx()*4], src.Pix[at:at+r.Dx()*4])
		}
	} else {
		copy(v.Pix, src.Pix)
	}
	layers.Unlock()
	if tick {
		v.activity(status, m, now, level)
		return v
	}
	v.previous, v.lastDraw = m, now
	v.targets = v.targets[:0]
	if !p {
		v.header(m, now)
	} else {
		v.mark(582, 54, "bell", ink)
		v.hit(550, 22, 64, 64, "Notifications")
		if m.Day != nil {
			if _, count := m.Tools.Inbox.pending(""); count > 0 {
				v.box(591, 18, 30, 30, 15, violet, 1, false)
				v.text(606, 33, 16, white, 30, true, strconv.Itoa(count))
			}
		}
		if m.Demo.Enabled && m.Day == nil {
			v.text(286, 54, 16, ink, 148, true, "SYNTHETIC")
		}
	}
	v.icon(w-66, 54, ink, "Settings")
	v.hit(w-98, 22, 64, 64, "Settings")
	v.icon(w-142, 54, ink, "Link")
	v.hit(w-174, 22, 64, 64, "System")
	for i, a := range []string{"Conversation", "Home", "Apps", "Settings"} {
		step := choose(p, 176, 204)
		x := w/2 + (2*i-3)*step/2
		n := ink
		if m.Page == a || m.Page == "" && a == "Home" {
			v.box(x-step/2+6, h-152, step-12, 104, 36, white, .55, false)
			n = accent
		}
		v.icon(x, h-121, n, a)
		v.text(x, h-75, 20, n, step-12, true, a)
		v.hit(x-step/2, h-154, step, 108, a)
	}
	if m.Page == "Apps" {
		v.launcher(m, items, first, total)
		return v
	}
	x, y := orbCenter(p)
	if status == "Microphone muted" || status == "Offline" || status == "Voice unavailable" {
		v.box(x-182, y-174, 364, 348, 174, 0xbec6dc, .76, false)
	}
	v.activity(status, m, now, level)
	label := status
	if status == "Follow-up listening" {
		label = "Follow-up window"
	}
	v.text(x, y+204, choose(status == "Confirm on a private device", 23, 27), ink, 425, true, label)
	if status == "Success" {
		v.text(x, y+275, 21, ink, 350, false, "Action completed")
	} else if m.Known && m.Voice && !m.Muted {
		v.well(rect(x-84, y+238, 168, 74), 37, 0x7752da, 0x4124ad)
		if m.Phase == "" || m.Phase == "Error" {
			v.icon(x, y+275, white, "Microphone")
		} else {
			v.text(x, y+275, 23, white, 148, true, "Stop")
		}
		v.hit(x-84, y+238, 168, 74, "Talk")
	} else {
		v.text(x, y+275, 21, ink, 350, false, "Voice controls unavailable")
	}
	v.glances(m, now)
	return v
}

func (v *View) glances(m Model, now time.Time) {
	p := m.Portrait
	cfg := m.Management.Config
	cfg.Zone = ""
	clock, date := clockText(cfg, now)
	if m.Day != nil {
		clock, date = m.localTime(now)
	}
	cx, cy := choose(p, 400, 244), choose(p, 142, 293)
	v.text(cx, cy, choose(p, 56, 65), ink, 384, true, clock)
	v.text(cx, cy+57, 23, ink, 380, false, date)
	if m.Day != nil && m.Page == "" {
		v.hit(cx-190, cy-46, 380, 135, "clock")
	}
	if m.Page == "Conversation" {
		x, y := choose(p, 214, 244), choose(p, 853, 447)
		v.text(x, y, 28, ink, 340, true, "Voice conversation")
		v.text(x, y+45, 20, ink, 340, false, "No transcript on this display")
		if m.Known && m.Voice && !m.Muted && m.Phase != "Success" && !m.successAt(now) {
			hint := "Tap the microphone to talk"
			if m.Phase != "" && m.Phase != "Error" && m.Phase != "Success" {
				hint = "Tap Stop to interrupt"
			}
			v.text(x, y+86, 18, ink, 340, false, hint)
		}
		x, y = choose(p, 587, 1060), choose(p, 822, 218)
		v.icon(x, y, accent, "Microphone")
		v.text(x, y+61, 24, ink, 326, true, choose(m.Muted, "Microphone muted", choose(m.Known, "Microphone unmuted", "Microphone unknown")))
		v.text(x, y+108, 19, ink, 326, false, choose(m.Phase == "Confirm on a private device", "Awaiting approval", "Voice and privacy"))
		v.button(x-130, y+145, 260, "Microphone details", "Microphone")
		return
	} else {
		if m.Day != nil {
			v.dailyHome(m)
		} else if _, n := m.Demo.pending(""); n > 0 {
			v.ambient(m)
		}
		if b := m.Media; b.Active {
			x, y := choose(p, 214, 244), choose(p, 1006, 550)
			v.mark(x-138, y, "note", accent)
			v.text(x+18, y, 20, ink, 265, true, fallback(b.Title, b.Source))
			v.hit(x-170, y-33, 340, 66, "media")
		} else if p && m.Day == nil && !m.Demo.Enabled {
			v.text(214, 900, 21, ink, 322, false, "Weather unavailable")
		}
	}
	device := cfg.Name + " / " + cfg.Room
	if cfg.Name == "" {
		device = "No configuration"
	}
	state := fallback(string(m.Management.State), "Disabled")
	action := "System"
	if state == "Unenrolled" {
		device, action = "Administrator setup", "Enrollment"
	}
	title, value, route := "Smart home", "Unavailable", ""
	if houseEnabled(m) {
		title, value, route = "Smart home / Lab", m.House.Catalog.Status+" / "+strconv.Itoa(m.House.Catalog.Count)+" shared", "house"
		if key := m.House.Widgets[0]; key != "" {
			card := m.widget(key)
			title, value = card.title+" / Lab", card.value
		}
	}
	mic := choose(m.Muted, "Muted", choose(m.Known, "Unmuted", "Unknown"))
	for i, row := range [][3]string{{state, device, action}, {title, value, route}, {"Microphone", mic, "Microphone"}} {
		x, y := choose(p, 414, 888), choose(p, 814+i*96, 203+i*126)
		v.icon(x+42, y, accent, []string{"Link", "Home", "Microphone"}[i])
		if i == 2 && m.Muted {
			v.line(x+26, y-16, x+58, y+16, 4, red)
		}
		v.text(x+205, y-16, 22, ink, 260, true, row[0])
		v.text(x+205, y+18, 18, ink, 260, false, row[1])
		if row[2] != "" {
			v.hit(x, y-44, 344, 88, row[2])
		}
	}
}

func tileRect(i int, p bool) image.Rectangle {
	if p {
		return rect(38+i%3*245, 198+i/3*220, 232, 198)
	}
	return rect(43+i%6*201, 192+i/6*213, 185, 194)
}
func (v *View) launcher(m Model, items []tile, first, total int) {
	w := v.Rect.Dx()
	v.text(w/2, 137, 34, ink, 340, true, "Applications")
	if first > 0 {
		v.button(44, 106, 154, "Previous", "Earlier apps")
	}
	if first+12 < total {
		v.button(w-198, 106, 154, "Next", "More apps")
	}
	if m.Phase != "" && m.Phase != "Error" && m.Phase != "Success" && m.Voice && m.Known && !m.Muted && (!m.Demo.Enabled || m.Day != nil || m.Portrait) {
		v.button(choose(m.Portrait, 364, 566), 24, 180, "Stop voice", "Cancel voice")
	}
	for i, a := range items {
		r := tileRect(i, m.Portrait)
		x, y := r.Min.X+r.Dx()/2, r.Min.Y
		for _, s := range symbols {
			if s.id == a.id || "Open "+s.id == a.id {
				v.symbolAt(s, x, y+60, 78)
				break
			}
		}
		if a.enabled || a.id == "litter" {
			v.hit(r.Min.X, y, r.Dx(), r.Dy(), a.id)
		}
		if !a.enabled {
			v.box(x-41, y+19, 82, 82, 27, frost, .52, false)
		}
		v.text(x, y+128, 21, ink, r.Dx()-12, true, a.name)
		v.text(x, y+163, 17, ink, r.Dx()-10, false, fallback(a.status, "Unavailable"))
		if _, n := m.Demo.pending(a.id); n > 0 {
			v.box(r.Max.X-43, y+12, 32, 32, 16, accent, 1, false)
			v.text(r.Max.X-27, y+28, 17, white, 30, true, strconv.Itoa(n))
		}
	}
}
