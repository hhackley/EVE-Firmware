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

var primaryLayers [2][25]softLayerCache // orientation, then Home, Launcher and migrated apps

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
	margin := choose(p, 28, 36)
	clockRect := rect(margin, choose(p, 100, 115), choose(p, 397, 307), choose(p, 168, 191))
	s.layer(clockRect, struct {
		clock, date string
		enabled     bool
	}{clock, date, m.Day != nil}, func(v *View) {
		digits, period, _ := strings.Cut(clock, " ")
		label(v, margin, choose(p, 162, 186), choose(p, 119, 106), clockRect.Dx(), true, false, softInk, digits)
		label(v, margin+3, choose(p, 244, 270), 28, clockRect.Dx()-3, false, false, softInk, date+choose(period == "", "", " · "+period))
		if m.Day != nil {
			v.hit(clockRect.Min.X, clockRect.Min.Y, clockRect.Dx(), clockRect.Dy(), "clock")
		}
	})
	weather := rect(347, 120, 168, 199)
	if p {
		weather = rect(28, 281, 369, 84)
	}
	s.layer(weather, struct {
		temp, condition, sky string
		enabled              bool
	}{temp, condition, sky, m.Day != nil}, func(v *View) {
		ix, iy := 391, 169
		if p {
			v.box(29, 285, 364, 75, 37, 0xd6bfe6, 1, false)
			v.box(28, 281, 364, 75, 37, 0x655078, 1, false)
			v.box(30, 283, 360, 71, 35, 0xfff9f0, 1, false)
			ix, iy = 72, 318
		} else {
			v.box(347, 144, 3, 148, 1, 0xd5c4e0, 1, false)
		}
		if sky == "partlycloudy" || sky == "partly cloudy" {
			softArt(v, "weather", ix, iy, choose(p, 59, 85))
		} else if sky == "" {
			softArt(v, "weather-offline", ix, iy, choose(p, 56, 83))
		} else {
			v.weatherArt(ix, iy, choose(p, 29, 44), sky)
		}
		if p {
			if temp == "—" {
				label(v, 113, 317, 24, 258, false, false, softInk, condition)
			} else {
				size := 40
				for size > 23 && softWidth(softFace(size, true), temp) > 118 {
					size--
				}
				label(v, 110, 317, size, 118, true, false, softInk, temp)
				first, rest := softWrap(condition, 21, 146, false)
				label(v, 231, choose(rest == "", 317, 307), 21, 146, false, false, softInk, first)
				label(v, 231, 332, 21, 146, false, false, softInk, rest)
			}
		} else {
			size := 54
			for size > 28 && softWidth(softFace(size, true), temp) > 145 {
				size--
			}
			label(v, 365, 240, size, 145, true, false, softInk, temp)
			softLines(v, 365, 281, 22, 145, softInk, condition)
		}
		if m.Day != nil {
			v.hit(weather.Min.X, weather.Min.Y, weather.Dx(), weather.Dy(), "weather")
		}
	})
	orb := rect(520, 96, 250, 250)
	if p {
		orb = rect(460, 102, 290, 278)
	}
	status := m.Status()
	if m.Muted && m.Prefs.SwitchMuted {
		status = "Muted by switch"
	}
	s.livingOrb(v, orb, now)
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
	household, value, icon := "Smart home", "Unavailable", "house"
	action := "house"
	summary := "Household status unavailable."
	if c := m.House.Catalog; c != nil {

		value = choose(m.House.Restricted, "Restricted", fallback(c.Status, "Unavailable"))
		if c.Status == "Connected" && !m.House.Restricted {
			summary = "Smart home is connected."
			for _, k := range m.House.Widgets {
				if k == "" {
					continue
				}
				card := m.widget(k)
				if card.title == "" || card.title == "Unavailable" {
					continue
				}
				household, value = card.title, card.value
				switch card.icon {
				case "bulb":
					icon = "lights"
				case "sun":
					icon = "climate"
				}
				summary = household + " · " + value
				break
			}
		}
	} else if m.Management.State != "" {
		household, value, action, icon = "EVE Core", string(m.Management.State), "System", "System"
	}
	gx, gy := choose(p, 28, 790), choose(p, 385, 121)
	s.layer(rect(gx, gy, w-gx-margin, choose(p, 135, 198)), [3]string{greet, summary, status}, func(v *View) {
		label(v, gx, gy+36, choose(p, 48, 52), w-gx-margin, true, false, softInk, greet+".")
		v.box(gx+2, gy+78, 5, 50, 2, 0xc1a0e8, 1, false)
		first, rest := softWrap(summary, 24, w-gx-margin-19, false)
		if rest == "" {
			label(v, gx+19, gy+88, 24, w-gx-margin-19, false, false, softInk, first)
			label(v, gx+19, gy+118, 22, w-gx-margin-19, false, false, softNav, status)
		} else {
			label(v, gx+19, gy+74, 24, w-gx-margin-19, false, false, softInk, first)
			label(v, gx+19, gy+100, 24, w-gx-margin-19, false, false, softInk, rest)
			label(v, gx+19, gy+124, 22, w-gx-margin-19, false, false, softNav, status)
		}
	})
	timer := "View timers"
	if m.Day != nil && m.Day.Count > 0 {
		timer = duration(m.Day.Times[0].Seconds)
	}
	alarm := "View alarms"
	if m.Day != nil && m.Day.Upcoming != "" {
		alarm = m.Day.Upcoming
	}
	cards := []softLink{{icon, household, value, action}, {"Microphone", "Microphone", choose(m.Muted, "Muted", choose(m.Known, "Unmuted", "Unknown")), "Microphone"}, {"timers", "Timers", timer, "timers"}, {"alarms", "Alarms", alarm, "alarms"}}
	top := choose(p, 540, 358)
	cols := choose(p, 2, 4)
	inset := choose(p, 28, 32)
	cell := (w - 2*inset + 16) / cols
	cardHeight := choose(p, 133, 136)
	s.layer(rect(inset, top, w-2*inset, choose(p, 282, 136)), linkKey(cards), func(v *View) {
		for i, l := range cards {
			x, y := inset+i%cols*cell, top+i/cols*(cardHeight+16)
			r := rect(x, y, cell-16, cardHeight)
			softCard(v, r, []int{softLavender, softSkyBlue, softPeach, softMint}[i])
			softArt(v, l.id, x+54, y+cardHeight/2-3, 85)
			width := r.Dx() - 114
			first, second := softWrap(l.name, 29, width, true)
			titleY := y + cardHeight/2 - 23
			if second != "" {
				titleY -= 13
			}
			label(v, x+101, titleY, 29, width, true, false, softInk, first)
			if second != "" {
				titleY += 31
				label(v, x+101, titleY, 29, width, true, false, softInk, second)
			}
			label(v, x+101, titleY+36, 22, width, false, false, softInk, l.detail)
			v.hit(x, y, r.Dx(), r.Dy(), l.action)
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
	top = choose(p, 842, 516)
	quickHeight := choose(p, 119, 104)
	s.layer(rect(inset, top, w-2*inset, choose(p, 306, 154)), linkKey(links), func(v *View) {
		label(v, inset, top+17, 36, w-2*inset, true, false, softInk, "At home today")
		for i, l := range links {
			x, y := inset+i%cols*cell, top+choose(p, 52, 50)+i/cols*(quickHeight+16)
			r := rect(x, y, cell-16, quickHeight)
			softCard(v, r, []int{softPeach, softRose, softSkyBlue, softLavender}[i])
			softArt(v, l.id, x+52, y+quickHeight/2-3, 76)
			tx, ty := x+98, y+quickHeight/2-3
			if p {
				label(v, tx, ty-23, 30, r.Dx()-120, true, false, softInk, l.name)
				softLines(v, tx, ty+9, 20, r.Dx()-120, softInk, appDescription(l.id))
			} else {
				label(v, tx, ty, 29, r.Dx()-112, true, false, softInk, l.name)
			}
			v.hit(x, y, r.Dx(), r.Dy(), l.action)
		}
	})
}

func (s *softScene) livingOrb(v *View, orb image.Rectangle, now time.Time) {
	m := s.m
	index := choose(m.Portrait, 1, 0)
	v.SoftOrbBounds = orb
	if m.Page == "Conversation" || m.Page == "Microphone" {
		// The exchange panel owns phase feedback, including in reduced motion.
		m.Phase = ""
	}
	s.layer(orb, struct {
		status              string
		voice, muted, known bool
	}{m.Status(), m.Voice, m.Muted, m.Known}, func(dst *View) {
		r := AnimationBounds(m.Portrait)
		tmp := viewportTile(r, func(a *View) {
			draw.Draw(a.RGBA, r, image.NewUniform(softColor(softCanvas)), image.Point{}, draw.Src)
			sky := image.NewRGBA(r)
			copy(sky.Pix, a.Pix)
			cx, cy := orbCenter(m.Portrait)
			a.orb(cx, cy, 194)
			if softAtlas[index] == nil && !interrupted() {
				softAtlas[index] = pilotAtlas(sky, m.Portrait)
			}
			a.drawAssistant(m, m.Status(), now, 0)
		})
		xd.ApproxBiLinear.Scale(dst.RGBA, orb, tmp, r, draw.Src, nil)
		if m.Page != "Microphone" && m.Known && m.Voice && !m.Muted {
			dst.hit(orb.Min.X, orb.Min.Y, orb.Dx(), orb.Dy(), "Talk")
		}
	})
	v.SoftAtlas = softAtlas[index]
}

var categories = []string{"All apps", "Favorites", "Household", "Media"}

func appDescription(id string) string {
	switch id {
	case "media":
		return "Play, browse and discover"
	case "browser":
		return "Books and articles"
	case "recipes":
		return "Find, cook and save"
	case "litter":
		return "Pets and home care"
	case "calendar-view", "calendar":
		return "Schedule and events"
	case "weather":
		return "Conditions and forecast"
	case "cameras":
		return "Views around home"
	case "house":
		return "Rooms and devices"
	case "intercom":
		return "Call another room"
	case "timers":
		return "Set a countdown"
	case "reminders":
		return "Lists and reminders"
	case "alarms":
		return "Set a wake-up time"
	case "clock":
		return "Time and date"
	case "Settings":
		return "Display and preferences"
	case "lights":
		return "Room lighting"
	case "climate":
		return "Temperature controls"
	}
	return ""
}

func softItems(m Model) []tile {
	items := m.tiles()
	for i, t := range items {
		if t.id == "cameras" && m.Viewer.List[0].ID == 0 {
			items[i].status = "Unavailable"
		}
		if t.id == "house" && m.House.Catalog != nil && m.House.Catalog.Status != "Connected" {
			items[i].status = fallback(m.House.Catalog.Status, "Unavailable")
		}
		// Local timers remain usable without a Core connection.
		if m.Management.State == "Offline" {
			switch t.id {
			case "media", "calendar-view", "calendar", "intercom", "reminders", "recipes", "browser":
				items[i].status = "Offline"
			}
		}
		if t.id == "timers" && t.status == "Offline" {
			items[i].status = "Available"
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
	inset, top := choose(p, 28, 36), choose(p, 264, 250)
	gridWidth := w - 2*inset
	step := (gridWidth + 16) / cols
	row := choose(p, 225, 221)
	vp := s.vp
	vp.Bounds = rect(inset, top, gridWidth, choose(p, 884, 426))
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
	vp.MaxOffset = max(0, vp.Bands*row-16-vp.Bounds.Dy())
	vp.key = func(index int) any {
		var band [4]tile
		copy(band[:], items[index*cols:min(len(items), (index+1)*cols)])
		return band
	}
	vp.identity = vp.key
	vp.paint = func(v *View, index int) {
		for j, t := range items[index*cols : min(len(items), (index+1)*cols)] {
			x, y := inset+j*step, v.Rect.Min.Y
			r := rect(x, y, step-16, row-16)
			softCard(v, r, swatch(t.id))
			name := t.name
			if t.id == "litter" {
				name = "Pets"
			}
			state := ""
			if t.status != "Available" && t.status != "Home Assistant" && t.status != "Device" && t.status != "Native app" {
				state = t.status
			}
			if p {
				cy := y + r.Dy()/2 - 4
				softArt(v, t.id, x+66, cy, 113)
				tx := x + 130
				width := r.Dx() - 166
				first, rest := softWrap(name, 32, width, true)
				label(v, tx, cy-choose(rest == "", 29, 51), 32, width, true, false, softInk, first)
				label(v, tx, cy-16, 32, width, true, false, softInk, rest)
				detail := appDescription(t.id)
				switch state {
				case "Unavailable", "Offline", "Restricted", "Stale", "Disconnected":
					detail = state
				}
				if detail == "" {
					detail = fallback(state, t.status)
				}
				softLines(v, tx, cy+choose(rest == "", 13, 23), 22, width, softInk, detail)
				if t.enabled {
					cx := r.Max.X - 22
					v.line(cx-5, cy-9, cx+3, cy, 4, softInk)
					v.line(cx+3, cy, cx-5, cy+9, 4, softInk)
				}
			} else {
				cx := x + (r.Dx()-5)/2
				softArt(v, t.id, cx, y+70, 130)
				label(v, cx, y+145, 35, r.Dx()-28, true, true, softInk, name)
				if state != "" {
					label(v, cx, y+177, 21, r.Dx()-32, false, true, softInk, state)
				}
			}
			if t.enabled {
				v.hit(x, y, r.Dx(), r.Dy(), t.id)
			}
		}
	}
	s.layer(rect(inset, 90, gridWidth, top-98), m.AppCategory, func(v *View) {
		label(v, inset, choose(p, 133, 119), 62, gridWidth, true, false, softInk, "Apps")
		step := (gridWidth + 12) / 4
		for i, name := range categories {
			x := inset + i*step
			softChip(v, rect(x, choose(p, 184, 166), step-12, choose(p, 60, 62)), name, "soft/filter/"+strconv.Itoa(i), choose(p, 22, 25), i == m.AppCategory)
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
	page := 0
	switch m.Page {
	case "Apps":
		page = 1
	case "Conversation":
		page = 2
	case "Settings":
		page = 3
	case "media":
		page = 4
	case "house":
		page = 5
	case "browser":
		page = 6
	case "recipes":
		page = 7
	case "litter":
		page = 8
	case "weather":
		page = 9
	case "calendar-view":
		page = 10
	case "calendar":
		page = 11
	case "cameras":
		page = 12
	case "intercom":
		page = 13
	case "clock":
		page = 14
	case "timers":
		page = 15
	case "alarms":
		page = 16
	case "Microphone":
		page = 18
	case "diagnostics":
		page = 19
	case "System":
		page = 20
	case "Notifications":
		page = 21
	case "memory":
		page = 24
	}
	if m.KitchenReminders() {
		page = 22
	} else if m.Page == "admin" || m.Page == "Recovery" || m.Page == "Enrollment" {
		page = 23
	}
	if m.alerting() {
		page = 17
	}
	scene := softScene{m: m, vp: vp, cache: &primaryLayers[choose(m.Portrait, 1, 0)][page]}
	if m.alerting() {
		scene.timeAlert()
		return
	}
	if m.KitchenMemory() && m.Nav.Sheet == "Forget saved memory" {
		scene.confirmation(w, h, "memory", "Forget this memory?", "The saved detail will be removed from shared memory.", "Keep memory", "Back", "Forget memory", "Forget memory", softRose)
		return
	}
	if m.KitchenTime() && m.Nav.Sheet != "" {
		scene.timeConfirmation(w, h)
		return
	}
	if m.KitchenContent() && m.Nav.Sheet == "Remove shared page" {
		scene.contentRemoval(w, h)
		return
	}
	if m.Page == "weather" && m.Nav.Sheet == "Dismiss warning" {
		scene.weatherAcknowledgment(w, h)
		return
	}
	if m.Page == "litter" && m.Nav.route() == "Controls" && scene.robotSettingConfirmation(w, h) {
		return
	}
	scene.header(w)
	scene.navigation(w, h)
	switch m.Page {
	case "Apps":
		scene.launcher(w, h)
	case "Conversation":
		scene.conversation(v, now)
	case "Settings":
		scene.settings(v)
	case "media":
		scene.music(v, now)
	case "house":
		scene.smartHome(v)
	case "browser", "recipes":
		scene.sharedContent(v)
	case "litter":
		scene.pets()
	case "weather":
		scene.weatherSoft(now)
	case "calendar-view", "calendar":
		if m.KitchenReminders() {
			scene.reminders()
		} else {
			scene.calendarSoft(now)
		}
	case "cameras":
		scene.camerasSoft()
	case "intercom":
		scene.intercomSoft()
	case "clock", "timers", "alarms":
		scene.timepiece(v, now)
		if len(v.timeWidgets) != 0 {
			TimeAtlas()
		}
	case "Microphone":
		scene.microphone(v, now)
	case "diagnostics", "System":
		scene.diagnostics()
	case "Notifications":
		if m.KitchenAnnouncementDetail() {
			scene.receivedAnnouncement(now)
		} else {
			scene.notificationCenter(now)
		}
	case "reminders":
		scene.reminders()
	case "memory":
		scene.memory()
	case "admin", "Recovery", "Enrollment":
		scene.guidance()
	default:
		scene.home(v, w, h, now)
	}
}

func softUrgent(m Model) bool {
	n, _ := m.Tools.Inbox.pending("")
	return m.Page == "" && m.Day != nil && n.key != 0 && !n.acknowledged && !n.viewed && m.Phase == "" && n.kind == urgent
}
