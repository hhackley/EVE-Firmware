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
	return W / 2, 326
}

const OrbWidth, OrbHeight = 380, 356

// AnimationBounds encloses every moving sample, including antialiasing.
func AnimationBounds(p bool) image.Rectangle {
	x, y := orbCenter(p)
	return rect(x-OrbWidth/2, y-OrbHeight/2, OrbWidth, OrbHeight)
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
	c.drawVeil(r, radius, false)
}

// The primary cards get a deeper white top edge and a soft, offset shadow.
// Keep this in the cached shell, outside the Orb's animation path.
func (c canvas) cardGlass(r image.Rectangle, radius int) {
	c.drawVeil(r, radius, true)
}

func (c canvas) drawVeil(r image.Rectangle, radius int, card bool) {
	if pilotBuild {
		defer measureDraw("Veil")()
	}
	w, h := r.Dx(), r.Dy()
	pad := choose(card, 14, 1)
	for j := -1; j < h+8+pad; j++ {
		if pilotBuild && j&15 == 0 && interrupted() {
			return
		}
		// Beyond the two-pixel rim the white wash is constant across a row.
		t := float64(j) / float64(h)
		wash := .18 + .15*sq(1-t)
		if card {
			wash = .23 + .27*sq(1-t)
		}
		for i := -pad; i < w+pad; i++ {
			if pilotBuild && i == radius && w > 2*radius && j >= 2 && j < h-2 && r.In(c.Rect) {
				at := c.PixOffset(r.Min.X+i, r.Min.Y+j)
				row := c.Pix[at : at+4*(w-2*radius)]
				for len(row) > 0 {
					for k := range 3 {
						b := float64(row[k])
						row[k] = byte(b + (255-b)*wash + .5)
					}
					row = row[4:]
				}
				i = w - radius - 1
				continue
			}
			d := edge(i, j, w, h, radius)
			x, y := r.Min.X+i, r.Min.Y+j

			if d > .5 {
				if card {
					if d < 16 {
						c.blend(x, y, col(0x55428e), .12*sq(1-d/16)*clip(t+.1))
					}
				} else if j >= h && d < 9 && i >= radius && i < w-radius {
					c.blend(x, y, col(0x514387), .045*sq(1-d/9)*clip(float64(min(i-radius, w-radius-i))/32))
				}
				continue
			}
			light := wash + .46*clip(d+1.7)*(1-.65*t)
			c.blend(x, y, col(white), light*clip(.5-d))
		}
	}
}

func (c canvas) primaryBase(k layerKey) {
	w, h := c.Rect.Dx(), c.Rect.Dy()
	if k.layout == launcherShell {
		c.ring(64, 54, 27, 3, white)
		c.ring(61, 56, 23, 2, white)
	} else {
		c.orb(65, 54, 34)
	}
	c.text(154, 54, 36, ink, 110, true, "EVE")
	for _, cx := range []int{w - 66, w - 142, w - 218} {
		c.cardGlass(rect(cx-32, 22, 64, 64), 32)
	}
	if k.layout == launcherShell {
		c.launcherBase(k)
		return
	}
	if k.cards == 0 {
		c.cardGlass(rect(w/2-choose(k.portrait, 364, 424), h-162, choose(k.portrait, 728, 848), 124), 46)
	}
	x, y := orbCenter(k.portrait)
	if !pilotBuild {
		c.orb(x, y, 194)
	} else {
		c.pilotOrb(k, x, y)
	}
	if k.cards > 0 {
		for i := range k.cards {
			c.cardGlass(homeTile(i, k.cards, k.portrait), 32)
		}
	} else if k.portrait {
		c.cardGlass(rect(34, 766, 356, 288), 36)
		c.cardGlass(rect(410, 766, 356, 288), 36)
	} else {
		c.cardGlass(rect(42, 225, 404, 168), 40)
		c.cardGlass(rect(882, 152, 356, 360), 40)
	}
}

func (v *View) primary(m Model, now time.Time, level float64) *View {
	p := m.Portrait
	w, h := choose(p, H, W), choose(p, W, H)
	v.resize(w, h)
	key := layerKey{portrait: p, layout: homeShell, field: v.field}
	var shortcuts []symbol
	if m.Page == "" {
		shortcuts = m.homeShortcuts()
		key.cards = len(shortcuts)
	}
	var items []tile
	first, total := 0, 0
	if m.Page == "Apps" {
		items = m.tiles()
		total = len(items)
		first = launcherPage(m.Launcher, total) * appsPerPage
		items = items[first:min(first+appsPerPage, len(items))]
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
	// A landscape notification casts a shadow over the upper rim.
	if tick && !p {
		n, _ := m.Tools.Inbox.pending("")
		if m.bannerAt(now).key != 0 || m.bulletinTitle(now) != "" || m.Day != nil && n.kind == urgent {
			tick = false
		}
	}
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
	if !pilotBuild || key.layout != launcherShell || m.FrameActive() || !v.pilotLayer(key) {
		layers.Lock()
		src := layers.load(key)
		if !tick {
			copy(v.Pix, src.Pix)
		}
		if m.FrameActive() {
			r := AnimationBounds(p)
			if status == "Success" {
				x, y := orbCenter(p)
				r = rect(x-112, y-112, 224, 224)
			} else {
				src = layers.base
			}
			for y := r.Min.Y; y < r.Max.Y; y++ {
				pad := max(0, 124-y)
				at := v.PixOffset(r.Min.X+pad, y)
				end := at + 4*(r.Dx()-2*pad)
				copy(v.Pix[at:end], src.Pix[at:end])
			}
		}
		layers.Unlock()
	}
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
	if m.Page == "" {
		v.home(m, now, status, level, shortcuts)
		return v
	}
	v.icon(w-66, 54, ink, "Settings")
	v.hit(w-98, 22, 64, 64, "Settings")
	v.icon(w-142, 54, ink, "Link")
	v.hit(w-174, 22, 64, 64, "System")
	if m.Page == "Apps" {
		v.launcher(m, items, first, total)
		return v
	}
	for i, a := range []string{"Conversation", "Home", "Apps", "Settings"} {
		step := choose(p, 176, 204)
		x := w/2 + (2*i-3)*step/2
		n := ink
		if m.Page == a {
			v.box(x-step/2+6, h-152, step-12, 104, 36, white, .74, false)
			v.box(x-17, h-58, 34, 5, 3, accent, .8, false)
			n = accent
		}
		v.icon(x, h-122, n, a)
		v.text(x, h-81, 21, n, step-12, n == accent, a)
		v.hit(x-step/2, h-154, step, 108, a)
	}
	v.drawAssistant(m, status, now, level)
	x, y := orbCenter(p)
	label := status
	if status == "Follow-up listening" {
		label = "Follow-up window"
	}
	v.text(x, y+204, choose(status == "Confirm on a private device", 24, 30), ink, 410, false, label)
	y -= choose(p, 0, 17)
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
	v.conversation(m, now)
	return v
}

func (v *View) drawAssistant(m Model, status string, now time.Time, level float64) {
	x, y := orbCenter(m.Portrait)
	if status == "Microphone muted" || status == "Offline" || status == "Voice unavailable" {
		v.box(x-182, y-174, 364, 348, 174, 0xbec6dc, .76, false)
	}
	if m.Prefs.Native && m.Voice && !m.Muted {
		v.hit(x-155, y-155, 310, 310, "Talk")
	}
	v.activity(status, m, now, level)
}

func (v *View) conversation(m Model, now time.Time) {
	p := m.Portrait
	v.primaryClock(m, now, choose(p, 400, 244), choose(p, 142, 293))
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
}

func (v *View) drawClock(p bool, cx, cy int, clock, date string) {
	v.text(cx, cy, choose(p, 68, 72), ink, 378, false, clock)
	v.text(cx, cy+58, 24, mutedInk, 380, false, date)
}
