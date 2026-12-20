//go:build linux && tsv01_pilot && payload && (eve_synthetic || eve_native) && !eve_glass_primary

package glass

import (
	"image"
	"strconv"
	"strings"
)

var settingsColors = [...]int{softLavender, softSkyBlue, softPeach, softMint, softRose, softLavender}

func (s *softScene) settings(v *View) {
	m := s.m
	if m.Nav.Depth == 0 {
		s.settingsGrid()
		return
	}
	p := m.Portrait
	heading, body := rect(356, 108, 892, 100), rect(356, 228, 892, 432)
	if p {
		heading, body = rect(28, 108, 744, 140), rect(28, 272, 744, 792)
	}
	route := m.Nav.route()
	category, _ := findSettingsCategory(route)
	for _, c := range kitchenSettingsCategories {
		if c.route == route {
			category = c
			break
		}
	}
	if route == "Appearance" {
		category.label = "Rendering quality"
		category.description = choose(m.Prefs.Locked, "Locked by the device PIN policy.", "Choose the motion cadence. Reduced motion takes precedence.")
	} else if route == "More preferences" {
		category.description = "Additional native settings availability"
	}
	editor := m.UI.Editing.Key != "" || m.UI.Loading || m.UI.Pending != ""
	if !p {
		s.settingsSidebar(m.Nav.Stack[0], editor)
	}
	if editor {
		s.settingsEditor(v, heading, body)
		return
	}
	title := fallback(category.label, route)
	note := category.description
	if m.UI.Hint != "" {
		note = m.UI.Hint
	}
	s.settingsHeading(heading, title, note)
	s.settingsDetails(body, route)
}

func softChevron(v *View, x, y int) {
	v.line(x-5, y-8, x+3, y, 3, softNav)
	v.line(x+3, y, x-5, y+8, 3, softNav)
}

func (s *softScene) settingsGrid() {
	p := s.m.Portrait
	bounds := rect(32, 108, 1216, 546)
	if p {
		bounds = rect(28, 108, 744, 1026)
	}
	cols, pitch, gap := choose(p, 1, 3), choose(p, 174, 286), choose(p, 18, 26)
	vp := s.vp
	vp.Bounds, vp.BandHeight, vp.Bands = bounds, pitch, len(kitchenSettingsCategories)/cols
	vp.MaxOffset = max(0, vp.Bands*pitch-gap-bounds.Dy())
	vp.key = func(i int) any { return "settings/categories/" + strconv.Itoa(i) }
	vp.identity = vp.key
	vp.paint = func(v *View, index int) {
		for j := range cols {
			i := index*cols + j
			c := kitchenSettingsCategories[i]
			step := (bounds.Dx() + 16) / cols
			r := rect(bounds.Min.X+j*step, v.Rect.Min.Y, step-16, pitch-gap)
			softCard(v, r, settingsColors[i])
			y := r.Min.Y + r.Dy()/2 - 4
			softArt(v, c.icon, r.Min.X+66, y, choose(p, 96, 108))
			x, width := r.Min.X+127, r.Dx()-167
			first, rest := softWrap(c.label, 32, width, true)
			label(v, x, y-choose(rest == "", 27, 48), 32, width, true, false, softInk, first)
			if rest != "" {
				label(v, x, y-13, 32, width, true, false, softInk, rest)
			}
			softParagraph(v, rect(x, y+choose(rest == "", 1, 11), width, choose(p, 51, 81)), 23, softInk, false, c.description)
			softChevron(v, r.Max.X-24, y)
			v.hit(r.Min.X, r.Min.Y, r.Dx(), r.Dy(), "category/"+c.route)
		}
	}
}

func (s *softScene) settingsSidebar(selected string, editor bool) {
	r := rect(32, 108, 300, 572)
	s.layer(r, struct {
		selected string
		editor   bool
	}{selected, editor}, func(v *View) {
		softCard(v, r, softLavender)
		label(v, 54, 147, 30, 250, true, false, softInk, "Categories")
		for i, c := range kitchenSettingsCategories {
			row := rect(48, 181+i*79, 266, 67)
			if selected == c.route {
				softCard(v, row, settingsColors[i])
			}
			y := row.Min.Y + row.Dy()/2 - 3
			softArt(v, c.icon, row.Min.X+33, y, 55)
			label(v, row.Min.X+62, y, 21, row.Dx()-91, true, false, softInk, c.label)
			if !editor {
				softChevron(v, row.Max.X-19, y)
				v.hit(row.Min.X, row.Min.Y, row.Dx(), row.Dy(), "category/"+c.route)
			}
		}
	})
}

func (s *softScene) settingsHeading(r image.Rectangle, title, note string) {
	p := s.m.Portrait
	s.layer(r, [2]string{title, note}, func(v *View) {
		softCard(v, r, softPeach)
		width := r.Dx() - 48
		first, rest := softWrap(note, 21, width, false)
		titleY := choose(p, 47, choose(rest == "", 33, 28))
		label(v, r.Min.X+24, r.Min.Y+titleY, choose(p, 42, 37), width, true, false, softInk, title)
		if rest == "" {
			label(v, r.Min.X+24, r.Min.Y+choose(p, 94, 69), 21, width, false, false, softNav, first)
		} else {
			softParagraph(v, rect(r.Min.X+24, r.Min.Y+choose(p, 78, 48), width, 48), 21, softNav, false, note)
		}
	})
}

type settingsDetailRow struct {
	Option
	note, action string
	selected     bool
}

func (s *softScene) settingsDetails(bounds image.Rectangle, route string) {
	m := s.m
	rows := []settingsDetailRow{}
	if route == "Appearance" {
		for _, profile := range settingsProfiles {
			selected := requestedSettingsFPS(m.FPS) == profile.fps
			action := choose(m.Prefs.Locked || selected, "", profile.action)
			rows = append(rows, settingsDetailRow{Option: row("", profile.title, choose(selected, "Selected", "")), note: profile.detail, action: action, selected: selected})
		}
	} else {
		for _, option := range m.options() {
			action := choose(option.Key == "", "", "pref/"+option.Key)
			if m.Prefs.Locked && (option.Step != 0 || option.Key == "tone") {
				option.Value, action = "Locked", ""
			}
			rows = append(rows, settingsDetailRow{Option: option, note: kitchenPreferenceNote(option), action: action})
		}
	}

	p := m.Portrait
	pitch, gap := choose(p, 204, 112), choose(p, 24, 16)
	compact := p && (route == "Terminal" || route == "Assistant" || route == "More preferences")
	if compact {
		pitch, gap = 119, 15
		bounds.Max.Y = 1146
	}
	vp := s.vp
	vp.Bounds, vp.BandHeight, vp.Bands = bounds, pitch, len(rows)
	vp.MaxOffset = max(0, len(rows)*pitch-gap-bounds.Dy())
	vp.key = func(i int) any { return rows[i] }
	vp.identity = func(i int) any { return [3]string{route, rows[i].Title, rows[i].action} }
	vp.paint = func(v *View, i int) {
		r := v.Rect
		r.Max.Y -= gap
		v.softSettingsRow(r, rows[i], p && !compact)
	}
}

func kitchenPreferenceNote(o Option) string {
	switch o.Title {
	case "Orientation":
		return "Follows the native display."
	}
	switch o.Key {
	case "brightness":
		return "Adjust the screen’s backlight."
	case "after":
		return "Time before the screen goes idle."
	case "hours":
		return "Use 24-hour time on this terminal."
	case "volume":
		return "Adjust the terminal’s speaker level."
	case "motion":
		return "Limit interface animation."
	case "allow":
		return "The physical switch always takes priority."
	case "wakeEnabled":
		return "Listen for the wake phrase when voice is available."
	case "wakeSensitivity":
		return "Choose how readily the wake phrase is detected."
	}
	return ""
}

func (v *View) softSettingsRow(r image.Rectangle, o settingsDetailRow, portrait bool) {
	tone := choose(o.selected, softMint, softSkyBlue)
	softCard(v, r, tone)
	x, y := r.Min.X+24, r.Min.Y
	titleWidth := r.Dx() - 48
	readoutX := x
	readoutY := y + 124
	if !portrait {
		titleWidth = r.Dx()/2 - 37
		readoutX, readoutY = r.Min.X+r.Dx()/2, y+45
		if o.note == "" && (!o.Toggle && (o.Step == 0 || o.Choices != "") || o.action == "") {
			readoutX = r.Min.X + r.Dx()*43/100
			titleWidth = readoutX - x - 16
		}
	}
	titleY := y + choose(portrait, 43, choose(o.note == "", 45, 26))
	titleSize := choose(portrait, 33, 28)
	if o.note == "" {
		first, rest := softWrap(o.Title, titleSize, titleWidth, true)
		if rest != "" {
			label(v, x, titleY-16, titleSize, titleWidth, true, false, softInk, first)
			label(v, x, titleY+16, titleSize, titleWidth, true, false, softInk, rest)
		} else {
			label(v, x, titleY, titleSize, titleWidth, true, false, softInk, first)
		}
	} else {
		label(v, x, titleY, titleSize, titleWidth, true, false, softInk, o.Title)
	}
	if o.note != "" {
		softParagraph(v, rect(x, titleY+14, titleWidth, choose(portrait, 50, 49)), 21, softNav, false, o.note)
	}

	width := r.Max.X - readoutX - choose(o.action != "", 49, 24)
	switch {
	case o.action != "" && o.Toggle:
		v.softToggle(rect(readoutX, readoutY-19, 76, 38), o.Level == 1)
		label(v, readoutX+93, readoutY, 23, width-93, true, false, softInk, o.Value)
	case o.action != "" && o.Step > 0 && o.Choices == "":
		label(v, readoutX, readoutY, 23, 87, true, false, softInk, o.Value)
		v.softSlider(rect(readoutX+92, readoutY-18, width-106, 36), o.Option, o.Level)
	default:
		// Give measured readouts their own inset and center short values in
		// the same space that can contain longer diagnostic output.
		first, rest := softWrap(o.Value, 23, width, false)
		if rest == "" {
			label(v, readoutX, readoutY, 23, width, false, false, softInk, first)
		} else {
			softParagraph(v, rect(readoutX, readoutY-choose(portrait, 25, 23), width, choose(portrait, 79, 51)), 23, softInk, false, o.Value)
		}
	}
	if o.action != "" {
		softChevron(v, r.Max.X-24, readoutY)
		v.hit(r.Min.X, r.Min.Y, r.Dx(), r.Dy(), o.action)
	}
}

func (v *View) softToggle(r image.Rectangle, on bool) {
	x, y := r.Min.X, r.Min.Y
	v.box(x, y, r.Dx(), r.Dy(), r.Dy()/2, softNav, 1, false)
	v.box(x+2, y+2, r.Dx()-4, r.Dy()-4, r.Dy()/2-2, choose(on, violet, 0xd5c4e3), 1, false)
	d := r.Dy() - 10
	v.box(choose(on, r.Max.X-d-5, x+5), y+5, d, d, d/2, white, 1, false)
}

func (v *View) softSlider(r image.Rectangle, o Option, value int) {
	y := r.Min.Y + r.Dy()/2
	x := r.Min.X + (r.Dx()-1)*(min(o.Max, max(o.Min, value))-o.Min)/(o.Max-o.Min)
	v.box(r.Min.X, y-5, r.Dx(), 10, 5, 0xcdbbe5, 1, false)
	v.box(r.Min.X, y-5, max(5, x-r.Min.X), 10, 5, violet, 1, false)
	v.box(x-12, y-12, 24, 24, 12, softNav, 1, false)
	v.box(x-9, y-9, 18, 18, 9, white, 1, false)
}

func (s *softScene) settingsEditor(root *View, heading, body image.Rectangle) {
	m, u := s.m, s.m.UI
	editor := rect(body.Min.X, body.Min.Y, body.Dx(), 338)
	x, y := editor.Min.X+26, editor.Min.Y+25
	if u.Loading || u.Pending != "" {
		title, note := "Waiting for Home Assistant", "Cancel to return to Settings."
		if u.Pending != "" {
			title = "Device approval"
			note = choose(m.Prefs.Waiting, "Too many PIN attempts. Try again later.", "Continue to the native device PIN prompt.")
		}
		s.settingsHeading(heading, title, note)
		s.layer(editor, struct {
			ui      SettingsUI
			waiting bool
		}{u, m.Prefs.Waiting}, func(v *View) {
			softCard(v, editor, softSkyBlue)
			if u.Editing.Key != "" {
				label(v, x, y+26, 25, editor.Dx()-52, true, false, softInk, preferenceDisplay(u.Editing, u.Draft))
			}
			softChip(v, rect(x, y+94, 142, 55), "Cancel", "Cancel", 23, false)
			if u.Pending != "" && !m.Prefs.Waiting {
				softChip(v, rect(x+158, y+94, 142, 55), "Continue", "Continue", 23, true)
			}
		})
		return
	}

	o, n := u.Editing, u.Draft
	s.settingsHeading(heading, o.Title, kitchenPreferenceNote(o))
	s.layer(editor, o, func(v *View) {
		softCard(v, editor, softSkyBlue)
		label(v, x, y+16, 23, editor.Dx()-52, false, false, softNav, "Current value  ·  "+preferenceDisplay(o, o.Level))
	})
	controls := rect(x, y+48, editor.Dx()-52, 239)
	track := rect(x+82, y+103, controls.Dx()-164, 58)
	s.layer(controls, u, func(v *View) {
		label(v, x, y+72, 34, controls.Dx(), true, false, softInk, preferenceDisplay(o, n))
		switch {
		case o.Toggle:
			v.softToggle(rect(x+9, y+110, 88, 44), n == 1)
			v.hit(x, y+103, 108, 58, choose(n == 1, "Less", "More"))
		case o.Choices != "":
			choices := strings.Split(o.Choices, "|")
			step := controls.Dx() / len(choices)
			for i := range choices {
				softChip(v, rect(x+i*step, y+103, step-6, 58), preferenceDisplay(o, i), "value/"+strconv.Itoa(i), 21, i == n)
			}
			if len(choices) > 6 {
				softChip(v, rect(x, y+167, 60, 48), "−", choose(n > o.Min, "Less", ""), 25, false)
				softChip(v, rect(x+70, y+167, 60, 48), "+", choose(n < o.Max, "More", ""), 25, false)
			}
		default:
			v.softSlider(track, o, n)
			softChip(v, rect(x, y+103, 60, 58), "−", choose(n > o.Min, "Less", ""), 25, false)
			softChip(v, rect(controls.Max.X-60, y+103, 60, 58), "+", choose(n < o.Max, "More", ""), 25, false)
			label(v, track.Min.X, y+182, 19, track.Dx(), false, false, softNav, o.Display(o.Min))
			label(v, track.Max.X-26, y+182, 19, 62, false, true, softNav, o.Display(o.Max))
		}
		if u.Hint != "" {
			label(v, x+326, y+246, 20, controls.Dx()-326, false, false, softNav, u.Hint)
		}
		softChip(v, rect(x, y+220, 142, 55), "Cancel", "Cancel", 23, false)
		valid := o.Valid(n) && o.Level != n
		softChip(v, rect(x+158, y+220, 142, 55), "Apply", choose(valid, "Apply", ""), 23, valid)
	})
	if o.Choices == "" && !o.Toggle && o.Max > o.Min {
		root.preferenceSlider = houseSlider{Rectangle: track, min: o.Min, steps: (o.Max - o.Min) / o.Step, step: o.Step}
	}
}
