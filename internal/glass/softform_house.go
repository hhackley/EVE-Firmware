//go:build linux && tsv01_pilot && payload && (eve_synthetic || eve_native) && !eve_glass_primary

package glass

import (
	"image"
	"slices"
	"strconv"
	"strings"

	"github.com/ygelfand/LANovo/internal/house"
)

func (s *softScene) smartHome(root *View) {
	m := s.m
	p, h, route := m.Portrait, m.House, m.Nav.route()
	x, w, bottom := choose(p, 28, 32), choose(p, 744, 1216), choose(p, 1154, 688)
	connected := h.Catalog != nil && h.Catalog.Status == "Connected" && !h.Restricted
	title := "Smart Home"
	var rows []homeCard
	var device house.Device
	_, room := strings.CutPrefix(route, "area/")
	id, detail := strings.CutPrefix(route, "device/")
	if connected && detail {
		device, _ = h.Catalog.Find(id)
		title = fallback(device.Name, "Device unavailable")
		switch device.Kind {
		case "light":
			title = "Lighting"
		case "climate":
			title = "Climate"
		}
	} else if connected && route != "" {
		title, rows = m.cards()
	}
	var shortcuts []homeCard
	if connected && route == "" {
		shortcuts, _ = m.customCards("Shortcuts")
	}
	tools := []softLink{{name: "Refresh", action: "Refresh"}}
	if connected && route == "" && len(shortcuts) > 0 {
		tools = append([]softLink{{name: "Shortcuts", action: "Shortcuts"}}, tools...)
	}
	if connected && route == "" && !p {
		tools = append([]softLink{{name: "Availability", action: "Availability"}}, tools...)
	}
	if detail && connected && device.ID != "" {
		tools = append([]softLink{{name: "All devices", action: "All devices"}}, tools...)
	}
	s.layer(rect(x, 98, w, 62), [2]string{title, linkKey(tools)}, func(v *View) {
		label(v, x, 126, 46, w-len(tools)*132-16, true, false, softInk, title)
		for i, link := range tools {
			softChip(v, rect(x+w-(len(tools)-i)*132, 101, 124, 52), link.name, link.action, 20, false)
		}
	})
	if !connected {
		status := "Home Assistant unavailable"
		if h.Catalog != nil {
			switch h.Catalog.Status {
			case "Loading":
				status = "Waiting for Home Assistant"
			case "Disconnected":
				status = "Home Assistant disconnected"
			case "Stale":
				status = "Device readings are stale"
			}
		}
		if h.Restricted {
			status = "Access unavailable"
		}
		s.houseMessage(rect(x, 172, w, 250), status, "Waiting for a fresh authorized device catalog.")
		return
	}
	if h.Message != "" && route != "" {
		r := rect(x, 164, w, 48)
		s.layer(r, h.Message, func(v *View) { label(v, x+16, 187, 22, w-32, true, false, softNav, h.Message) })
	}
	switch {
	case route == "":
		s.houseOverviewSoft(shortcuts)
	case detail && device.ID != "":
		s.houseDeviceSoft(root, device)
	case room:
		summary, body := rect(32, 172, 360, 516), rect(416, 172, 832, 516)
		if p {
			summary, body = rect(28, 172, 744, 248), rect(28, 436, 744, 718)
		}
		s.houseRoom(summary, title, rows, "", false)
		s.houseList(body, rows, "No devices are shared in this room.", route, "")
	default:
		tabs := rect(x, 172, w, 57)
		if h.Message != "" {
			tabs = tabs.Add(image.Pt(0, 48))
		}
		if route == "Sensors" || route == "Lighting" || route == "Climate" || route == "Switches & more" {
			s.houseLinks(tabs, []softLink{
				{name: "Overview", action: "Overview"}, {name: "Rooms", action: "Rooms"},
				{name: "All devices", action: "All devices"}, {name: route},
			}, route)
		} else {
			tabs.Max.Y -= 56
		}
		top := tabs.Max.Y + 16
		s.houseList(rect(x, top, w, bottom-top), rows, "No matching shared devices.", route, "")
	}
}

func (s *softScene) houseMessage(r image.Rectangle, title, body string) {
	s.layer(r, [2]string{title, body}, func(v *View) {
		softSolidCard(v, r, softLavender)
		softArt(v, "house", r.Min.X+89, r.Min.Y+r.Dy()/2, min(122, r.Dy()-40))
		w := r.Dx() - 185
		label(v, r.Min.X+167, r.Min.Y+r.Dy()/2-21, 33, w, true, false, softInk, title)
		softLines(v, r.Min.X+167, r.Min.Y+r.Dy()/2+24, 23, w, softNav, body)
	})
}

func (s *softScene) houseLinks(r image.Rectangle, links []softLink, selected string) {
	s.layer(r, [2]string{linkKey(links), selected}, func(v *View) {
		step := (r.Dx() + 10) / len(links)
		for i, link := range links {
			softChip(v, rect(r.Min.X+i*step, r.Min.Y, step-10, 52), link.name, link.action, choose(r.Dx() < 800, 19, 22), link.name == selected)
		}
	})
}

func (s *softScene) houseOverviewSoft(shortcuts []homeCard) {
	m := s.m
	p := m.Portrait
	x, w := choose(p, 28, 32), choose(p, 744, 1216)
	s.houseLinks(rect(x, 172, w, 56), []softLink{
		{name: "Overview", action: "Overview"}, {name: "Rooms", action: "Rooms"}, {name: "All devices", action: "All devices"}, {name: "Favorites", action: "Favorites"}, {name: "Customize", action: "Customize"},
	}, "Overview")
	_, rooms := m.withHouseRoute("Rooms").cards()
	hero, roomList, quick := rect(32, 244, 780, 254), rect(836, 244, 412, 444), rect(32, 514, 780, 174)
	if p {
		hero, roomList, quick = rect(28, 244, 744, 300), rect(28, 560, 744, 168), rect(28, 744, 744, 410)
	}
	for _, room := range rooms {
		if room.action != "area/" {
			_, devices := m.withHouseRoute(room.action).cards()
			s.houseRoom(hero, room.title, devices, room.action, true)
			break
		}
	}
	if len(rooms) == 0 || len(rooms) == 1 && rooms[0].action == "area/" {
		s.houseMessage(hero, "Household", "No authorized room assignments.")
	}
	s.houseList(roomList, rooms, "No shared rooms.", "Rooms", "")
	quickLinks := []softLink{{"lights", "Lighting", "", "Lighting"}, {"climate", "Climate", "", "Climate"}, {"System", "Switches & more", "", "Switches & more"}, {"diagnostics", "Sensors", "", "Sensors"}}
	if p {
		quickLinks = append(quickLinks, softLink{"System", "Availability", "", "Availability"})
		if len(shortcuts) > 0 {
			quickLinks = append(quickLinks, softLink{"everyday", "Shortcuts", "", "Shortcuts"})
		}
	}
	s.layer(quick, linkKey(quickLinks), func(v *View) {
		label(v, quick.Min.X+2, quick.Min.Y+20, 32, quick.Dx(), true, false, softInk, "Browse devices")
		cols := choose(p, 2, 4)
		step := (quick.Dx() + 12) / cols
		for i, link := range quickLinks {
			r := rect(quick.Min.X+i%cols*step, quick.Min.Y+48+i/cols*111, step-12, choose(p, 99, 126))
			softSolidCard(v, r, []int{softPeach, softSkyBlue, softMint, softLavender}[i%4])
			if p {
				softArt(v, link.id, r.Min.X+49, r.Min.Y+47, 75)
				label(v, r.Min.X+97, r.Min.Y+47, 25, r.Dx()-118, true, false, softInk, link.name)
			} else {
				softArt(v, link.id, r.Min.X+r.Dx()/2, r.Min.Y+44, 70)
				first, rest := softWrap(link.name, 23, r.Dx()-22, true)
				label(v, r.Min.X+r.Dx()/2, r.Min.Y+choose(rest == "", 96, 83), 23, r.Dx()-22, true, true, softInk, first)
				label(v, r.Min.X+r.Dx()/2, r.Min.Y+108, 23, r.Dx()-22, true, true, softInk, rest)
			}
			v.hit(r.Min.X, r.Min.Y, r.Dx(), r.Dy(), link.action)
		}
		if p && s.m.House.Message != "" {
			softLines(v, quick.Min.X, quick.Max.Y-24, 21, quick.Dx(), softNav, s.m.House.Message)
		}
	})
}

func (m Model) withHouseRoute(route string) Model {
	m.Nav = Navigation{}
	m.Nav.push(route)
	return m
}

func (s *softScene) houseRoom(r image.Rectangle, name string, rows []homeCard, action string, hero bool) {
	count := strconv.Itoa(len(rows)) + " shared " + choose(len(rows) == 1, "device", "devices")
	s.layer(r, [3]string{name, count, action}, func(v *View) {
		softSolidCard(v, r, choose(hero, softMint, softPeach))
		vertical := r.Dy() > 350
		x, y, w := r.Min.X+24, r.Min.Y, r.Dx()-52
		if vertical {
			softArt(v, "house", r.Min.X+r.Dx()/2, y+155, 208)
			y += 265
		} else {
			side := min(194, r.Dy()-40)
			softArt(v, "house", x+side/2, y+r.Dy()/2, side)
			x += side + 22
			w -= side + 22
			y += 28
		}
		label(v, x, y+16, 20, w, true, false, softNav, choose(hero, "Room spotlight", "Room"))
		softParagraph(v, rect(x, y+42, w, 100), 39, softInk, true, name)
		label(v, x, y+choose(hero, 134, 150), 22, w, false, false, softNav, count)
		if action != "" {
			softChip(v, rect(x, r.Max.Y-67, min(w, 181), 50), "View room", action, 21, true)
		}
	})
}

func (s *softScene) houseList(r image.Rectangle, rows []homeCard, empty, route, selected string) {
	if len(rows) == 0 {
		s.layer(r, empty, func(v *View) {
			softSolidCard(v, r, softLavender)
			softParagraph(v, rect(r.Min.X+20, r.Min.Y+16, r.Dx()-43, min(105, r.Dy()-24)), 23, softInk, false, empty)
		})
		return
	}
	row := choose(r.Dx() < 430, 83, 88)
	if r.Dy() < row+10 {
		row = r.Dy()
	}
	vp := s.vp
	vp.Bounds, vp.Bands, vp.BandHeight = r, (len(rows)+1)/2, 2*row
	vp.MaxOffset = max(0, len(rows)*row-r.Dy())
	vp.key = func(i int) any {
		var pair [2]homeCard
		var marked [2]bool
		copy(pair[:], rows[2*i:min(len(rows), 2*i+2)])
		for i, item := range pair {
			marked[i] = selected != "" && item.action == selected
		}
		return struct {
			rows     [2]homeCard
			selected [2]bool
		}{pair, marked}
	}
	vp.identity = func(i int) any {
		var identity [5]string
		identity[0] = route
		for k, item := range rows[2*i : min(len(rows), 2*i+2)] {
			identity[1+k*2], identity[2+k*2] = item.action, item.title
		}
		return identity
	}
	vp.paint = func(v *View, i int) {
		for k, item := range rows[2*i : min(len(rows), 2*i+2)] {
			v.softHouseRow(rect(v.Rect.Min.X, v.Rect.Min.Y+k*row, v.Rect.Dx(), row-8), item, selected)
		}
	}
}

func (v *View) softHouseRow(card image.Rectangle, item homeCard, selected string) {
	tone := softSkyBlue
	switch item.icon {
	case "room", "thermostat":
		tone = softMint
	case "bulb":
		tone = softPeach
	case "sensor":
		tone = softLavender
	}
	if item.action == selected && selected != "" {
		tone = softRose
	}
	softSolidCard(v, card, tone)
	x, y := card.Min.X, card.Min.Y+card.Dy()/2-2
	softArt(v, houseArt(item.icon), x+42, y, 61)
	w := card.Dx() - 115
	if item.value == "" {
		label(v, x+82, y, 26, w, true, false, softInk, item.title)
	} else {
		label(v, x+82, y-15, 26, w, true, false, softInk, item.title)
		label(v, x+82, y+16, 20, w, false, false, softNav, item.value)
	}
	if item.action != "" {
		softChevron(v, card.Max.X-23, y)
		v.hit(x, card.Min.Y, card.Dx(), card.Dy(), item.action)
	}
}

func houseArt(icon string) string {
	switch icon {
	case "bulb":
		return "lights"
	case "sun", "thermostat":
		return "climate"
	case "sensor":
		return "diagnostics"
	case "room", "house":
		return "house"
	case "cloud":
		return "weather-offline"
	case "clock":
		return "clock"
	default:
		return "System"
	}
}

func (s *softScene) houseDeviceSoft(root *View, d house.Device) {
	m, h := s.m, s.m.House
	p := m.Portrait
	selector, state, primary, secondary := rect(32, 172, 340, 516), rect(396, 172, 852, 176), rect(396, 364, 852, 164), rect(396, 544, 852, 144)
	if p {
		selector, state, primary, secondary = rect(28, 172, 744, 120), rect(28, 308, 744, 224), rect(28, 548, 744, 280), rect(28, 844, 744, 310)
	}
	if h.Message != "" {
		state.Min.Y += 42
		selector.Min.Y += 42
	}
	var siblings []homeCard
	for _, other := range h.Catalog.Devices[:h.Catalog.Count] {
		if other.Kind != d.Kind {
			continue
		}
		item := houseDeviceRow(other)
		item.action = "house-device/" + other.ID
		siblings = append(siblings, item)
	}
	selected := "house-device/" + d.ID
	if p {
		rows := append([]homeCard(nil), siblings...)
		// Preserve a compact selector in portrait. All devices remains
		// available from the title bar, including off-screen siblings.
		if i := slices.IndexFunc(rows, func(r homeCard) bool { return r.action == selected }); i > 0 {
			rows[0], rows[i] = rows[i], rows[0]
		}
		rows = rows[:min(2, len(rows))]
		key := [2]homeCard{}
		copy(key[:], rows)
		s.layer(selector, key, func(v *View) {
			step := (selector.Dx() + 12) / len(rows)
			for i, item := range rows {
				r := rect(selector.Min.X+i*step, selector.Min.Y, step-12, selector.Dy())
				softSolidCard(v, r, choose(item.action == selected, softRose, softSkyBlue))
				label(v, r.Min.X+19, r.Min.Y+30, 27, r.Dx()-45, true, false, softInk, item.title)
				softLines(v, r.Min.X+19, r.Min.Y+69, 20, r.Dx()-45, softNav, item.value)
				v.hit(r.Min.X, r.Min.Y, r.Dx(), r.Dy(), item.action)
			}
		})
	} else {
		s.houseList(selector, siblings, "No shared devices.", d.Kind, selected)
	}

	value := fallback(d.Reading, "Reading unavailable")
	note := fallback(d.Area, "Unassigned")
	switch {
	case d.Offline:
		value, note = "Unavailable", note+" · Device offline"
	case !d.Writable:
		note += " · Read only"
	case d.Kind == "climate":
		value = fallback(d.Measured, value)
		note += " · " + fallback(d.Operating, "Operating state unavailable")
	}
	s.layer(state, [4]string{d.Name, value, note, d.Kind}, func(v *View) {
		softSolidCard(v, state, softMint)
		x, y := state.Min.X, state.Min.Y
		iconSize := choose(p, 106, 90)
		softArt(v, houseArt(houseDeviceIcon(d)), x+24+iconSize/2, y+67, iconSize)
		tx, w := x+140, state.Dx()-170
		label(v, tx, y+31, 31, w, true, false, softInk, d.Name)
		label(v, tx, y+65, 20, w, false, false, softNav, note)
		label(v, tx, y+105, 38, w, true, false, softInk, value)
	})
	if h.Request.ID == d.ID && h.Result != "" {
		status := string(h.Result)
		q := h.Request
		switch h.Result {
		case house.Requested:
			status = q.Op.String() + " · " + d.Controls[q.Op].Label(q.Value)
		case house.Pending:
			status = "Submitting request…"
		case house.Accepted:
			status = "Waiting for observed device state…"
		case house.Confirmed:
			status = "Requested value observed"
		case house.Unknown:
			status = "No matching observation"
		case house.Failed:
			status = "Request failed"
		}
		panel := rect(state.Min.X+18, state.Max.Y-56, state.Dx()-36, 48)
		s.layer(panel, struct {
			status string
			result house.Result
		}{status, h.Result}, func(v *View) {
			x, y := panel.Min.X, panel.Min.Y
			width := panel.Dx() - 16
			if h.Result == house.Requested {
				width -= 245
				softChip(v, rect(panel.Max.X-231, y, 108, 48), "Cancel", "Cancel request", 19, false)
				softChip(v, rect(panel.Max.X-114, y, 110, 48), "Confirm", "submit", 20, true)
			}
			label(v, x+12, y+24, 20, width, true, false, softNav, status)
		})
	}
	if !d.Writable || d.Offline {
		return
	}

	// Match the command operations exposed by the Kitchen client and Core.
	var ops []house.Operation
	for _, op := range []house.Operation{house.Brightness, house.Target, house.Power, house.HVAC} {
		c := d.Controls[op]
		if c.Enabled && c.Step > 0 && c.Max > c.Min {
			ops = append(ops, op)
		}
	}
	for i, op := range ops {
		r := choose(i == 0, primary, secondary)
		if len(ops) > 2 && i > 0 {
			w := (secondary.Dx() - 12) / (len(ops) - 1)
			r = rect(secondary.Min.X+(i-1)*(w+12), secondary.Min.Y, w, secondary.Dy())
		}
		s.houseControlSoft(root, r, d, op, choose(i == 0, softSkyBlue, softLavender))
	}
}

func (s *softScene) houseControlSoft(root *View, r image.Rectangle, d house.Device, op house.Operation, tone int) {
	h := s.m.House
	c := d.Controls[op]
	x, y, w := r.Min.X+22, r.Min.Y, r.Dx()-45
	steps := (c.Max - c.Min) / c.Step
	if steps <= 0 {
		return
	}
	maximum := c.Min + steps*c.Step
	enabled := h.canDraft(d.ID)
	controlY := max(64, (r.Dy()-56)/2)
	track := rect(x+22, y+controlY, w-44, 56)
	validAction := func(value int) string {
		if enabled && d.Allows(house.Request{ID: d.ID, Revision: d.Revision, Op: op, Value: value}) {
			return houseSet(op, value)
		}
		return ""
	}
	s.layer(r, struct {
		cap     house.Capability
		op      house.Operation
		command house.Request
		result  house.Result
		enabled bool
	}{c, op, h.Request, h.Result, enabled}, func(v *View) {
		softSolidCard(v, r, tone)
		label(v, x, y+29, 28, w-170, true, false, softInk, op.String())
		label(v, r.Max.X-92, y+31, 25, 132, true, true, softNav, c.Label(c.Current))
		switch {
		case c.Options[0] != "":
			count := 0
			for _, name := range c.Options {
				if name != "" {
					count++
				}
			}
			step := w / count
			col := 0
			for value, name := range c.Options {
				if name != "" {
					softChip(v, rect(x+col*step, y+controlY, step-8, 57), name, validAction(value), 22, value == c.Current)
					col++
				}
			}
		case op == house.Target:
			softChip(v, rect(x, y+controlY, 65, 57), "−", validAction(c.Current-c.Step), 25, false)
			softChip(v, rect(x+78, y+controlY, 65, 57), "+", validAction(c.Current+c.Step), 25, false)
			label(v, x+165, y+controlY+28, 23, w-165, false, false, softNav, c.Label(c.Min)+" to "+c.Label(maximum))
		case op == house.Brightness:
			v.softSlider(track, rangeRow("", op.String(), c.Current, c.Min, maximum, c.Step, c.Unit), c.Current)
			label(v, track.Min.X, y+controlY+69, 19, 80, false, false, softNav, c.Label(c.Min))
			label(v, track.Max.X-36, y+controlY+69, 19, 74, false, true, softNav, c.Label(maximum))
		}
	})
	if enabled && op == house.Brightness {
		root.sliders[root.sliderCount] = houseSlider{Rectangle: track, op: op, min: c.Min, step: c.Step, steps: steps}
		root.sliderCount++
	}
}
