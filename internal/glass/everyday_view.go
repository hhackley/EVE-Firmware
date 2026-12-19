package glass

import (
	"strconv"
	"time"
)

func (v *View) everydayApp(m Model) {
	w, h := v.Rect.Dx(), v.Rect.Dy()
	agenda := m.Page == "calendar"
	field := choose(agenda, dawn, dusk)
	title := choose(agenda, "Agenda", choose(m.Page == "browser", "Reader", "Recipes"))
	if m.Prefs.Native {
		switch m.Page {
		case "calendar-view":
			title = "Calendar"
		case "reminders":
			title = "Reminders"
		}
		v.houseApp(m, title)
		return
	}
	layers.Lock()
	copy(v.Pix, layers.load(layerKey{layout: everydayShell, field: field, portrait: m.Portrait}).Pix)
	layers.Unlock()

	l := dayLayout{v, w / 2, 151 + (h-H)/5, 78, w - 156}
	v.key(36, 31, 128, "< Back", "Back", violet)
	v.key(w-164, 31, 128, "Home", "Home", violet)
	l.symbolAt(symbol{m.Page, title, choose(agenda, blue, pink)}, w/2-98, 63, 48)
	v.aligned(w/2-65, 63, 30, ink, 175, true, title, true)

	r := m.everyday
	if r == nil {
		if agenda && m.Day != nil && m.Day.ClockValid && !v.lastDraw.IsZero() {
			l.label(65, 32, ink, true, v.lastDraw.Format("Monday, January 2"))
		}
		l.label((l.everydayFooter()-l.y)/2-12, 32, ink, true, choose(agenda, "Calendar unavailable", "Recipes unavailable"))
		l.label((l.everydayFooter()-l.y)/2+42, 22, secondary, false, choose(agenda, "No calendar source is available on this display.", "No recipe source is available on this display."))
		return
	}
	l.label(23, 18, violet, true, "Synthetic preview")
	if agenda {
		l.agendaReview(m, r)
	} else {
		l.recipesReview(m, r)
	}
}

func (l dayLayout) everydayRow(row, top int, title, detail, action string) {
	y := l.y + top + row*choose(l.Rect.Dx() == H, 86, 69)
	l.line(l.x+24, y+63, l.x+l.w-24, y+63, 2, white)
	l.aligned(l.x+24, y+31, 22, ink, choose(action == "", l.w-48, l.w*55/100-30), true, title, true)
	if detail != "" {
		l.text(l.x+l.w*77/100, y+31, 20, secondary, l.w*38/100-24, false, detail)
	}
	if action != "" {
		l.text(l.x+l.w-27, y+31, 23, violet, 30, true, ">")
		l.hit(l.x, y, l.w, 64, action)
	}
}

func (l dayLayout) everydayFooter() int {
	h := l.Rect.Dy()
	return h - 112 - 2*(h-H)/5
}

func (l dayLayout) everydayPages(start, end, count int) {
	y := l.everydayFooter()
	if start > 0 {
		l.key(l.x, y, 150, "Previous page", "Earlier", violet)
	}
	if end < count {
		l.key(l.x+l.w-150, y, 150, "Next page", "More", violet)
	}
}

func (l dayLayout) agendaReview(m Model, r *everydayReview) {
	upcoming := m.Nav.Stack[0] == "Upcoming"
	events := choose(upcoming, r.upcoming, r.today)
	hours24 := m.Day != nil && m.Day.Hours24
	if i := m.reviewIndex("event/", len(events)); i >= 0 {
		e := events[i]
		l.label(113, 40, ink, true, e.Summary)
		l.label(183, 25, violet, true, agendaStamp(e.Start, e.AllDay, hours24, r.now.Location(), true))
		l.label(234, 23, secondary, false, e.Location)
		l.everydayBody(292, 25, e.Description)
		return
	}
	l.label(86, 36, ink, true, choose(upcoming, "Upcoming events", r.now.Format("Monday, January 2")))
	l.label(142, 22, secondary, false, choose(upcoming, "Next six days", "Today's schedule"))
	l.key(l.x+l.w-150, l.y+115, 150, choose(upcoming, "Today", "Upcoming"), choose(upcoming, "Today", "Upcoming"), violet)
	start, end := everydayRows(len(events), m.Nav.Offset)
	if start == end {
		l.label(326, 26, secondary, false, choose(upcoming, "No upcoming events", "No events today"))
	}
	for i, e := range events[start:end] {
		l.everydayRow(i, 221, e.Summary, agendaStamp(e.Start, e.AllDay, hours24, r.now.Location(), upcoming), "event/"+strconv.Itoa(start+i))
	}
	l.everydayPages(start, end, len(events))
}

func agendaStamp(start time.Time, allDay, hours24 bool, zone *time.Location, includeDay bool) string {
	at := start.In(zone)
	stamp := at.Format(choose(hours24, "15:04", "3:04 PM"))
	if allDay {
		// Native date-only values are parsed in local time.
		at = start
		stamp = "All day"
	}
	if includeDay {
		return at.Format("Mon, Jan 2") + "  /  " + stamp
	}
	return stamp
}

func (l dayLayout) recipesReview(m Model, r *everydayReview) {
	i := m.reviewIndex("recipe/", len(r.recipes))
	if i < 0 {
		l.label(90, 36, ink, true, "Choose a recipe")
		start, end := everydayRows(len(r.recipes), m.Nav.Offset)
		if start == end {
			l.label(284, 26, secondary, false, "No recipes available")
		}
		for i, dish := range r.recipes[start:end] {
			l.everydayRow(i, 171, dish.name, dish.preparation, "recipe/"+strconv.Itoa(start+i))
		}
		l.everydayPages(start, end, len(r.recipes))
		return
	}
	dish := r.recipes[i]
	l.label(88, 36, ink, true, dish.name)
	if m.Nav.route() == "Cooking" && len(dish.steps) > 0 {
		step := min(max(0, m.Nav.Offset), len(dish.steps)-1)
		l.label(157, 25, violet, true, "Step "+strconv.Itoa(step+1)+" of "+strconv.Itoa(len(dish.steps)))
		l.everydayBody(257, 32, dish.steps[step])
		y := l.everydayFooter()
		if step > 0 {
			l.key(l.x, y, 172, "Previous step", "Previous step", violet)
		}
		last := step == len(dish.steps)-1
		action := choose(last, "Finish cooking", "Next step")
		l.key(l.x+l.w-172, y, 172, action, action, violet)
		return
	}
	l.label(139, 22, secondary, false, dish.description)
	l.label(176, 19, violet, true, dish.preparation)
	l.aligned(l.x+20, l.y+222, 24, ink, l.w/2, true, "Ingredients", true)
	start, end := everydayRows(len(dish.ingredients), m.Nav.Offset)
	for i, ingredient := range dish.ingredients[start:end] {
		l.everydayRow(i, 252, ingredient, "", "")
	}
	l.everydayPages(start, end, len(dish.ingredients))
	if len(dish.steps) > 0 {
		l.key(l.c-92, l.everydayFooter(), 184, "Start cooking", "Cooking", violet)
	}
}

func (l dayLayout) everydayBody(top, size int, text string) {
	// Bound measurement and line count independently of the fixture contents.
	const maxLines = 6
	if len(text) > 1024 {
		text = text[:1021] + "..."
	}
	lines := wrap(text, (l.w-120)*3/(size*2))
	for i, line := range lines[:min(maxLines, len(lines))] {
		if i == maxLines-1 && len(lines) > maxLines {
			line += "..."
		}
		l.aligned(l.x+60, l.y+top+i*(size+12), size, ink, l.w-120, false, line, true)
	}
}
