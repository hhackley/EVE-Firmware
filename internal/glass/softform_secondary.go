//go:build linux && tsv01_pilot && payload && (eve_synthetic || eve_native) && !eve_glass_primary

package glass

import (
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"
	"time"
)

func (s *softScene) guidance() {
	m := s.m
	x, w := choose(m.Portrait, 28, 32), choose(m.Portrait, 744, 1216)
	heading := rect(x, 108, w, 74)
	hero, steps := rect(x, 196, 427, 484), rect(479, 196, 769, 484)
	if m.Portrait {
		hero, steps = rect(x, 196, w, 260), rect(x, 478, w, 613)
	}
	title, subtitle, body := "Administration", "Manage this terminal", "Contact the Core administrator for enrollment, updates and recovery."
	guide := kitchenSupportGuide
	if m.Page == "Recovery" {
		title, subtitle, body = "Recovery", "Recover this terminal", "Use original LANovo and the approved recovery procedure for this same terminal."
		guide = recoveryGuide
	}
	if m.Page == "Enrollment" {
		s.appHeading(heading, "Enrollment", "", "", "")
		r := rect(x, 196, w, choose(m.Portrait, 446, 410))
		s.layer(r, nil, func(v *View) {
			softStatusCard(v, r, "admin", "Terminal enrollment", "A local administrator handles enrollment.", softLavender)
			softChip(v, rect(r.Min.X+r.Dx()/2-134, r.Max.Y-90, 268, 60), "Credential recovery", "Recovery", 23, true)
		})
		return
	}
	s.appHeading(heading, title, "", "", "")
	s.layer(hero, title, func(v *View) {
		softStatusCard(v, hero, "admin", subtitle, body, softLavender)
	})
	for i, step := range guide {
		h := choose(m.Portrait, 155, 150)
		r := rect(steps.Min.X, steps.Min.Y+i*(h+14), steps.Dx(), h)
		s.layer(r, step, func(v *View) {
			softSolidCard(v, r, calendarPastel(i+1))
			softArt(v, choose(step.icon == "display", "System", step.icon), r.Min.X+56, r.Min.Y+67, 82)
			label(v, r.Min.X+113, r.Min.Y+33, 29, r.Dx()-139, true, false, softInk, step.title)
			softParagraph(v, rect(r.Min.X+114, r.Min.Y+59, r.Dx()-141, h-74), 23, softNav, false, step.first+" "+step.second)
		})
	}
}

func (s *softScene) secondaryPages(r image.Rectangle, start, end, total int) {
	s.layer(r, [3]int{start, end, total}, func(v *View) {
		if start > 0 {
			softChip(v, rect(r.Min.X, r.Min.Y, 142, 54), "Previous", "Earlier", 21, false)
		}
		if end < total {
			softChip(v, rect(r.Max.X-142, r.Min.Y, 142, 54), "Next", "More", 21, false)
		}
	})
}

func (s *softScene) reminders() {
	m, h := s.m, s.m.HouseApps
	x, w, bottom := choose(m.Portrait, 28, 32), choose(m.Portrait, 744, 1216), choose(m.Portrait, 1146, 680)
	heading := rect(x, 105, w, 76)
	area := image.Rect(x, 196, x+w, bottom)
	route := m.Nav.route()
	r := h.Detail
	switch {
	case route == "" || route == "Tasks":
		s.appHeading(heading, "Reminders", h.Status, "Refresh", "Reload")
		if h.Lists == nil || h.Lists.Problem != "" || len(h.Lists.Lists) == 0 {
			title, detail := "Loading reminder lists", "Retrieving lists shared through Home Assistant."
			switch {
			case h.Lists != nil && h.Lists.Problem != "":
				title, detail = "Reminders unavailable", h.Lists.Problem
			case h.Lists != nil:
				title, detail = "No shared reminder lists", "Lists shared through Home Assistant will appear here."
			case h.Status != "" && h.Status != "Loading...":
				title, detail = "Reminders unavailable", h.Status
			}
			s.reminderEmpty(area, title, detail)
			return
		}
		rows := h.Lists.Lists
		start, end := everydayRows(len(rows), m.Nav.Offset)
		var cards []softLink
		for _, row := range rows[start:end] {
			cards = append(cards, softLink{"reminders", row.Name, choose(row.Offline, "Unavailable", row.Area), "list/" + row.ID})
		}
		s.reminderRows(image.Rect(x, area.Min.Y, x+w, bottom-63), cards, 101)
		s.secondaryPages(rect(x, bottom-55, w, 55), start, end, len(rows))
	case r == nil || r.Problem != "":
		id := m.reminderListID()
		retry := id != "" && h.Status != "Loading..." && !h.Busy
		s.appHeading(heading, "Reminders", h.Status, choose(retry, "Refresh", ""), "app/tasks/"+id)
		title, detail := "Reminder list unavailable", h.Status
		if r != nil {
			detail = r.Problem
		} else if h.Status == "Loading..." {
			title, detail = "Loading reminder list", "Retrieving items from Home Assistant."
		}
		s.reminderEmpty(area, title, detail)
	case route == "New item":
		s.appHeading(heading, "Add reminder", r.List.Name, "", "")
		s.reminderComposer(area)
	default:
		if i, ok := everydayIndex(route, "task/", 0, len(r.Items)); ok {
			s.appHeading(heading, r.List.Name, h.Status, "", "")
			s.reminderItem(area, r.List.ID, r.Items[i], r.Controls)
			return
		}
		if strings.HasPrefix(route, "task/") {
			s.appHeading(heading, r.List.Name, h.Status, "", "")
			s.reminderEmpty(area, "Reminder unavailable", "Go back to see the current list.")
			return
		}
		s.appHeading(heading, r.List.Name, h.Status, choose(h.Busy, "", "Refresh"), "app/tasks/"+r.List.ID)
		tools := rect(x, area.Min.Y, w, 63)
		add := !h.Busy && slices.Contains(r.Controls, "task-add")
		s.layer(tools, add, func(v *View) {
			label(v, x+1, tools.Min.Y+24, 29, w-189, true, false, softInk, "Items")
			if add {
				softChip(v, rect(tools.Max.X-169, tools.Min.Y, 169, 54), "Add item", "New item", 22, true)
			}
		})
		if len(r.Items) == 0 {
			s.reminderEmpty(image.Rect(x, tools.Max.Y, x+w, bottom), "This list is empty", "")
			return
		}
		start, end := everydayRows(len(r.Items), m.Nav.Offset)
		var cards []softLink
		for i, item := range r.Items[start:end] {
			cards = append(cards, softLink{"reminders", item.Name, choose(item.Done, "Completed", "Open"), "task/" + strconv.Itoa(start+i)})
		}
		s.reminderRows(image.Rect(x, tools.Max.Y, x+w, bottom-55), cards, 91)
		s.secondaryPages(rect(x, bottom-53, w, 53), start, end, len(r.Items))
	}
}

func (s *softScene) reminderRows(area image.Rectangle, rows []softLink, pitch int) {
	vp := s.vp
	vp.Bounds, vp.BandHeight, vp.Bands = area, pitch, len(rows)
	vp.MaxOffset = max(0, len(rows)*pitch-area.Dy())
	vp.key = func(i int) any { return rows[i] }
	vp.identity = vp.key
	vp.paint = func(v *View, i int) {
		row := rows[i]
		tone := calendarPastel(i)
		if row.detail == "Completed" {
			tone = softMint
		}
		softDeviceRow(v, rect(v.Rect.Min.X, v.Rect.Min.Y, v.Rect.Dx(), pitch-8), row.id, row.name, row.detail, row.action, tone)
	}
}

func (s *softScene) reminderEmpty(area image.Rectangle, title, detail string) {
	r := rect(area.Min.X, area.Min.Y, area.Dx(), min(334, area.Dy()))
	s.layer(r, [2]string{title, detail}, func(v *View) { softStatusCard(v, r, "reminders", title, detail, softLavender) })
}

func (s *softScene) reminderItem(area image.Rectangle, list string, item TaskItem, controls []string) {
	h := s.m.HouseApps
	main := rect(area.Min.X, area.Min.Y, area.Dx(), choose(s.m.Portrait, 388, 331))
	s.layer(main, item, func(v *View) {
		softSolidCard(v, main, choose(item.Done, softMint, softSkyBlue))
		softArt(v, "reminders", main.Min.X+65, main.Min.Y+70, 91)
		label(v, main.Min.X+129, main.Min.Y+42, 23, main.Dx()-154, true, false, softNav, choose(item.Done, "Completed", "Open"))
		softParagraph(v, rect(main.Min.X+130, main.Min.Y+73, main.Dx()-155, main.Dy()-91), 34, softInk, true, item.Name)
	})
	actions := rect(area.Min.X, main.Max.Y+20, area.Dx(), 65)
	done := !h.Busy && item.UID != "" && !item.Done && slices.Contains(controls, "task-done")
	remove := !h.Busy && item.UID != "" && slices.Contains(controls, "task-remove")
	s.layer(actions, struct {
		id           string
		done, remove bool
	}{list + "/" + item.UID, done, remove}, func(v *View) {
		if remove {
			softChip(v, rect(actions.Min.X, actions.Min.Y, 180, 59), "Remove", "app/task-remove/"+list+"/"+item.UID, 23, false)
		}
		if done {
			softChip(v, rect(actions.Max.X-180, actions.Min.Y, 180, 59), "Complete", "app/task-done/"+list+"/"+item.UID, 23, true)
		}
	})
}

func (s *softScene) reminderComposer(area image.Rectangle) {
	h := s.m.HouseApps
	field := rect(area.Min.X, area.Min.Y, area.Dx(), choose(s.m.Portrait, 153, 106))
	s.layer(field, h.Draft, func(v *View) {
		softSolidCard(v, field, softSkyBlue)
		softParagraph(v, field.Inset(21), 28, softInk, false, fallback(h.Draft, "Type a reminder"))
	})
	top := field.Max.Y + 16
	keyboard := rect(area.Min.X, top, area.Dx(), min(choose(s.m.Portrait, 430, 282), area.Max.Y-top-68))
	s.textKeyboard(keyboard, "", "zxcvbnm,.", !h.Busy, false)
	actions := rect(area.Min.X, keyboard.Max.Y+12, area.Dx(), 56)
	valid := s.m.SameReminderKey(s.m, "Send")
	s.layer(actions, struct {
		valid  bool
		status string
	}{valid, h.Status}, func(v *View) {
		softChip(v, rect(actions.Min.X, actions.Min.Y, 137, 56), "Cancel", "Back", 22, false)
		softChip(v, rect(actions.Max.X-163, actions.Min.Y, 163, 56), "Add item", choose(valid, "Send", ""), 22, valid)
		label(v, actions.Min.X+154, actions.Min.Y+25, 22, actions.Dx()-332, true, false, softNav, h.Status)
	})
}

func (s *softScene) notificationCenter(now time.Time) {
	m := s.m
	heading, area, _ := appRegions(m.Portrait)
	if m.Nav.route() == "Details" {
		s.notificationDetail(now)
		return
	}
	if m.Portrait {
		area.Max.Y = 1146
	} else {
		area.Max.X = 1248
	}
	p := m.notices()
	s.appHeading(heading, "Notifications", choose(m.Day.Connected, "", "Home Assistant offline"), "", "")
	bar := rect(area.Min.X, area.Min.Y, area.Dx(), 65)
	s.layer(bar, struct {
		selected        string
		unread, pending int
	}{m.Nav.Selected, p.newCount, p.pending}, func(v *View) {
		for i, f := range []string{"All", "Unread", "Acknowledged"} {
			text := f
			if i == 1 {
				text += fmt.Sprintf(" (%d)", p.newCount)
			}
			softChip(v, rect(bar.Min.X+i*177, bar.Min.Y, 169, 54), text, f, 20, f == fallback(m.Nav.Selected, "All"))
		}
		label(v, bar.Max.X-171, bar.Min.Y+26, 20, 168, true, false, softNav, fmt.Sprintf("%d outstanding", p.pending))
	})
	if p.count == 0 {
		title := "No notifications"
		switch m.Nav.Selected {
		case "Unread":
			title = "No unread notifications"
		case "Acknowledged":
			title = "No acknowledged notifications"
		default:
			if !m.Day.Connected || m.Bulletins.Health == "Feed unavailable" || m.Bulletins.Health == "Stale feed" {
				title = "Some updates are unavailable"
			}
		}
		r := rect(area.Min.X, bar.Max.Y+6, area.Dx(), choose(m.Portrait, 385, 339))
		s.layer(r, title, func(v *View) { softStatusCard(v, r, "Notifications", title, "", softLavender) })
		return
	}
	pitch := choose(m.Portrait, 152, 87)
	for j, i := range p.rows[:p.count] {
		n := m.Tools.Inbox.items[i]
		_, stamp := n.stamp(now, m.Day)
		r := rect(area.Min.X, bar.Max.Y+4+j*pitch, area.Dx(), pitch-8)
		s.layer(r, struct {
			n     notice
			stamp string
		}{n, stamp}, func(v *View) {
			softSolidCard(v, r, notificationTone(n))
			x, y, w := r.Min.X, r.Min.Y, r.Dx()
			softArt(v, choose(n.source == "Intercom", "intercom", n.artwork().id), x+41, y+37, 65)
			ack := n.pending() && !n.acknowledged
			textWidth := w - choose(m.Portrait, choose(ack, 290, 111), 519)
			label(v, x+81, y+23, 24, textWidth, true, false, softInk, n.title)
			label(v, x+82, y+51, 20, textWidth, false, false, softNav, n.body)
			if m.Portrait {
				label(v, x+82, y+97, 19, w-290, true, false, softNav, strings.Trim(n.source+" · "+stamp+" · "+notificationState(n), " ·"))
			} else {
				label(v, r.Max.X-420, y+23, 19, 221, true, false, softNav, notificationState(n))
				label(v, r.Max.X-420, y+50, 18, 221, false, false, softNav, stamp)
			}
			if ack {
				yy := y + choose(m.Portrait, 76, 14)
				softChip(v, rect(r.Max.X-178, yy, 154, 51), "Acknowledge", "Ack/"+n.id(), 19, false)
			}
			v.hit(x, y, w-5, r.Dy()-6, "View/"+n.id())
		})
	}
	s.secondaryPages(rect(area.Min.X, area.Max.Y-54, area.Dx(), 54), p.offset, p.offset+p.count, p.total)
}

func notificationState(n notice) string {
	if n.pending() && n.kind == urgent {
		return "Urgent · " + n.state()
	}
	if n.pending() && n.important {
		return "Important · " + n.state()
	}
	return n.state()
}
func notificationTone(n notice) int {
	if n.pending() && n.kind == urgent {
		return softRose
	}
	if n.acknowledged {
		return softMint
	}
	return softLavender
}

func (s *softScene) notificationDetail(now time.Time) {
	m := s.m
	heading, body, actions := appRegions(m.Portrait)
	s.appHeading(heading, "Notification", "", "", "")
	for _, n := range m.Tools.Inbox.items[:m.Tools.Inbox.count] {
		if n.id() != m.Tools.SelectedNotice {
			continue
		}
		_, stamp := n.stamp(now, m.Day)
		s.layer(body, struct {
			n     notice
			stamp string
		}{n, stamp}, func(v *View) {
			softSolidCard(v, body, notificationTone(n))
			x, y, w := body.Min.X+22, body.Min.Y+24, body.Dx()-49
			softArt(v, n.artwork().id, x+47, y+48, 89)
			label(v, x+107, y+16, 21, w-107, true, false, softNav, strings.Trim(n.source+" · "+stamp, " ·"))
			softParagraph(v, rect(x+108, y+39, w-109, 82), 34, softInk, true, n.title)
			softParagraph(v, rect(x, y+138, w, body.Dy()-178), 25, softInk, false, n.body)
		})
		s.layer(actions, n, func(v *View) {
			softSolidCard(v, actions, softLavender)
			x, y, w := actions.Min.X+22, actions.Min.Y+21, actions.Dx()-49
			label(v, x, y+22, 31, w, true, false, softInk, notificationState(n))
			if n.pending() && !n.acknowledged {
				softChip(v, rect(x, y+70, w, 58), "Acknowledge", "Ack/"+n.id(), 23, true)
			}
			if n.pending() {
				softChip(v, rect(x, y+141, w, 58), "Dismiss", "Dismiss/"+n.id(), 23, false)
			}
		})
		return
	}
	s.layer(body, nil, func(v *View) {
		softStatusCard(v, body, "Notifications", "Notification unavailable", "", softLavender)
	})
}

func (s *softScene) confirmation(w, h int, icon, title, note, cancel, cancelAction, confirm, confirmAction string, tone int) {
	r := rect(w/2-334, h/2-168, 668, 336)
	key := [8]string{icon, title, note, cancel, cancelAction, confirm, confirmAction, strconv.Itoa(tone)}
	s.layer(r, key, func(v *View) {
		softSolidCard(v, r, 0xfffbf6)
		v.solidRounded(rect(r.Min.X+24, r.Min.Y+24, 83, 83), 22, tone)
		softArt(v, icon, r.Min.X+65, r.Min.Y+65, 71)
		softParagraph(v, rect(r.Min.X+126, r.Min.Y+32, r.Dx()-153, 92), 38, softInk, true, title)
		softParagraph(v, rect(r.Min.X+26, r.Min.Y+140, r.Dx()-54, 74), 24, softNav, false, note)
		softChip(v, rect(r.Min.X+25, r.Max.Y-95, 298, 62), cancel, cancelAction, 23, false)
		softChip(v, rect(r.Max.X-324, r.Max.Y-95, 298, 62), confirm, confirmAction, 23, true)
	})
}
