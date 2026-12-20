package glass

import (
	"strconv"
	"time"
)

// Forget withdrawn projections, including unused slots in copied snapshots.
func (m *Model) dropSource(source string, keep func(string) bool) {
	q := &m.Tools.Inbox
	dst := 0
	for i, n := range q.items[:q.count] {
		if n.source == source && (keep == nil || !keep(n.nativeID)) {
			continue
		}
		if dst != i {
			q.items[dst] = n
		}
		dst++
	}
	clear(q.items[dst:q.count])
	q.count = dst
}

func (m Model) intercomNotice() notice {
	if m.Page == "Notifications" && m.Nav.route() == "Details" {
		for _, item := range m.Tools.Inbox.items[:m.Tools.Inbox.count] {
			if item.source == "Intercom" && item.id() == m.Tools.SelectedNotice {
				return item
			}
		}
	}
	return notice{}
}

func (m Model) KitchenAnnouncementDetail() bool {
	return m.Prefs.Native && m.Day != nil && m.intercomNotice().key != 0
}

func (m *Model) centerOpen() bool {
	return m.Page == "Notifications" && (m.Nav.route() == "" || m.Nav.route() == "Details")
}

type noticePage struct {
	rows                                    [4]int
	total, offset, count, newCount, pending int
}

func (m *Model) notices() noticePage {
	var page noticePage
	var indexes [24]int
	q := &m.Tools.Inbox
	for i, n := range q.items[:q.count] {
		unread := n.pending() && !n.viewed
		if unread {
			page.newCount++
		}
		if n.pending() {
			page.pending++
		}
		if m.Nav.Selected == "Unread" && !unread || m.Nav.Selected == "Acknowledged" && !n.acknowledged {
			continue
		}
		indexes[page.total] = i
		page.total++
	}
	page.offset = min(max(0, m.Nav.Offset), max(0, (page.total-1)/4*4))
	page.count = copy(page.rows[:], indexes[page.offset:page.total])
	return page
}
func (m *Model) noticeAllowed(n notice, op string) bool {
	if m.Nav.route() == "Details" {
		return op != "View" && m.Tools.SelectedNotice == n.id()
	}
	if m.Nav.Depth != 0 {
		return false
	}
	p := m.notices()
	for _, i := range p.rows[:p.count] {
		if m.Tools.Inbox.items[i].key == n.key {
			return true
		}
	}
	return false
}

type centerLayout struct{ x, w, y, step int }

func centerGeometry(p bool) centerLayout {
	if p {
		return centerLayout{54, 692, 326, 191}
	}
	return centerLayout{306, 914, 193, 122}
}
func (v *View) centerBackground(m Model) {
	rows := m.notices().count
	if m.Nav.Depth != 0 {
		rows = -1
	}
	layers.Lock()
	defer layers.Unlock()
	src := layers.load(layerKey{layout: centerShell, field: dawn, portrait: m.Portrait, cards: rows})
	copy(v.Pix, src.Pix)
}
func (c canvas) centerBase(rows int) {
	p := c.Rect.Dx() == H
	if rows < 0 {
		span := min(984, c.Rect.Dx()-96)
		c.veil(rect((c.Rect.Dx()-span)/2-22, 132+(c.Rect.Dy()-H)/3, span+44, 615), 44)
		return
	}
	g := centerGeometry(p)
	if p {
		c.veil(rect(32, 151, 736, 106), 32)
		c.veil(rect(32, 277, 736, 956), 36)
	} else {
		c.veil(rect(38, 143, 221, 616), 32)
		c.veil(rect(282, 143, 962, 616), 36)
	}
	for i := range rows {
		c.panel(g.x, g.y+i*g.step, g.w, g.step-39, 22)
	}
}

func (n notice) artwork() symbol {
	switch n.source {
	case "Weather":
		return symbol{"weather", "", blue}
	case "Announcements":
		return symbol{"intercom", "", pink}
	case "Timers":
		return symbol{"timers", "", iris}
	case "Alarms":
		return symbol{"alarms", "", iris}
	case "Litter-Robot":
		return symbol{"litter", "", iris}
	case "Smart home":
		return symbol{"house", "", aqua}
	case "Doorbell":
		return symbol{"cameras", "", blue}
	}
	return symbol{"Notifications", "", iris}
}
func (n notice) stamp(now time.Time, d *Daily) (string, string) {
	if n.unstamped || !d.ClockValid || now.IsZero() || n.at.IsZero() {
		return "Recent activity", ""
	}
	at := n.at.In(now.Location())
	group := "Earlier"
	if at.Year() == now.Year() && at.YearDay() == now.YearDay() {
		group = "Today"
	}
	return group, at.Format(choose(d.Hours24, "Jan 2   15:04", "Jan 2   3:04 PM"))
}
func (l dayLayout) center(m Model) {
	q := &m.Tools.Inbox
	if m.Nav.route() == "Details" {
		for _, n := range q.items[:q.count] {
			if n.id() != m.Tools.SelectedNotice {
				continue
			}
			_, stamp := n.stamp(l.lastDraw, m.Day)
			l.symbolAt(n.artwork(), l.c, l.y+42, 70)
			source := n.source
			if n.pending() && n.kind == urgent {
				source += "   /   Urgent"
			} else if n.pending() && n.important {
				source += "   /   Important"
			}
			l.label(108, 20, violet, true, source+"   /   "+n.state()+"    "+stamp)
			l.label(168, 31, ink, true, n.title)
			l.paragraph(n.body, 231)
			if n.pending() {
				l.pair(497, choose(n.acknowledged, "Acknowledged", "Acknowledge"), choose(n.acknowledged, "", "Ack/"+n.id()), "Dismiss", "Dismiss/"+n.id())
			}
			return
		}
		l.label(245, 25, secondary, true, "This notification is no longer available")
		return
	}
	p := m.notices()
	g := centerGeometry(m.Portrait)
	for i, f := range []string{"All", "Unread", "Acknowledged"} {
		x, y, w := 52, 176+i*82, 193
		if m.Portrait {
			x, y, w = 48+i*236, 170, 232
		}
		active := f == m.Nav.Selected || i == 0 && m.Nav.Selected == ""
		if active {
			l.panel(x, y, w, 68, 19)
		}
		label := f
		if i == 1 {
			label += " (" + strconv.Itoa(p.newCount) + ")"
		}
		l.text(x+w/2, y+34, 20, choose(active, violet, ink), w-14, active, label)
		l.hit(x, y, w, 68, f)
	}
	status := strconv.Itoa(p.pending) + " outstanding"
	if !m.Day.Connected {
		status += "   /   Home Assistant offline"
	}
	l.text(g.x+g.w-238, g.y-21, 17, secondary, 468, false, status)
	if p.count == 0 {
		y := choose(m.Portrait, 635, 377)
		l.symbolAt(symbol{"Notifications", "", iris}, g.x+g.w/2, y, 90)
		title := "No notifications on this display"
		if !m.Day.Connected || m.Bulletins.Health == "Feed unavailable" || m.Bulletins.Health == "Stale feed" {
			title = "Some updates are unavailable"
		}
		if m.Nav.Selected == "Unread" {
			title = "No new notifications here"
		} else if m.Nav.Selected == "Acknowledged" {
			title = "Nothing acknowledged yet"
		}
		l.text(g.x+g.w/2, y+96, 28, ink, g.w-30, true, title)
		l.text(g.x+g.w/2, y+148, 19, secondary, g.w-32, false, "Private messages stay out of this view.")
	}
	previous := ""
	for j, i := range p.rows[:p.count] {
		n := q.items[i]
		group, stamp := n.stamp(l.lastDraw, m.Day)
		x, y := g.x, g.y+j*g.step
		if group != previous {
			l.aligned(x+7, y-20, 21, ink, 200, true, group, true)
			previous = group
		}
		cy := y + (g.step-39)/2
		l.symbolAt(n.artwork(), x+52, cy, 58)
		end := x + g.w
		width := g.w - 451
		top := cy - 17
		if m.Portrait {
			top = cy - 39
			width = g.w - 118
		}
		l.aligned(x+99, top, 23, ink, width, true, n.title, true)
		// Keep a readable preview size even for a full-length bulletin.
		body := n.body
		limit := choose(m.Portrait, 54, 40)
		if len(body) > limit {
			body = body[:limit-3] + "..."
		}
		l.aligned(x+99, top+34, 18, secondary, width, false, body, true)
		meta := end - 265
		if m.Portrait {
			meta = x + 182
		}
		l.text(meta, choose(m.Portrait, cy+45, cy-15), 17, secondary, 176, false, stamp)
		state := n.state()
		hot := n.pending() && n.kind == urgent
		if n.pending() && n.acknowledged && (hot || n.important) {
			state = choose(hot, "Urgent", "Important")
		} else if hot {
			state = "Urgent / " + state
		} else if n.important && n.pending() {
			state = "Important / " + state
		}
		l.text(choose(m.Portrait, x+389, meta), choose(m.Portrait, cy+45, cy+16), 17, choose(hot, red, choose(state == "New" || n.important && n.pending(), violet, secondary)), 202, true, state)
		if n.pending() && !n.acknowledged {
			by := choose(m.Portrait, cy+13, cy-30)
			l.box(end-165, by, 150, 60, 17, frost, .7, false)
			l.text(end-90, by+30, 17, violet, 142, true, "Acknowledge")
			l.hit(end-165, by, 150, 60, "Ack/"+n.id())
		} else if n.pending() && (hot || n.important) {
			l.text(end-86, choose(m.Portrait, cy+44, cy), 17, secondary, 158, true, "Acknowledged")
		} else {
			l.text(end-47, choose(m.Portrait, cy+44, cy), 24, violet, 48, true, ">")
		}
		l.hit(x, y, g.w, g.step-39, "View/"+n.id())
	}
	footer := choose(m.Portrait, 1142, 680)
	if p.offset > 0 {
		l.button(g.x, footer, 158, "Previous", "Earlier")
	}
	if p.offset+4 < p.total {
		l.button(g.x+g.w-158, footer, 158, "Next", "More")
	}
	if !m.Prefs.Native {
		l.button(g.x+g.w/2-127, footer, 254, "Alert settings", "Alert sounds")
	}
}
