package glass

import (
	"image"
	"math"
	"strconv"
)

// Home stays in the first position on every page. Offsets count apps only.
const appsPerPage = 10

func launcherPage(page, total int) int {
	return max(0, min(page, (total-1)/appsPerPage))
}

// A route can open an explanation even when its source isn't available.
func (a tile) quiet() bool {
	return !a.enabled || a.status == "Unavailable" || a.status == "Offline" || a.status == "Stale" || a.status == ""
}

func launcherRect(i, count int, p bool) image.Rectangle {
	w, cols, step, h, top := W, 6, 184, 160, 318
	if p {
		w, cols, step, h, top = H, 4, 188, 185, 498
	}
	rows := (count + cols - 1) / cols
	cols = (count + rows - 1) / rows
	row := i / cols
	n := min(cols, count-row*cols)
	top += (choose(p, 3, 2) - rows) * (h + 16) / 2
	return rect((w-step*n)/2+i%cols*step+9, top+row*(h+16), step-18, h)
}

func launcherStatus(p bool) image.Rectangle {
	if p {
		return rect(34, 368, 732, 102)
	}
	return rect(887, 104, 340, 184)
}

func (c canvas) launcherBase(k layerKey) {
	p := k.portrait
	w, h := c.Rect.Dx(), c.Rect.Dy()
	cx, cy := choose(p, 557, 640), choose(p, 220, 156)
	// A static crest in the cached layer. No audio sampling or animation loop.
	radius := choose(p, 142, 154)
	if !pilotBuild || !c.pilotCrest(k, cx, cy, radius) {
		c.orb(cx, cy, radius)
	}
	span := radius * 2 / 3
	for i := -span; i <= span; i++ {
		u := float64(i) / float64(span)
		for k := range 2 {
			y := float64(cy) + 19*math.Sin(3.7*u+float64(k)*.8)*(1-u*u)
			for j := -4; j <= 4; j++ {
				py := int(y) + j
				c.blend(cx+i, py, col(white), (.88-.49*float64(k))*(1-u*u)*glow((float64(py)-y)/1.8, 0))
			}
		}
	}
	x, y := choose(p, 65, 95), choose(p, 160, 155)
	c.aligned(x, y, 60, homeInk, 300, false, "EVE", true)
	c.aligned(x, y+56, 27, homeInk, 324, false, "Your local assistant", true)
	for i, height := range []int{8, 14, 10, 20, 14, 32, 18, 44, 25, 11, 21, 30, 17, 9, 14, 8} {
		c.box(x+3+i*12, y+110-height/2, 5, height, 2, white, .93, false)
	}
	c.cardGlass(launcherStatus(p), 36)
	for i := range k.cards + 1 {
		r := launcherRect(i, k.cards+1, p)
		// A narrow cool shadow just below the glass lip.
		c.box(r.Min.X+2, r.Min.Y+5, r.Dx()-4, r.Dy()-2, 33, 0x52418d, .075, false)
		c.cardGlass(r, 34)
	}
	c.cardGlass(rect(w/2-choose(p, 202, 241), h-104, choose(p, 404, 482), 76), 38)
}

func (v *View) launcher(m Model, items []tile, first, total int) {
	p := m.Portrait
	w, h := v.Rect.Dx(), v.Rect.Dy()
	v.launcherSummary(m)
	v.launcherTile(tile{"Home", "Home", "Available", true}, launcherRect(0, len(items)+1, p), m)
	for i, a := range items {
		v.launcherTile(a, launcherRect(i+1, len(items)+1, p), m)
	}
	v.launcherFooter(m, first, total, w, h)
}

func (v *View) launcherSummary(m Model) {
	p := m.Portrait
	r := launcherStatus(p)
	mic := choose(m.Muted, "Muted", choose(m.Known, "Unmuted", "Unknown"))
	voice := choose(m.Voice && m.Known && !m.Muted, "Available", "Unavailable")
	if m.Phase != "" && m.Known && m.Voice && !m.Muted {
		voice = m.Status()
		if voice == "Confirm on a private device" {
			voice = "Awaiting approval"
		}
	}
	for i, s := range [][2]string{{"Core", fallback(string(m.Management.State), "Disabled")}, {"Assistant", voice}, {"Microphone", mic}} {
		if p {
			x := r.Min.X + (2*i+1)*r.Dx()/6
			if i > 0 {
				v.box(x-r.Dx()/6, r.Min.Y+20, 2, 62, 1, white, .62, false)
			}
			v.text(x, r.Min.Y+30, 18, secondary, 210, false, s[0])
			v.text(x, r.Min.Y+67, 23, homeInk, 210, true, s[1])
		} else {
			y := r.Min.Y + 38 + i*54
			if i > 0 {
				v.box(r.Min.X+24, y-27, r.Dx()-48, 2, 1, white, .7, false)
			}
			v.icon(r.Min.X+36, y, mutedInk, []string{"Link", "Conversation", "Microphone"}[i])
			if i == 2 && m.Muted {
				v.line(r.Min.X+20, y-16, r.Min.X+52, y+16, 3, red)
			}
			v.aligned(r.Min.X+65, y, 18, secondary, 109, false, s[0], true)
			v.text(r.Max.X-86, y, 19, homeInk, 145, true, s[1])
		}
	}
}
func (v *View) launcherFooter(m Model, first, total, w, h int) {
	p := m.Portrait
	pages := (total + appsPerPage - 1) / appsPerPage
	if pages > 1 {
		for i := range pages {
			cx := w/2 + (2*i-pages+1)*13
			selected := first/appsPerPage == i
			width := choose(selected, 22, 10)
			v.box(cx-width/2, h-129, width, 10, 5, choose(selected, accent, white), 1, false)
		}
	}
	if first > 0 {
		v.button(34, h-97, 142, "Previous", "Earlier apps")
	}
	if first+appsPerPage < total {
		v.button(w-176, h-97, 142, "Next", "More apps")
	}
	cx, cy := w/2, h-66
	half := choose(p, 202, 241)
	active := m.Phase != "" && m.Phase != "Error" && m.Phase != "Success" && m.Known && m.Voice && !m.Muted
	if active {
		v.well(rect(cx+half-154, cy-31, 146, 62), 31, 0x9475f6, accent)
		v.text(cx+half-81, cy, 20, white, 120, true, "Stop voice")
		v.hit(cx+half-154, cy-31, 146, 62, "Cancel voice")
	}
	width := 2*half - choose(active, 154, 0)
	v.icon(cx-half+choose(active, 35, 64), cy, accent, choose(m.Muted || !m.Voice || !m.Known, "Conversation", "Microphone"))
	v.text(cx-half+width/2+24, cy, 24, homeInk, width-76, false, choose(active, "Conversation", "Open conversation"))
	v.hit(cx-half, cy-38, width, 76, "Conversation")
}

func (v *View) launcherTile(a tile, r image.Rectangle, m Model) {
	x, y := r.Min.X+r.Dx()/2, r.Min.Y
	quiet := a.quiet()
	detail := a.status != "Available" && a.status != "Device"
	size := choose(m.Portrait, 108, 96)
	if detail {
		size -= 12
	}
	if quiet {
		size -= 18
	}
	cy := y + r.Dy()/2 - choose(detail, 27, 18)
	for _, s := range symbols {
		if s.id != a.id && "Open "+s.id != a.id {
			continue
		}
		switch s.id {
		case "media":
			s.id = "music"
		case "clock":
			s.tone = iris
		case "alarms":
			s.tone = pink
		}
		if s.id == "weather" && !quiet && m.Day != nil && m.Day.Weather.Title != "" {
			v.well(rect(x-size/2, cy-size/2, size, size), size/3, 0xa3d9ff, 0x496edc)
			if m.Day.Weather.Title == "partly cloudy" {
				v.well(rect(x-3, cy-24, 34, 34), 17, 0xffe396, 0xffa234)
				v.well(rect(x-22, cy-12, 31, 31), 15, white, 0xd7e1ff)
				v.well(rect(x-30, cy+1, 55, 22), 11, white, 0xb3c6ff)
			} else {
				v.sky(x, cy, 1, m.Day.Weather.Title)
			}
		} else {
			v.symbolAt(s, x, cy, size)
		}
		if quiet {
			v.box(x-size/2, cy-size/2, size, size, size/3, frost, .48, false)
		}
		break
	}
	if a.enabled || a.id == "litter" {
		v.hit(r.Min.X, y, r.Dx(), r.Dy(), a.id)
	}
	v.text(x, r.Max.Y-choose(detail, 47, 27), choose(quiet, 20, 22), choose(quiet, mutedInk, ink), r.Dx()-12, false, a.name)
	if detail {
		v.text(x, r.Max.Y-20, 17, secondary, r.Dx()-14, false, fallback(a.status, "Unavailable"))
	}
	if _, n := m.Demo.pending(a.id); n > 0 {
		v.box(r.Max.X-43, y+12, 32, 32, 16, accent, 1, false)
		v.text(r.Max.X-27, y+28, 17, white, 30, true, strconv.Itoa(n))
	}
}
