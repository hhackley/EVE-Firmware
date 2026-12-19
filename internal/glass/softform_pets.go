//go:build linux && tsv01_pilot && payload && (eve_synthetic || eve_native) && !eve_glass_primary

package glass

import (
	"image"
	"image/draw"
	"strconv"
	"strings"
	"sync"
	"time"

	xd "golang.org/x/image/draw"

	"github.com/ygelfand/LANovo/internal/house"
)

// Paint the silhouette once. Appliance readings and button states never enter
// this texture, including the small decorative marks on the bezel.
var robotIllustration = sync.OnceValue(func() *image.RGBA {
	v := &View{canvas: canvas{image.NewRGBA(rect(0, 0, 256, 256))}}
	fill := func(x, y, w, h, rad, tone int) { v.solidRounded(rect(x, y, w, h), rad, tone) }
	fill(24, 223, 214, 13, 7, 0xbb9fc9)
	fill(48, 147, 164, 80, 26, softInk)
	fill(53, 154, 154, 68, 22, 0xc7afea)
	fill(33, 13, 186, 176, 85, softInk)
	fill(39, 19, 174, 164, 78, 0xfff5e8)
	fill(53, 31, 147, 147, 74, 0x8870c5)
	fill(58, 34, 137, 137, 69, softInk)
	fill(63, 38, 127, 127, 64, 0x393253)
	fill(81, 112, 91, 38, 17, 0xb48169)
	fill(87, 112, 78, 27, 13, 0xe9b883)
	for _, pt := range [...]image.Point{{94, 119}, {112, 130}, {131, 120}, {149, 127}, {157, 117}, {98, 132}} {
		fill(pt.X, pt.Y, 5, 4, 2, 0x99705e)
	}
	v.line(86, 72, 101, 60, 5, 0x766394)
	v.line(101, 60, 124, 55, 5, 0x766394)
	fill(172, 46, 30, 40, 11, softInk)
	fill(178, 52, 19, 7, 3, 0x6bd7d3)
	for i := range 3 {
		fill(180, 65+i*5, 15, 2, 1, 0xf2d7fb)
	}
	fill(73, 171, 113, 46, 12, softInk)
	fill(78, 175, 103, 37, 9, 0xede2fd)
	fill(107, 185, 46, 8, 4, 0x7f63b4)
	fill(84, 203, 91, 5, 2, 0xc7afea)
	return v.RGBA
})

func softRobot(v *View, x, y, size int) {
	art := robotIllustration()
	xd.ApproxBiLinear.Scale(v.RGBA, rect(x-size/2, y-size/2, size, size), art, art.Bounds(), draw.Over, nil)
}

func (s *softScene) pets() {
	m := s.m
	p := m.Portrait
	n, available := m.House.Catalog.LitterCount()
	robot := m.currentRobot()
	if m.Nav.route() == "Profiles" && !m.House.Restricted && m.House.Catalog != nil && m.House.Catalog.Pets != nil {
		s.petProfiles()
		return
	}
	if m.Nav.route() == "Controls" && robot.ID != "" {
		s.robotSettings(robot)
		return
	}
	if robot.ID == "" && available && n > 1 && m.Nav.Depth == 0 && !m.House.Restricted {
		s.robotCollection(n)
		return
	}
	hero, drawer, level := rect(32, 108, 410, 572), rect(466, 108, 383, 194), rect(865, 108, 383, 194)
	maintenance, controls := rect(466, 320, 782, 176), rect(466, 514, 782, 166)
	if p {
		hero, drawer, level = rect(28, 108, 744, 302), rect(28, 428, 364, 191), rect(408, 428, 364, 191)
		maintenance, controls = rect(28, 637, 744, 256), rect(28, 912, 744, 234)
	}
	if robot.ID == "" || robot.Offline {
		s.robotUnavailable(hero, robot, available, n)
		return
	}
	s.robotHero(hero, robot)
	stale := robot.Details != nil && robot.Details.Stale
	s.robotGauge(drawer, "Waste drawer", robot.Drawer, true, stale)
	s.robotGauge(level, "Litter level", robot.Level, false, stale)
	s.robotMaintenance(maintenance, robot)
	s.robotControls(controls, robot)
}

func (s *softScene) robotHero(r image.Rectangle, d house.LitterObservation) {
	p := s.m.Portrait
	x, y := r.Min.X, r.Min.Y
	s.layer(r, nil, func(v *View) {
		softSolidCard(v, r, softLavender)
		if p {
			softRobot(v, x+155, y+151, 267)
		} else {
			softRobot(v, x+r.Dx()/2, y+161, 325)
		}
	})
	title := fallback(d.Name, "Litter-Robot 4")
	state := fallback(d.State, "Status unavailable")
	seen, since, cycle, weight := "", d.Since, d.Cycle, ""
	if d.Details != nil {
		seen, weight = d.Details.Seen, d.Details.LastWeight
		if d.Details.Stale && !d.Offline {
			state = "Stale · " + state
		}
	}
	if d.Offline {
		state, cycle, since, weight = "Unavailable", "", "", ""
	}
	info := rect(x+21, y+309, r.Dx()-44, r.Dy()-323)
	if p {
		info = rect(x+300, y+20, r.Dx()-323, r.Dy()-38)
	}
	key := [7]string{title, d.Area, state, cycle, since, seen, weight}
	s.layer(info, key, func(v *View) {
		x, y, w := info.Min.X, info.Min.Y, info.Dx()
		label(v, x, y+10, 19, w, true, false, softNav, fallback(d.Area, "Litter-Robot"))
		softParagraph(v, rect(x, y+28, w, 123), choose(p, 37, 35), softInk, true, title)
		label(v, x, y+164, 26, w, true, false, softInk, state)
		at := y + 191
		for _, row := range [][2]string{{"Cycle state · ", choose(cycle == d.State, "", cycle)}, {"Since ", since}, {"Last seen · ", seen}, {"Last weight · ", choose(p, weight, "")}} {
			if row[1] != "" {
				label(v, x, at, 18, w, false, false, softNav, row[0]+row[1])
				at += 21
			}
		}
	})
}

func robotMeter(value house.LitterMetric, drawer bool) (reading, note string, tone int) {
	tone, reading = choose(drawer, 0x286c57, 0x67439a), fallback(value.Status, "Unavailable")
	if value.Numeric {
		reading = strconv.Itoa(value.Percent) + "%"
		switch {
		case drawer && value.Percent == 100:
			note = "Drawer full"
		case drawer && value.Percent >= 90:
			note = "Empty waste drawer"
		case !drawer && value.Percent <= 15:
			note = "Litter low"
		}
	}
	if value.Status == "Full" || value.Status == "Near capacity" || value.Status == "Low" || note != "" {
		tone = choose(drawer, 0x9e334e, 0x79530f)
	}
	return
}

func (s *softScene) robotGauge(r image.Rectangle, title string, value house.LitterMetric, drawer, stale bool) {
	s.layer(r, struct {
		value         house.LitterMetric
		drawer, stale bool
	}{value, drawer, stale}, func(v *View) {
		reading, note, tone := robotMeter(value, drawer)
		palette := choose(drawer, softMint, softPeach)
		if tone == 0x9e334e {
			palette = softRose
		}
		softSolidCard(v, r, palette)
		x, y, w := r.Min.X+22, r.Min.Y, r.Dx()-47
		label(v, x, y+31, 27, w, true, false, softInk, title)
		label(v, x, y+92, choose(value.Numeric, 61, 31), w, true, false, tone, reading)
		if stale {
			note = choose(note == "", "Last reported reading", note+" · Last reported")
		}
		label(v, x, y+137, 19, w, true, false, tone, note)
		if value.Numeric {
			bar := rect(x, y+158, w, 13)
			v.solidRounded(bar, 7, 0xe5d8e7)
			bar.Max.X = x + w*value.Percent/100
			v.solidRounded(bar, 7, tone)
		}
	})
}

func (s *softScene) robotMaintenance(r image.Rectangle, d house.LitterObservation) {
	s.layer(rect(r.Min.X, r.Min.Y, r.Dx(), 49), nil, func(v *View) {
		label(v, r.Min.X, r.Min.Y+22, 29, r.Dx(), true, false, softInk, "Maintenance")
	})
	var notes []string
	if d.Warning != "" {
		notes = append(notes, strings.Split(d.Warning, " / ")...)
	} else {
		switch {
		case d.State == "Fault":
			notes = append(notes, "Appliance reports a fault")
		case d.Details != nil && !d.Details.Stale:
			notes = append(notes, "No active warnings reported")
		default:
			notes = append(notes, "Maintenance status unavailable")
		}
	}
	if d.Drawer.Status == "Near capacity" || d.Drawer.Status == "Full" {
		notes = append(notes, "Waste drawer needs attention")
	}
	if d.Level.Status == "Low" {
		notes = append(notes, "Litter level is low")
	}
	if a := d.Details; a != nil {
		if a.Hopper != "" {
			notes = append(notes, "Hopper · "+a.Hopper)
		}
		if a.Update {
			notes = append(notes, "Firmware update available")
		}
		if !s.m.Portrait && a.LastWeight != "" {
			notes = append(notes, "Last weight · "+a.LastWeight)
		}
	}
	r.Min.Y += 50
	var lines []contentLine
	for _, note := range notes {
		lines = appendContentLines(lines, note, 22, r.Dx()-90, "•", "")
	}
	s.contentTextViewport(r, lines, 22, 0xfcf0e3)
}

func (s *softScene) robotControls(r image.Rectangle, d house.LitterObservation) {
	h := s.m.House
	if d.Details != nil && d.Details.Stale {
		d.Start, d.Stop = false, false
	}
	status := ""
	if h.CycleID == d.ID && h.CycleAction != "setting" &&
		(h.Message != "Confirm" || h.CycleRevision == d.Revision) {
		status = h.Message
	}
	if robotPending(h.Message) {
		status = h.Message
	}
	profiles := h.Catalog != nil && h.Catalog.Pets != nil
	sleep := ""
	if a := d.Details; a != nil && (a.From != "" || a.Until != "") {
		sleep = "Sleep window · " + fallback(a.From, "Unavailable") + " to " + fallback(a.Until, "Unavailable")
	}
	key := struct {
		id, sleep, status     string
		profiles, start, stop bool
	}{d.ID, sleep, status, profiles, d.Start, d.Stop}
	s.layer(r, key, func(v *View) {
		softSolidCard(v, r, 0xfffbf6)
		x, y := r.Min.X, r.Min.Y
		label(v, x+20, y+29, 27, r.Dx()-395, true, false, softInk, "Equipment controls")
		right := r.Max.X - 19
		softChip(v, rect(right-132, y+13, 132, 50), "Settings", "Controls", 20, false)
		if profiles {
			softChip(v, rect(right-292, y+13, 148, 50), "Pet profiles", "Profiles", 20, false)
		}
		label(v, x+20, r.Max.Y-24, 18, r.Dx()-42, false, false, softNav, sleep)
		action := choose(d.Start, "Start cycle", "Stop cycle")
		if status == "Confirm" && (d.Start || d.Stop) {
			softChip(v, rect(x+20, y+71, 253, 55), "Confirm "+strings.ToLower(action), "confirm-cycle", 21, true)
			softChip(v, rect(x+288, y+71, 120, 55), "Cancel", "cancel-cycle", 21, false)
		} else if robotPending(status) {
			softChip(v, rect(x+20, y+71, 274, 55), "Waiting for equipment", "", 21, false)
		} else if d.Start || d.Stop {
			softChip(v, rect(x+20, y+71, 188, 55), action, "cycle", 22, true)
		} else if status == "" {
			status = "Remote cycle controls unavailable"
		}
		if status != "" && status != "Confirm" {
			label(v, x+choose(robotPending(status), 313, choose(d.Start || d.Stop, 224, 20)), y+98, 22, r.Dx()-341, true, false, softNav, status)
		}
	})
}

func (s *softScene) robotUnavailable(hero image.Rectangle, d house.LitterObservation, available bool, count int) {
	m := s.m
	p := m.Portrait
	s.robotHero(hero, d)
	r := rect(466, 108, 782, 366)
	if p {
		r = rect(28, 434, 744, 338)
	}
	title, note := "Equipment unavailable", "Waiting for an authorized appliance observation."
	switch {
	case m.House.Restricted || m.House.Catalog != nil && m.House.Catalog.Status == "Restricted":
		title, note = "Access restricted", "Appliance data is unavailable on this display."
	case available && d.ID == "" && m.Nav.Depth > 0:
		title, note = "Appliance no longer shared", "Go back to choose a currently shared appliance."
	case available && count == 0:
		title, note = "No shared appliances", "The authorized appliance catalog is empty."
	case d.Offline:
		note = "The integration reports this appliance offline. Waste drawer and litter readings are unavailable."
	}
	profiles := !m.House.Restricted && m.House.Catalog != nil && m.House.Catalog.Pets != nil
	s.layer(r, [2]string{title, note}, func(v *View) {
		softSolidCard(v, r, softPeach)
		softArt(v, "diagnostics", r.Min.X+77, r.Min.Y+83, 93)
		label(v, r.Min.X+143, r.Min.Y+66, 36, r.Dx()-169, true, false, softInk, title)
		softParagraph(v, rect(r.Min.X+143, r.Min.Y+102, r.Dx()-168, r.Dy()-127), 26, softInk, false, note)
	})
	buttons := rect(r.Min.X, r.Max.Y+20, r.Dx(), 68)
	s.layer(buttons, [2]bool{profiles, d.ID != ""}, func(v *View) {
		softChip(v, rect(buttons.Min.X, buttons.Min.Y, 181, 56), "Back", "Back", 22, false)
		if profiles {
			softChip(v, rect(buttons.Min.X+201, buttons.Min.Y, 188, 56), "Pet profiles", "Profiles", 22, false)
		}
		if d.ID != "" {
			softChip(v, rect(buttons.Min.X+choose(profiles, 407, 201), buttons.Min.Y, 169, 56), "Settings", "Controls", 22, false)
		}
	})
}

func (s *softScene) robotCollection(count int) {
	m := s.m
	p := m.Portrait
	hero, body := rect(32, 108, 704, 572), rect(760, 108, 488, 572)
	if p {
		hero, body = rect(28, 108, 744, 408), rect(28, 540, 744, 606)
	}
	s.layer(hero, p, func(v *View) {
		softSolidCard(v, hero, softLavender)
		x, y := hero.Min.X, hero.Min.Y
		softRobot(v, x+hero.Dx()/2, y+choose(p, 214, 284), choose(p, 300, 415))
		label(v, x+25, y+43, 45, hero.Dx()-55, true, false, softInk, "Litter-Robot")
		label(v, x+25, hero.Max.Y-37, 24, hero.Dx()-50, false, false, softNav, "Choose shared equipment to view readings")
	})
	key := struct {
		catalog *house.Catalog
		offset  int
	}{m.House.Catalog, m.Nav.Offset}
	s.layer(body, key, func(v *View) {
		x, y := body.Min.X, body.Min.Y
		label(v, x, y+24, 31, body.Dx(), true, false, softInk, "Shared equipment")
		for i := m.Nav.Offset; i < min(count, m.Nav.Offset+3); i++ {
			d := m.House.Catalog.LitterAt(i)
			card := rect(x, y+61+(i-m.Nav.Offset)*108, body.Dx(), 98)
			softSolidCard(v, card, softMint)
			softArt(v, "litter", x+46, card.Min.Y+47, 66)
			softParagraph(v, rect(x+93, card.Min.Y+10, body.Dx()-135, 55), 23, softInk, true, d.Name)
			state, _ := litterState(d)
			label(v, x+93, card.Min.Y+76, 19, body.Dx()-136, false, false, softNav, state+" · "+d.Area)
			softChevron(v, card.Max.X-25, card.Min.Y+45)
			v.hit(x, card.Min.Y, card.Dx(), card.Dy(), "appliance/"+d.ID)
		}
		at := y + 395
		if m.Nav.Offset > 0 {
			softChip(v, rect(x, at, 138, 52), "Previous", "Previous", 20, false)
		}
		if m.Nav.Offset+3 < count {
			softChip(v, rect(body.Max.X-138, at, 138, 52), "Next", "Next", 20, true)
		}
		if m.House.Catalog.Pets != nil {
			softChip(v, rect(x, at+69, 176, 53), "Pet profiles", "Profiles", 21, false)
		}
	})
}

func (s *softScene) robotSettingConfirmation(w, h int) bool {
	m := s.m
	d := m.currentRobot()
	if d.Details == nil || m.House.Message != "Confirm" {
		return false
	}
	for _, c := range d.Details.Settings {
		if c.ID != m.House.CycleID || c.Revision != m.House.CycleRevision {
			continue
		}
		r := rect(w/2-319, h/2-157, 638, 314)
		name := c.Name + " · " + m.House.Desired
		note := choose(c.ID == d.ID, "Applies to all days. Check the schedule in Whisker.", "Confirm this change on "+d.Name+"?")
		s.layer(r, [2]string{name, note}, func(v *View) {
			softSolidCard(v, r, softPeach)
			softParagraph(v, rect(r.Min.X+23, r.Min.Y+28, r.Dx()-46, 81), 33, softInk, true, name)
			softParagraph(v, rect(r.Min.X+23, r.Min.Y+125, r.Dx()-46, 67), 22, softNav, false, note)
			softChip(v, rect(r.Min.X+22, r.Max.Y-88, 282, 62), "Cancel", "cancel-option", 23, false)
			softChip(v, rect(r.Max.X-306, r.Max.Y-88, 282, 62), "Confirm", "apply-option", 23, true)
		})
		return true
	}
	return false
}

func (s *softScene) robotSettings(d house.LitterObservation) {
	m := s.m
	p := m.Portrait
	x, w := choose(p, 28, 32), choose(p, 744, 1216)
	head := rect(x, 105, w, 105)
	status := fallback(m.House.Message, "Settings reflect Home Assistant readings")
	if status == "Confirm" {
		status = "The equipment changed. Select an option again."
	}
	s.layer(head, [2]string{d.Name, status}, func(v *View) {
		label(v, x, 139, 44, w, true, false, softInk, "Robot settings")
		label(v, x, 187, 23, w, false, false, softNav, status)
	})
	if d.Details == nil || len(d.Details.Settings) == 0 {
		r := rect(x, 220, w, 192)
		s.layer(r, nil, func(v *View) {
			softSolidCard(v, r, softLavender)
			softArt(v, "Settings", x+71, r.Min.Y+75, 93)
			label(v, x+139, r.Min.Y+72, 32, w-160, true, false, softInk, "No settings shared")
		})
		return
	}
	rows := d.Details.Settings
	row := choose(p, 190, 132)
	vp := s.vp
	body := rect(x, 218, w, choose(p, 928, 462))
	vp.Bounds, vp.BandHeight, vp.Bands = body, row, len(rows)
	vp.MaxOffset = max(0, row*len(rows)-body.Dy())
	vp.key = func(i int) any {
		c := rows[i]
		return [5]string{c.ID, c.Name, c.Current, strings.Join(c.Options, "\x00"), strconv.FormatBool(robotPending(m.House.Message))}
	}
	vp.identity = vp.key
	vp.paint = func(v *View, i int) {
		c := rows[i]
		r := rect(x, v.Rect.Min.Y, w, row-11)
		y := r.Min.Y
		softSolidCard(v, r, softLavender)
		label(v, x+17, y+26, 25, w*2/3-33, true, false, softInk, c.Name)
		label(v, x+w*2/3, y+26, 21, w/3-20, false, false, softNav, c.Current)
		if len(c.Options) == 0 {
			label(v, x+17, y+72, 21, w-34, false, false, softNav, "Control unavailable")
			return
		}
		cols := min(choose(p, 4, 8), len(c.Options))
		step := (w - 28) / cols
		for j, option := range c.Options {
			selected := option == c.Current
			action := choose(selected || robotPending(m.House.Message), "", "option/"+c.ID+"/"+strconv.Itoa(j))
			softChip(v, rect(x+14+j%cols*step, y+53+j/cols*58, step-9, 50), option, action, 20, selected)
		}
	}
}

func (s *softScene) petProfiles() {
	m := s.m
	p := m.Portrait
	list := m.House.Catalog.Pets
	pet := m.PetProfile()
	x, w := choose(p, 28, 32), choose(p, 744, 1216)
	r := rect(x, 105, w, 112)
	s.layer(r, struct {
		list   *house.PetList
		offset int
	}{list, m.Nav.Offset}, func(v *View) {
		label(v, x, 132, 45, w, true, false, softInk, "Pet profiles")
		if len(list.Rows) == 0 {
			label(v, x, 190, 24, w, false, false, softNav, "Pet profiles unavailable")
			return
		}
		group := m.Nav.Offset / 4 * 4
		step := (w - choose(len(list.Rows) > 4, 130, 0)) / 4
		for i, item := range list.Rows[group:min(len(list.Rows), group+4)] {
			softChip(v, rect(x+i*step, 165, step-10, 51), item.Name, "pet/"+item.ID, 21, item.ID == pet.ID)
		}
		if len(list.Rows) > 4 {
			next := (group + 4) % len(list.Rows)
			if group+4 >= len(list.Rows) {
				next = 0
			}
			softChip(v, rect(x+w-123, 165, 123, 51), "More pets", "pet/"+list.Rows[next].ID, 20, false)
		}
	})
	if pet.ID == "" {
		return
	}
	profile, weight, visits := rect(x, 238, 387, 442), rect(x+405, 238, 397, 442), rect(x+820, 238, 396, 442)
	if p {
		profile, weight, visits = rect(x, 238, w, 246), rect(x, 504, w, 305), rect(x, 829, w, 317)
	}
	art := m.HouseApps.Art
	if m.HouseApps.Photo != pet.ID {
		art = nil
	}
	key := struct {
		list              *house.PetList
		id, photo, status string
		art               *image.RGBA
	}{list, pet.ID, m.HouseApps.Photo, m.HouseApps.Status, art}
	s.layer(profile, key, func(v *View) {
		softSolidCard(v, profile, softRose)
		y := profile.Min.Y
		tx := x + 24
		if p {
			tx = x + 196
			if art != nil {
				v.cover(x+23, y+28, 140, art)
			} else {
				softArt(v, "litter", x+94, y+100, 131)
			}
		} else {
			if art != nil {
				v.cover(x+28, y+19, 125, art)
			} else {
				softArt(v, "litter", x+87, y+80, 119)
			}
			y += 144
		}
		width := profile.Max.X - tx - 25
		softParagraph(v, rect(tx, y+16, width, 67), 32, softInk, true, pet.Name)
		label(v, tx, y+96, 22, width, false, false, softNav, pet.Breed)
		last := "No timestamped sighting"
		if t, err := time.Parse(time.RFC3339, pet.LastSeen); err == nil {
			last = "Last observed " + t.Format("Jan 2 15:04")
			if pet.LastRoom != "" {
				last += " · " + pet.LastRoom
			}
		}
		softParagraph(v, rect(tx, y+116, width, 48), 21, softInk, false, last)
		softParagraph(v, rect(tx, y+166, width, 45), 19, softNav, false, pet.Observation)
		if pet.Reference && art == nil {
			softChip(v, rect(x+20, profile.Max.Y-63, choose(p, 162, 180), 48), choose(m.HouseApps.Photo == pet.ID && m.HouseApps.Status != "", "Retry photo", "Reference photo"), "Pet photo", 18, false)
		}
	})
	s.profileChart(weight, list, pet, true)
	s.profileChart(visits, list, pet, false)
}
func (s *softScene) profileChart(r image.Rectangle, list *house.PetList, pet house.Pet, weight bool) {
	s.layer(r, struct {
		list   *house.PetList
		id     string
		weight bool
	}{list, pet.ID, weight}, func(v *View) {
		softSolidCard(v, r, choose(weight, softLavender, softMint))
		x, y, w := r.Min.X, r.Min.Y, r.Dx()
		label(v, x+19, y+30, 27, w-42, true, false, softInk, choose(weight, "Recorded weight", "Visits today"))
		value := pet.Visits
		if weight {
			value = strings.TrimSpace(pet.Weight + " " + pet.Unit)
			if pet.Weight == "" {
				value = ""
			}
		}
		label(v, x+19, y+92, 45, w-42, true, false, softInk, fallback(value, "Unavailable"))
		lo, hi, count := 1e6, 0., 0
		for _, d := range pet.History {
			if n, err := strconv.ParseFloat(choose(weight, d.Weight, d.Visits), 64); err == nil {
				lo, hi, count = min(lo, n), max(hi, n), count+1
			}
		}
		if count == 0 {
			label(v, x+20, y+160, 23, w-44, false, false, softNav, "No recorded samples")
			return
		}
		if weight {
			lo -= .25
			hi += .25
		} else {
			lo = 0
		}
		if count == 1 {
			label(v, x+20, y+133, 18, w-44, false, false, softNav, "History starts with this reading")
		}
		base := r.Max.Y - 56
		v.line(x+18, base, r.Max.X-23, base, 2, 0x9d87b4)
		oldX, oldY := 0, 0
		step := (w - 42) / 7
		for i, d := range pet.History {
			if i >= 7 {
				break
			}
			raw := choose(weight, d.Weight, d.Visits)
			n, err := strconv.ParseFloat(raw, 64)
			px := x + 19 + i*step + step/2
			label(v, px, base+25, 16, step-3, true, true, softNav, d.Date)
			if err != nil {
				oldX = 0
				continue
			}
			py := base - 10 - int(float64(base-y-171)*(n-lo)/max(.01, hi-lo))
			if weight {
				if oldX != 0 {
					v.line(oldX, oldY, px, py, 3, 0x5f42ab)
				}
				v.solidRounded(rect(px-5, py-5, 10, 10), 5, 0x5f42ab)
			} else {
				v.solidRounded(rect(px-10, py, 20, base-py), 4, 0x398770)
			}
			label(v, px, py-17, 16, step-4, true, true, softInk, raw)
			oldX, oldY = px, py
		}
	})
}
