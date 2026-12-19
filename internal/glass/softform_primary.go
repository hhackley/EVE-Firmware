//go:build linux && tsv01_pilot && payload && (eve_synthetic || eve_native) && !eve_glass_primary

package glass

import (
	"image"
	"image/draw"
	"slices"
	"strconv"
	"strings"
	"time"

	xd "golang.org/x/image/draw"
)

var primaryLayers [2][2]softLayerCache // orientation, then Home or Apps

var softAtlas [2]*image.RGBA
var launcherLoading [2]*ViewportTile

func (s *softScene) home(v *View, w, h int, now time.Time) {
	m := s.m
	p := m.Portrait
	clock, date := "--:--", "Waiting for clock"
	temp, condition, sky := "—", "Unavailable", ""
	if m.Day != nil {
		clock, date = m.localTime(now)
		if m.Day.ClockValid && !now.IsZero() {
			date = now.Format("Mon, Jan 2")
		}
		temp = fallback(m.Day.Weather.Temperature, temp)
		sky = m.Day.Weather.Title
		if sky != "" {
			condition = skyName(sky)
		} else {
			condition = fallback(m.Day.Weather.State, condition)
		}
	}
	x, y := 32, 202
	s.layer(rect(x, 126, choose(p, 378, 275), 154), struct {
		clock, date string
		enabled     bool
	}{clock, date, m.Day != nil}, func(v *View) {
		digits, period, _ := strings.Cut(clock, " ")
		label(v, x, y-12, choose(p, 89, 80), 260, true, false, softInk, digits)
		label(v, x, y+63, 22, 260, true, false, softInk, strings.TrimSpace(period+"  "+date))
		if m.Day != nil {
			v.hit(x, 126, 265, 154, "clock")
		}
	})
	wx, wy := choose(p, 34, 310), choose(p, 356, 201)
	s.layer(rect(wx, wy-65, 184, 145), struct {
		temp, condition, sky string
		enabled              bool
	}{temp, condition, sky, m.Day != nil}, func(v *View) {
		if sky == "" {
			softArt(v, "weather-offline", wx+35, wy-29, 66)
		} else {
			v.weatherArt(wx+35, wy-29, 36, sky)
		}
		label(v, wx, wy+27, 41, 180, true, false, softInk, temp)
		label(v, wx, wy+66, 19, 182, false, false, softInk, condition)
		if m.Day != nil {
			v.hit(wx, wy-65, 184, 145, "weather")
		}
	})
	orb := rect(choose(p, 417, 504), choose(p, 111, 103), choose(p, 345, 294), choose(p, 323, 275))
	v.SoftOrbBounds = orb
	status := m.Status()
	if m.Muted && m.Prefs.SwitchMuted {
		status = "Muted by switch"
	}
	s.layer(orb, struct {
		Status              string
		Voice, Muted, Known bool
	}{status, m.Voice, m.Muted, m.Known}, func(dst *View) {
		r := AnimationBounds(p)
		tmp := viewportTile(r, func(a *View) {
			draw.Draw(a.RGBA, r, image.NewUniform(softColor(softCanvas)), image.Point{}, draw.Src)
			sky := image.NewRGBA(r)
			copy(sky.Pix, a.Pix)
			cx, cy := orbCenter(p)
			a.orb(cx, cy, 194)
			if softAtlas[choose(p, 1, 0)] == nil && !interrupted() {
				softAtlas[choose(p, 1, 0)] = pilotAtlas(sky, p)
			}
			a.drawAssistant(m, m.Status(), now, 0)
		})
		xd.ApproxBiLinear.Scale(dst.RGBA, orb, tmp, r, draw.Src, nil)
		if m.Known && m.Voice && !m.Muted {
			dst.hit(orb.Min.X, orb.Min.Y, orb.Dx(), orb.Dy(), "Talk")
		}
	})
	v.SoftAtlas = softAtlas[choose(p, 1, 0)]
	greet := "Hello"
	if m.Day != nil && m.Day.ClockValid {
		switch {
		case now.Hour() < 12:
			greet = "Good morning"
		case now.Hour() < 18:
			greet = "Good afternoon"
		default:
			greet = "Good evening"
		}
	}
	gx, gy := choose(p, 36, 828), choose(p, 477, 192)
	s.layer(rect(gx, gy-47, w-gx-25, 108), [2]string{greet, status}, func(v *View) {
		label(v, gx, gy-7, choose(p, 47, 43), w-gx-27, true, false, softInk, greet+".")
		label(v, gx, gy+43, 24, w-gx-27, false, false, softNav, status)
	})
	value := fallback(string(m.Management.State), "Unavailable")
	act := "System"
	if m.House.Catalog != nil {
		value = m.House.Catalog.Status
		act = "house"
	}
	household := "Smart home"
	if act == "System" {
		household = "EVE Core"
	}
	if k := m.House.Widgets[0]; k != "" {
		if c := m.widget(k); c.title != "" {
			household, value, act = c.title, c.value, "house"
		}
	}
	timer := "View timers"
	if m.Day != nil && m.Day.Count > 0 {
		timer = duration(m.Day.Times[0].Seconds)
	}
	alarm := "View alarms"
	if m.Day != nil && m.Day.Upcoming != "" {
		alarm = m.Day.Upcoming
	}
	cards := []softLink{{"house", household, value, act}, {"Microphone", "Microphone", choose(m.Known, choose(m.Muted, "Muted", "Unmuted"), "Unknown"), "Microphone"}, {"timers", "Timers", timer, "timers"}, {"alarms", "Alarms", alarm, "alarms"}}
	top := choose(p, 565, 402)
	cols := choose(p, 2, 4)
	step := (w - 48) / cols
	s.layer(rect(24, top, w-48, choose(p, 210, 110)), linkKey(cards), func(v *View) {
		for i, l := range cards {
			x, y := 24+i%cols*step, top+i/cols*104
			r := rect(x, y, step-10, 98)
			softCard(v, r, []int{softLavender, softSkyBlue, softPeach, softMint}[i])
			softArt(v, l.id, x+48, y+47, 76)
			label(v, x+90, y+33, 25, r.Dx()-100, true, false, softInk, l.name)
			label(v, x+90, y+66, 19, r.Dx()-100, false, false, softInk, l.detail)
			v.hit(x, y, r.Dx(), 94, l.action)
		}
	})
	var ids []string
	for _, id := range m.House.Apps {
		if id != "" {
			ids = append(ids, id)
		}
	}
	for _, id := range []string{"recipes", "litter", "calendar-view", "media"} {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	links := softLinks(m, ids)
	links = links[:min(4, len(links))]
	top = choose(p, 800, 538)
	s.layer(rect(24, top, w-48, choose(p, 298, 137)), linkKey(links), func(v *View) {
		label(v, 30, top+18, 32, 450, true, false, softInk, "At home today")
		for i, l := range links {
			x, y := 24+i%cols*step, top+49+i/cols*110
			r := rect(x, y, step-10, choose(p, 98, 79))
			softCard(v, r, []int{softRose, softSkyBlue, softPeach, softLavender}[i])
			softArt(v, l.id, x+46, y+r.Dy()/2-2, 58)
			label(v, x+86, y+r.Dy()/2-3, 24, r.Dx()-95, true, false, softInk, l.name)
			v.hit(x, y, r.Dx(), r.Dy(), l.action)
		}
	})
}

var categories = []string{"All apps", "Favorites", "Household", "Media"}

func softItems(m Model) []tile {
	items := m.tiles()
	for i, t := range items {
		if t.id == "cameras" && m.Viewer.List[0].ID == 0 {
			items[i].status = "Unavailable"
		}
		if t.id == "house" && m.House.Catalog != nil && m.House.Catalog.Status != "Connected" {
			items[i].status = fallback(m.House.Catalog.Status, "Unavailable")
		}
		if (t.id == "media" || t.id == "recipes" || t.id == "browser" || t.id == "calendar-view" || t.id == "calendar" || t.id == "intercom" || t.id == "reminders") && m.Management.State != "Connected" {
			items[i].status = "Offline"
		}
	}
	order := []string{"media", "recipes", "browser", "house", "litter", "weather", "calendar-view", "cameras"}
	rank := func(id string) int {
		if at := slices.Index(order, id); at >= 0 {
			return at
		}
		return len(order)
	}
	slices.SortStableFunc(items, func(a, b tile) int { return rank(a.id) - rank(b.id) })
	return slices.DeleteFunc(items, func(t tile) bool {
		switch m.AppCategory {
		case 1:
			return !slices.Contains(m.House.Apps[:], t.id)
		case 2:
			return !slices.Contains([]string{"house", "recipes", "litter", "weather", "calendar", "calendar-view", "cameras", "reminders", "timers", "intercom", "lights", "climate"}, t.id)
		case 3:
			return t.id != "media" && t.id != "browser" && !strings.HasPrefix(t.id, "Open ")
		}
		return false
	})
}
func (s *softScene) launcher(w, h int) {
	m := s.m
	items := softItems(m)
	p := m.Portrait
	cols := choose(p, 2, 4)
	step := (w - 44) / cols
	top := 230
	row := choose(p, 206, 216)
	vp := s.vp
	vp.Bounds = rect(22, top, w-44, h-106-top)
	if len(items) > 0 {
		loading := &launcherLoading[choose(p, 1, 0)]
		if *loading == nil {
			t := viewportTile(rect(30, top+8, w-60, 74), func(v *View) {
				label(v, w/2, top+42, 23, w-96, false, true, softNav, "Loading apps…")
			})
			if !interrupted() {
				*loading = t
			}
		}
		vp.Placeholder = *loading
	}
	vp.BandHeight = row
	vp.Bands = (len(items) + cols - 1) / cols
	vp.MaxOffset = max(0, vp.Bands*row-vp.Bounds.Dy())
	vp.key = func(index int) any {
		var band [4]tile
		copy(band[:], items[index*cols:min(len(items), (index+1)*cols)])
		return band
	}
	vp.identity = vp.key
	vp.paint = func(v *View, index int) {
		for j, t := range items[index*cols : min(len(items), (index+1)*cols)] {
			x, y := 26+j*step, v.Rect.Min.Y+4
			r := rect(x, y, step-13, row-13)
			softCard(v, r, swatch(t.id))
			cx := x + r.Dx()/2
			softArt(v, t.id, cx, y+71, 122)
			name := t.name
			if t.id == "litter" {
				name = "Pets"
			}
			label(v, cx, y+147, 32, r.Dx()-20, true, true, softInk, name)
			if t.status != "Available" && t.status != "" {
				label(v, cx, y+178, 18, r.Dx()-20, false, true, softNav, t.status)
			}
			if t.enabled {
				v.hit(x, y, r.Dx(), r.Dy(), t.id)
			}
		}
	}
	s.layer(rect(22, 88, w-44, 138), m.AppCategory, func(v *View) {
		label(v, 30, 113, 46, 300, true, false, softInk, "Apps")
		for i, name := range categories {
			x := 26 + i*min(226, (w-48)/4)
			ww := min(210, (w-48)/4-12)
			on := i == m.AppCategory
			softChip(v, rect(x, 159, ww, 52), name, "soft/filter/"+strconv.Itoa(i), 23, on)
		}
	})
	if len(items) == 0 {
		s.layer(rect(30, top, w-60, 148), m.AppCategory, func(v *View) { label(v, w/2, top+70, 29, w-100, true, true, softInk, "No apps in this category") })
	}
}
func (v *View) softPrimary(m Model, now time.Time) {
	w, h := choose(m.Portrait, H, W), choose(m.Portrait, W, H)
	// Logical dimensions only. The compositor stretches a single canvas texel.
	v.RGBA = &image.RGBA{Rect: rect(0, 0, w, h)}
	vp := &Viewport{BandHeight: 1}
	v.viewport = vp
	v.Soft = true
	v.lastDraw = now
	scene := softScene{m: m, vp: vp, cache: &primaryLayers[choose(m.Portrait, 1, 0)][choose(m.Page == "Apps", 1, 0)]}
	scene.header(w)
	scene.navigation(w, h)
	if m.Page == "Apps" {
		scene.launcher(w, h)
	} else {
		scene.home(v, w, h, now)
	}
}

func softUrgent(m Model) bool {
	n, _ := m.Tools.Inbox.pending("")
	return m.Page == "" && m.Day != nil && n.key != 0 && !n.acknowledged && !n.viewed && m.Phase == "" && n.kind == urgent
}
