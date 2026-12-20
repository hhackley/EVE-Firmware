//go:build linux && tsv01_pilot && payload && (eve_synthetic || eve_native) && !eve_glass_primary

package glass

import (
	"image"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

func (s *softScene) calendarSoft(now time.Time) {
	m := s.m
	p := m.Portrait
	x := choose(p, 28, 32)
	w := choose(p, 744, 1216)
	area := rect(x, 108, w, choose(p, 1038, 572))
	a := m.HouseApps.Agenda
	c := m.calendar()
	from, _, observed := m.agendaWindow()
	status := m.HouseApps.Status
	if c != nil && status == "" && !observed.IsZero() &&
		agendaMidnight(now.In(observed.Location())).After(agendaMidnight(observed)) {
		status = "Last retrieved " + observed.Format("Mon, Jan 2") + " · Refresh for current dates"
	}
	switch {
	case a == nil:
		title, detail := "Loading calendars", "Retrieving the shared calendar sources from EVE Core."
		if status != "" && status != "Loading calendars" {
			title, detail = "Calendar unavailable", status
		}
		s.calendarState(area, title, detail, status != "Loading calendars")
	case a.Problem != "":
		s.calendarState(area, "Calendar unavailable", a.Problem, true)
	case m.Nav.Depth == 0 && len(a.Calendars) == 0:
		s.calendarState(area, "No shared calendars", "Calendar sources are managed through Home Assistant.", true)
	case m.Nav.Depth == 0:
		s.calendarSources(area, status)
	case c == nil:
		s.calendarState(area, "Calendar no longer shared", "Go back to choose an available calendar.", true)
	case c.Offline:
		s.calendarState(area, "Source unavailable", c.Name+" · Home Assistant could not provide events from this calendar.", true)
	case from.IsZero():
		s.calendarState(area, "Calendar date unavailable", "The calendar response did not include a valid date.", true)
	default:
		rows, _ := m.agendaEvents()
		if strings.HasPrefix(m.Nav.route(), "event/") {
			item := m.HouseApps.AgendaSelection
			if item != nil && slices.Contains(rows, *item) {
				s.calendarEvent(area, *c, *item, observed.Location(), status)
			} else {
				s.calendarState(area, "Event no longer available", "Go back to view the latest schedule.", false)
			}
			return
		}
		if m.Page == "calendar-view" {
			s.calendarDay(area, *c, rows, from, observed, now, status)
		} else {
			upcoming := m.Nav.Depth > 1 && m.Nav.Stack[1] == "Upcoming"
			current := agendaMidnight(now.In(observed.Location())).Equal(agendaMidnight(observed))
			s.calendarAgenda(area, *c, rows, from, upcoming, current, status)
		}
	}
}

func (s *softScene) calendarState(area image.Rectangle, title, body string, retry bool) {
	x, y, w := area.Min.X, area.Min.Y, area.Dx()
	r := rect(x, y+88, w, choose(s.m.Portrait, 333, 287))
	s.layer(rect(x, y, w, 70), nil, func(v *View) {
		label(v, x, y+34, 48, w, true, false, softInk, "Calendars")
	})
	s.layer(r, struct {
		title, body string
		retry       bool
	}{title, body, retry}, func(v *View) {
		y := r.Min.Y
		softSolidCard(v, r, softSkyBlue)
		softArt(v, "calendar-view", x+84, y+92, 118)
		softParagraph(v, rect(x+157, y+28, w-188, 85), 35, softInk, true, title)
		softParagraph(v, rect(x+159, y+113, w-192, r.Dy()-195), 25, softNav, false, body)
		if retry {
			softChip(v, rect(x+159, r.Max.Y-72, 147, 54), "Refresh", "Reload", 22, true)
		}
	})
}

func (s *softScene) calendarBar(r image.Rectangle, title, status, toggle, action string) {
	x, y, w := r.Min.X, r.Min.Y, r.Dx()
	s.layer(r, [4]string{title, status, toggle, action}, func(v *View) {
		space := choose(toggle != "", 316, 160)
		label(v, x, y+24, 42, w-space, true, false, softInk, title)
		if status != "" {
			label(v, x+1, y+63, 20, w-8, false, false, softNav, status)
		}
		softChip(v, rect(r.Max.X-130, y+1, 130, 50), "Refresh", "Reload", 20, false)
		if toggle != "" {
			softChip(v, rect(r.Max.X-289, y+1, 147, 50), toggle, action, 20, true)
		}
	})
}

func (s *softScene) calendarSources(r image.Rectangle, status string) {
	m := s.m
	s.calendarBar(rect(r.Min.X, r.Min.Y, r.Dx(), 83), "Calendars", status, choose(m.Page == "calendar", "Reminders", ""), "soft/open/reminders")
	r.Min.Y += 93
	rows := m.HouseApps.Agenda.Calendars
	var list []calendarRow
	y := 0
	for i, c := range rows {
		note := c.Area
		if c.Offline {
			note = "Unavailable"
		}
		list = append(list, calendarRow{top: y, height: 109, title: c.Name, meta: note, action: "calendar/" + c.ID, tone: choose(c.Offline, softLavender, calendarPastel(i)), icon: "calendar-view"})
		y += 109
	}
	s.calendarRows(r, list)
}

func calendarPastel(i int) int {
	return [...]int{softLavender, softMint, softPeach, softSkyBlue}[i%4]
}

func (s *softScene) calendarDay(area image.Rectangle, c AgendaCalendar, events []AgendaEvent, day, observed, now time.Time, status string) {
	x, y, w := area.Min.X, area.Min.Y, area.Dx()
	s.calendarBar(rect(x, y, w, 80), day.Format("January 2006"), status, "", "")
	dates := rect(x, y+87, w, 85)
	s.calendarDates(dates, observed, now)
	side, body := rect(x, dates.Max.Y+18, 300, area.Max.Y-dates.Max.Y-18),
		image.Rect(x+320, dates.Max.Y+18, area.Max.X, area.Max.Y)
	if !s.m.Portrait && len(events) != 0 {
		s.calendarDayColumns(side.Union(body), side, body, c, events, day)
		return
	}
	if s.m.Portrait {
		side = rect(x, dates.Max.Y+19, w, 143)
		body = image.Rect(x, side.Max.Y+17, area.Max.X, area.Max.Y)
	}
	s.calendarSummary(side, c, day, events, false)
	var rows []calendarRow
	y = 0
	for _, allDay := range []bool{true, false} {
		first := true
		for i, e := range events {
			_, all := agendaDate(e.Start, observed.Location())
			if all != allDay {
				continue
			}
			if first {
				rows = append(rows, calendarRow{top: y, height: 47, title: choose(allDay, "All day", "Timed events")})
				y += 47
				first = false
			}
			item := s.calendarEventRow(y, i, e, c, observed.Location(), false)
			rows = append(rows, item)
			y += item.height
		}
	}
	s.calendarSchedule(body, rows, status)
}

func (s *softScene) calendarDayColumns(bounds, left, right image.Rectangle, c AgendaCalendar, events []AgendaEvent, day time.Time) {
	allDay := []calendarRow{
		{height: 157, title: day.Format("January 2"), time: day.Format("Monday"), meta: c.Name, tone: softSkyBlue, summary: true, limited: c.More},
		{top: 157, height: 47, title: "All day"},
	}
	timed := []calendarRow{{height: 47, title: "Timed events"}}
	leftY, rightY := 204, 47
	for i, event := range events {
		_, all := agendaDate(event.Start, day.Location())
		if all {
			row := s.calendarEventRow(leftY, i, event, c, day.Location(), false)
			allDay = append(allDay, row)
			leftY += row.height
		} else {
			row := s.calendarEventRow(rightY, i, event, c, day.Location(), false)
			timed = append(timed, row)
			rightY += row.height
		}
	}
	if len(allDay) == 2 {
		allDay = append(allDay, calendarRow{top: leftY, height: 49, meta: "No all-day events"})
	}
	if len(timed) == 1 {
		timed = append(timed, calendarRow{top: rightY, height: 49, meta: "No timed events"})
	}
	s.calendarColumns(bounds, calendarColumn{left, allDay}, calendarColumn{right, timed})
}

func (s *softScene) calendarDates(r image.Rectangle, observed, now time.Time) {
	m := s.m
	index := m.HouseApps.CalendarDay
	base := agendaMidnight(observed)
	today := agendaMidnight(now.In(observed.Location()))
	x, y, w := r.Min.X, r.Min.Y, r.Dx()
	key := struct {
		base, today time.Time
		day         int
	}{base, today, index}
	s.layer(r, key, func(v *View) {
		moveW := choose(m.Portrait, 55, 105)
		if index > 0 {
			softChip(v, rect(x, y+13, moveW, 57), choose(m.Portrait, "‹", "‹ Earlier"), "Earlier date", 21, false)
		}
		if index+1 < agendaDayCount {
			softChip(v, rect(r.Max.X-moveW, y+13, moveW, 57), choose(m.Portrait, "›", "Later ›"), "Later date", 21, false)
		}
		step := (w - 2*(moveW+8) + 7) / agendaDayCount
		for i := range agendaDayCount {
			day := base.AddDate(0, 0, i)
			cell := rect(x+moveW+8+i*step, y, step-7, 81)
			isToday := today.Equal(day)
			tone := choose(i == index, 0x6246ea, choose(isToday, softMint, softLavender))
			ink := choose(i == index, white, softInk)
			softSolidCard(v, cell, tone)
			cx := cell.Min.X + cell.Dx()/2
			label(v, cx, y+16, choose(m.Portrait, 16, 18), cell.Dx()-8, true, true, ink, day.Format("Mon"))
			label(v, cx, y+42, 30, cell.Dx()-9, true, true, ink, day.Format("2"))
			if isToday {
				label(v, cx, y+64, 15, cell.Dx()-9, true, true, ink, "Today")
			}
			v.hit(cell.Min.X, cell.Min.Y, cell.Dx(), cell.Dy()-3, "calendar-date/"+strconv.Itoa(i))
		}
	})
}

func (s *softScene) calendarAgenda(area image.Rectangle, c AgendaCalendar, events []AgendaEvent, from time.Time, upcoming, current bool, status string) {
	x, y, w := area.Min.X, area.Min.Y, area.Dx()
	title, toggle := choose(current, "Today’s agenda", "Agenda"), "Upcoming"
	if upcoming {
		title, toggle = choose(current, "Upcoming events", "Retrieved schedule"), choose(current, "Today", "First day")
	}
	s.calendarBar(rect(x, y, w, 83), title, status, toggle, choose(upcoming, "Today", "Upcoming"))
	summary, body := rect(x, y+96, 300, area.Dy()-96),
		image.Rect(x+320, y+96, area.Max.X, area.Max.Y)
	if s.m.Portrait {
		summary = rect(x, y+96, w, 144)
		body = image.Rect(x, summary.Max.Y+20, area.Max.X, area.Max.Y)
	}
	s.calendarSummary(summary, c, from, events, upcoming)
	s.calendarSchedule(body, s.calendarAgendaRows(c, events, from), status)
}

func (s *softScene) calendarAgendaRows(c AgendaCalendar, events []AgendaEvent, from time.Time) []calendarRow {
	var rows []calendarRow
	pos := 0
	var group time.Time
	for i, e := range events {
		at, _ := agendaDate(e.Start, from.Location())
		date := agendaMidnight(at)
		if date.Before(from) {
			date = from
		}
		if date != group {
			rows = append(rows, calendarRow{top: pos, height: 55, title: date.Format("Monday, January 2")})
			pos += 55
			group = date
		}
		item := s.calendarEventRow(pos, i, e, c, from.Location(), true)
		rows = append(rows, item)
		pos += item.height
	}
	return rows
}

func (s *softScene) calendarSummary(r image.Rectangle, c AgendaCalendar, from time.Time, events []AgendaEvent, upcoming bool) {
	m := s.m
	allDay := 0
	for _, e := range events {
		if _, all := agendaDate(e.Start, from.Location()); all {
			allDay++
		}
	}
	title := from.Format("Monday")
	date := from.Format("January 2")
	if upcoming {
		title = "Next six days"
		date = from.Format("Jan 2") + " – " + from.AddDate(0, 0, agendaDayCount-2).Format("Jan 2")
	}
	s.layer(r, struct {
		title, date, name string
		count, all        int
		more              bool
	}{title, date, c.Name, len(events), allDay, c.More}, func(v *View) {
		x, y := r.Min.X, r.Min.Y
		softSolidCard(v, r, softSkyBlue)
		softArt(v, "calendar-view", x+64, y+59, 83)
		right := x + 21
		if m.Portrait {
			right = x + 123
		} else {
			y += 112
		}
		width := r.Max.X - right - 20
		label(v, right, y+27, 31, width, true, false, softInk, title)
		label(v, right, y+65, 27, width, true, false, softInk, date)
		if m.Portrait {
			label(v, right, y+102, 20, choose(m.Page == "calendar", width-153, width), false, false, softNav, c.Name)
			if c.More {
				label(v, right, y+124, 16, width-153, false, false, softNav, "Showing up to 25 events")
			}
		} else {
			softParagraph(v, rect(right, y+100, width, 72), 22, softNav, true, c.Name)
			count := strconv.Itoa(len(events)) + " scheduled"
			if allDay > 0 {
				count += " · " + strconv.Itoa(allDay) + " all day"
			}
			label(v, right, y+195, 19, width, false, false, softInk, count)
			if c.More {
				label(v, right, y+227, 19, width, false, false, softNav, "Showing up to 25 events")
			}
		}
		if m.Page == "calendar" {
			softChip(v, rect(r.Max.X-151, r.Max.Y-61, 136, 52), "Reminders", "soft/open/reminders", 19, false)
		}
	})
}

func calendarEventTime(e AgendaEvent, zone *time.Location, h24, showDate bool) string {
	start, all := agendaDate(e.Start, zone)
	end, endAll := agendaDate(e.End, zone)
	if start.IsZero() {
		return ""
	}
	if all {
		if !showDate {
			return "All day"
		}
		date := start.Format("Mon, Jan 2")
		// A calendar date-only end is exclusive.
		if endAll && end.After(start.AddDate(0, 0, 1)) {
			date += " – " + end.AddDate(0, 0, -1).Format("Mon, Jan 2")
		}
		return date + " · All day"
	}
	pattern := choose(h24, "15:04", "3:04 PM")
	_, offset := start.Zone()
	_, endOffset := end.Zone()
	if !end.IsZero() && !endAll && offset != endOffset {
		pattern += " MST"
	}
	a := start.Format(pattern)
	if showDate || !end.IsZero() && !endAll && !agendaMidnight(end).Equal(agendaMidnight(start)) {
		a = start.Format("Mon, Jan 2") + " · " + a
	}
	if end.IsZero() || endAll {
		return a
	}
	b := end.Format(pattern)
	if !agendaMidnight(end).Equal(agendaMidnight(start)) {
		b = end.Format("Mon, Jan 2") + " " + b
	}
	return a + " – " + b
}

func (s *softScene) calendarEventRow(y, i int, e AgendaEvent, c AgendaCalendar, zone *time.Location, source bool) calendarRow {
	m := s.m
	h24 := m.Day != nil && m.Day.Hours24
	_, all := agendaDate(e.Start, zone)
	meta := e.Location
	if source {
		meta = c.Name
		if e.Location != "" {
			meta += " · " + e.Location
		}
	}
	return calendarRow{top: y, height: choose(m.Portrait, 123, 119), title: e.Name, time: calendarEventTime(e, zone, h24, false), meta: meta,
		action: "event/" + strconv.Itoa(i), tone: choose(all, softLavender, calendarPastel(i+1))}
}

func (s *softScene) calendarSchedule(r image.Rectangle, rows []calendarRow, status string) {
	if len(rows) > 0 {
		s.calendarRows(r, rows)
		return
	}
	r.Max.Y = min(r.Max.Y, r.Min.Y+186)
	s.layer(r, status, func(v *View) {
		softSolidCard(v, r, softPeach)
		softArt(v, "calendar-view", r.Min.X+73, r.Min.Y+73, 98)
		msg := choose(status == "", "No scheduled events", "No events in the last retrieved schedule")
		softParagraph(v, rect(r.Min.X+137, r.Min.Y+36, r.Dx()-168, r.Dy()-61), 31, softInk, true, msg)
	})
}

type calendarRow struct {
	top, height                     int
	title, time, meta, action, icon string
	tone                            int
	summary, limited                bool
}

type calendarColumn struct {
	bounds image.Rectangle
	rows   []calendarRow
}

func (s *softScene) calendarRows(r image.Rectangle, rows []calendarRow) {
	if len(rows) == 0 {
		return
	}
	s.calendarColumns(r, calendarColumn{r, rows})
}

func (s *softScene) calendarColumns(r image.Rectangle, columns ...calendarColumn) {
	const bandHeight = 202
	total := 0
	for _, column := range columns {
		last := column.rows[len(column.rows)-1]
		total = max(total, last.top+last.height)
	}
	vp := s.vp
	vp.Bounds, vp.BandHeight, vp.Bands = r, bandHeight, (total+bandHeight-1)/bandHeight
	vp.MaxOffset = max(0, total-r.Dy())
	band := func(rows []calendarRow, i int) []calendarRow {
		start := i * bandHeight
		first := sort.Search(len(rows), func(j int) bool { return rows[j].top+rows[j].height > start })
		last := sort.Search(len(rows), func(j int) bool { return rows[j].top >= start+bandHeight })
		return rows[first:last]
	}
	vp.key = func(i int) any {
		var key [2][6]calendarRow
		for j, column := range columns {
			copy(key[j][:], band(column.rows, i))
		}
		return key
	}
	vp.identity = vp.key
	vp.paint = func(v *View, i int) {
		for _, column := range columns {
			for _, item := range band(column.rows, i) {
				paintCalendarRow(v, column.bounds, item)
			}
		}
	}
}

func paintCalendarRow(v *View, r image.Rectangle, item calendarRow) {
	y, x, w := r.Min.Y+item.top, r.Min.X, r.Dx()
	card := rect(x, y, w, item.height-8)
	if item.summary {
		softSolidCard(v, card, item.tone)
		softArt(v, "calendar-view", x+51, y+53, 65)
		label(v, x+96, y+28, 21, w-115, true, false, softNav, item.time)
		label(v, x+96, y+61, 27, w-115, true, false, softInk, item.title)
		softParagraph(v, rect(x+18, y+84, w-39, 45), 18, softNav, false, item.meta)
		if item.limited {
			label(v, x+18, y+135, 16, w-39, false, false, softNav, "Showing up to 25 events")
		}
		return
	}
	if item.action == "" {
		label(v, x+3, y+23, 28, w-6, true, false, softInk, item.title)
		label(v, x+3, y+23, 21, w-6, false, false, softNav, item.meta)
		return
	}
	softSolidCard(v, card, choose(item.icon == "", 0xfffbf6, item.tone))
	tx := x + 26
	if item.icon != "" {
		tx = x + 104
		softArt(v, item.icon, x+53, y+48, 72)
	} else {
		v.solidRounded(rect(x+9, y+17, 7, card.Dy()-33), 3, item.tone)
	}
	limit := card.Max.X - tx - 45
	label(v, tx, y+17, 18, limit, true, false, softNav, item.time)
	top := choose(item.time == "", 13, 29)
	softParagraph(v, rect(tx, y+top, limit, 58), 25, softInk, true, item.title)
	label(v, tx, card.Max.Y-17, 18, limit, false, false, softNav, item.meta)
	softChevron(v, card.Max.X-24, y+card.Dy()/2)
	v.hit(x, y, w, card.Dy(), item.action)
}

func calendarMoreText(text string, size, width, lines int, bold bool) bool {
	for i := 0; i < lines && text != ""; i++ {
		_, text = softWrap(text, size, width, bold)
	}
	return text != ""
}

func (s *softScene) calendarEvent(area image.Rectangle, c AgendaCalendar, e AgendaEvent, zone *time.Location, status string) {
	m := s.m
	p := m.Portrait
	x, y, w := area.Min.X, area.Min.Y, area.Dx()
	head := rect(x, y, w, choose(p, 173, 142))
	titleSize := choose(p, 34, 39)
	titleWidth := w - 43
	titleHeight := choose(p, 114, 84)
	stamp := calendarEventTime(e, zone, m.Day != nil && m.Day.Hours24, true)
	s.layer(head, [3]string{e.Name, stamp, status}, func(v *View) {
		softSolidCard(v, head, softLavender)
		softParagraph(v, rect(x+19, y+9, titleWidth, titleHeight), titleSize, softInk, true, e.Name)
		label(v, x+20, head.Max.Y-31, 22, w-41, true, false, softInk, stamp)
	})
	meta, body := rect(x, head.Max.Y+15, 400, area.Max.Y-head.Max.Y-15),
		image.Rect(x+420, head.Max.Y+15, area.Max.X, area.Max.Y)
	if p {
		meta = rect(x, head.Max.Y+18, w, 219)
		body = image.Rect(x, meta.Max.Y+18, area.Max.X, area.Max.Y)
	}
	source := c.Name
	if c.Area != "" {
		source += " · " + c.Area
	}
	s.layer(meta, [3]string{source, e.Location, status}, func(v *View) {
		softSolidCard(v, meta, softSkyBlue)
		x, y, w := meta.Min.X, meta.Min.Y, meta.Dx()
		label(v, x+19, y+28, 23, w-43, true, false, softNav, "Calendar")
		softParagraph(v, rect(x+19, y+47, w-43, choose(p, 69, 87)), 24, softInk, true, source)
		if e.Location != "" {
			label(v, x+19, y+choose(p, 121, 150), 22, w-43, true, false, softNav, "Location")
			softParagraph(v, rect(x+19, y+choose(p, 142, 172), w-43, 61), 23, softInk, false, e.Location)
		}
		if status != "" && !p {
			softParagraph(v, rect(x+19, y+249, w-43, 81), 21, softNav, false, status)
		}
	})
	statusLine := choose(p && status != "", 38, 0)
	headBody := rect(body.Min.X, body.Min.Y, body.Dx(), 49+statusLine)
	s.layer(headBody, [2]string{status, strconv.Itoa(statusLine)}, func(v *View) {
		label(v, headBody.Min.X+2, headBody.Min.Y+22, 30, headBody.Dx(), true, false, softInk, "Event details")
		if statusLine > 0 {
			label(v, headBody.Min.X+2, headBody.Max.Y-21, 20, headBody.Dx(), false, false, softNav, status)
		}
	})
	body.Min.Y = headBody.Max.Y
	var lines []contentLine
	add := func(text string) {
		if text == "" {
			return
		}
		if len(lines) > 0 {
			lines = append(lines, contentLine{})
		}
		lines = appendContentLines(lines, text, 24, body.Dx()-91, "", "")
	}
	if calendarMoreText(e.Name, titleSize, titleWidth, choose(p, 3, 2), true) {
		add(e.Name)
	}
	if calendarMoreText(source, 24, meta.Dx()-43, choose(p, 2, 3), true) {
		add("Calendar · " + source)
	}
	if calendarMoreText(e.Location, 23, meta.Dx()-43, 2, false) {
		add("Location · " + e.Location)
	}
	for _, paragraph := range strings.Split(e.Description, "\n") {
		add(strings.TrimSpace(paragraph))
	}
	if len(lines) == 0 {
		add("No description provided")
	}
	s.contentTextViewport(body, lines, 24, 0xfffbf6)
}
