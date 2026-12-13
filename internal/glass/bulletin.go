package glass

import (
	"fmt"
	"github.com/ygelfand/LANovo/internal/announcement"
	"image"
	"time"
)

type Bulletin struct {
	announcement.View
	Policy announcement.Policy
}

func (m *Model) ObserveBulletins(b Bulletin, now time.Time) {
	m.Bulletins = b
	m.dropSource("Announcements", func(id string) bool {
		for _, r := range b.History {
			if r.ID == id {
				return true
			}
		}
		return false
	})
	q := &m.Tools.Inbox
	for i := len(b.History) - 1; i >= 0; i-- {
		r := b.History[i]
		if r.ID == "" {
			continue
		}
		var n *notice
		for j := range q.items[:q.count] {
			if q.items[j].source == "Announcements" && q.items[j].nativeID == r.ID {
				n = &q.items[j]
				break
			}
		}
		if n == nil {
			n = m.insertNotice(now, "Announcements", r.ID)
			if n == nil {
				continue
			}
		}
		n.important = r.Priority == 2
		n.kind = choose(r.Priority >= 3, urgent, banner)
		n.title = r.Title + "  /  " + r.State
		if b.Health != "Current" && r.ID != "local-test" {
			n.title = b.Health + " / " + r.Title
		}
		n.body = r.Body
		if len(n.body) > 1024 {
			n.body = n.body[:1021] + "..."
		}
		n.resolved = r.Resolved || r.State == "Expired" || r.State == "Cancel" || r.State == "Superseded"
	}
}
func (m Model) bulletinTitle(now time.Time) string {
	b := m.Bulletins
	title := b.Active
	if title != "" {
		title = "Speaking   /   " + title
	} else if r := b.History[0]; r.Priority >= 3 && m.Day != nil {
		for _, n := range m.Tools.Inbox.items {
			if now.Sub(n.at) < 12*time.Second && n.nativeID == r.ID && n.source == "Announcements" && n.pending() && !n.acknowledged && !n.viewed {
				title = n.title
				break
			}
		}
	}
	return title
}
func (v *View) bulletinOverlay(m Model) {
	b := m.Bulletins
	title := m.bulletinTitle(v.lastDraw)
	if title == "" {
		return
	}
	c := v.Rect.Dx() / 2
	v.box(c-294, 14, 588, 92, 28, red, .98, false)
	v.text(c, 43, 22, white, 550, true, title)
	v.text(c, 78, 18, white, 540, false, b.Health+"   /   Open notifications")
	v.hit(c-294, 14, 588, 92, "Notifications")
	copy(v.targets[1:], v.targets[:len(v.targets)-1])
	v.targets[0] = target{Rectangle: v.Rect.Intersect(image.Rect(c-294, 14, c+294, 106)), action: "Notifications"}
}
func (l dayLayout) prefs(m Model) bool {
	b := m.Bulletins
	p := b.Policy
	switch m.Nav.route() {
	case "":

		return false
	case "Announcements":
		l.row(0, "Spoken alerts", state(p.Spoken), "policy/speech")
		l.row(1, "Minimum severity", map[int]string{1: "Advisories", 2: "Watches", 3: "Warnings", 4: "Tornado warnings"}[p.Threshold], "policy/severity")
		l.row(2, "Delivery", choose(p.Whole, "Whole home", fallback(p.Room, "Select this room")), "Delivery")
		l.row(3, "Quiet hours", state(p.Quiet), "Quiet hours")
		l.pair(426, "Test announcement", "policy/test", "Recent history", "History")
		l.label(540, 20, secondary, true, "Weather feed   /   "+b.Health)
	case "Delivery":
		l.row(0, "Target", choose(p.Whole, "Whole home", fallback(p.Room, "Select this room")), "policy/target")
		l.row(1, "Announcement volume", fmt.Sprintf("%d%%", p.Volume), "policy/volume")
		l.row(2, "Material updates", state(p.Changes), "policy/changes")
		l.row(3, "Speak resolutions", state(p.Resolution), "policy/resolution")
		l.row(4, "Urgent tone", state(p.Tone), "policy/tone")
	case "Quiet hours":
		l.row(0, "Quiet hours", state(p.Quiet), "policy/quiet")
		l.row(1, "Start", fmt.Sprintf("%02d:00", p.Start), "policy/start")
		l.row(2, "End", fmt.Sprintf("%02d:00", p.End), "policy/end")
		l.row(3, "Tornado override", state(p.Override), "policy/override")
		l.label(480, 19, secondary, true, "Bypasses quiet hours only. Volume and privacy stay unchanged.")
	case "History":
		stamp := ""
		if !b.Last.IsZero() {
			stamp = "   /   Last success " + b.Last.UTC().Format("15:04 UTC")
		}
		l.label(22, 21, violet, true, "Feed   /   "+b.Health+stamp)
		if b.History[0].ID == "" {
			l.label(232, 25, secondary, true, "No announcements yet")
		}
		for i, r := range b.History {
			if r.ID != "" {
				l.label(82+i*60, 20, ink, true, r.Title+"   /   "+r.State)
			}
		}
	default:
		return false
	}
	return true
}
