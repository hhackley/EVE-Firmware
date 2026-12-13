package glass

import (
	"strconv"
	"strings"
	"time"
)

// Descriptors are compiled in. A route is never obtained from notification text.
type app struct {
	id, name, icon, status string
	demo                   bool
}

var registry = [...]app{
	{"litter", "Litter-Robot", "cat", "Pet care", true},
	{"lights", "Lighting", "bulb", "", false},
	{"climate", "Climate", "sun", "", false},
	{"weather", "Weather", "cloud", "", false},
	{"laundry", "Laundry", "washer", "Cycle complete", true},
	{"delivery", "Deliveries", "box", "Package delivered", true},
	{"reminders", "Reminders", "bell", "", false},
	{"calendar", "Calendar", "date", "", false},
	{"music", "Music", "note", "", false},
	{"research", "Research", "lens", "", false},
}

func lookup(id string) (app, bool) {
	for _, a := range registry {
		if a.id == id {
			return a, true
		}
	}
	return app{}, false
}

type mode uint8

const (
	ambient mode = iota
	banner
	urgent
)

type notice struct {
	nativeID                          string
	viewed, important, unstamped      bool
	key                               uint32
	occurrence                        uint32
	source, title, body               string
	at                                time.Time
	kind                              mode
	acknowledged, dismissed, resolved bool
}

func (n notice) pending() bool { return !n.dismissed && !n.resolved }
func (n notice) state() string {
	switch {
	case n.resolved:
		return "Resolved"
	case n.dismissed:
		return "Dismissed"
	case n.acknowledged:
		return "Acknowledged"
	case n.viewed:
		return "Viewed"
	}
	return "New"
}

// Demo is a bounded, copyable UI snapshot. It never enters management storage.
type Demo struct {
	Enabled, Stale bool
	items          [24]notice
	count, offset  int
	back           string
}

func Fixtures(t time.Time, count int) Demo {
	d := Demo{Enabled: true}
	for i, n := range []notice{
		{key: 1, occurrence: 1, source: "litter", title: "Waste drawer full", body: "Empty the drawer in the laundry room.", at: t.Add(-2 * time.Minute)},
		{key: 2, occurrence: 1, source: "laundry", title: "Cycle complete", body: "The washer has finished its cycle.", at: t.Add(-8 * time.Minute), kind: banner},
		{key: 3, occurrence: 1, source: "delivery", title: "Package delivered", body: "A package arrived at the door.", at: t.Add(-25 * time.Minute)},
	} {
		if i < count {
			d.arrive(n)
		}
	}
	return d
}
func (d *Demo) arrive(n notice) bool {
	a, ok := lookup(n.source)
	if !d.Enabled || !ok || !a.demo || n.key == 0 || n.occurrence == 0 || n.kind > urgent || len(n.title) > 60 || len(n.body) > 100 {
		return false
	}
	slot := d.count
	for i := 0; i < d.count; i++ {
		old := d.items[i]
		if old.key == n.key {
			if old.source != n.source || !old.resolved || n.occurrence <= old.occurrence {
				return false
			}
			d.items[i] = n
			return true
		}
		if old.resolved && slot == d.count {
			slot = i
		}
	}
	if d.count < len(d.items) {
		slot = d.count
		d.count++
	}
	if slot >= len(d.items) {
		return false
	}
	d.items[slot] = n
	return true
}
func (d *Demo) pending(source string) (notice, int) {
	var top notice
	k := 0
	for _, n := range d.items[:d.count] {
		if !n.pending() || source != "" && n.source != source {
			continue
		}
		k++
		if top.key == 0 || n.kind == urgent && top.kind != urgent || (n.kind == urgent) == (top.kind == urgent) && n.at.After(top.at) {
			top = n
		}
	}
	return top, k
}
func (d *Demo) drawer() notice {
	for _, n := range d.items[:d.count] {
		if n.key == 1 {
			return n
		}
	}
	return notice{}
}
func (m *Model) navigate(action string) bool {
	d := &m.Demo
	switch action {
	case "Apps", "Notifications":
		m.Page = action
		d.offset = 0
		return true
	case "Next":
		if d.offset+3 < d.count {
			d.offset += 3
		}
		return true
	case "Previous":
		d.offset = max(0, d.offset-3)
		return true
	case "Back":
		m.Page = d.back
		return true
	case "Resolve":
		if d.Enabled && !d.Stale && m.Page == "litter" {
			for i := range d.items[:d.count] {
				if d.items[i].key == 1 {
					d.items[i].resolved = true
				}
			}
		}
		return true
	case "Stale":
		if d.Enabled && m.Page == "Settings" {
			d.Stale = !d.Stale
		}
		return true
	case "Reload":
		if d.Enabled && m.Page == "Settings" {
			back := d.back
			*d = Fixtures(time.Date(2026, 12, 12, 10, 54, 0, 0, time.UTC), 3)
			d.back = back
		}
		return true
	case "Load demo":
		if d.Enabled && d.count == 0 {
			back := d.back
			*d = Fixtures(time.Date(2026, 12, 12, 10, 54, 0, 0, time.UTC), 3)
			d.back = back
		}
		return true
	case "Quality":
		switch m.FPS {
		case 15:
			m.FPS = 30
		case 30:
			m.FPS = 4
		default:
			m.FPS = 15
		}
		return true
	}
	if a, ok := lookup(action); ok {
		if a.demo && d.Enabled {
			d.back = m.Page
			m.Page = a.id
		}
		return true
	}
	op, key, ok := strings.Cut(action, "/")
	if ok && m.Page == "Notifications" {
		for i := range d.items[:d.count] {
			n := &d.items[i]
			if key == n.id() && n.pending() {
				switch op {
				case "Ack":
					n.acknowledged = true
				case "Dismiss":
					n.dismissed = true
				}
			}
		}
		return true
	}
	return false
}
func (n notice) id() string { return strconv.Itoa(int(n.key)) + "." + strconv.Itoa(int(n.occurrence)) }
func (m Model) rate() int {
	if m.Phase == "" && m.success.IsZero() {
		return 4
	}
	if m.FPS == 15 || m.FPS == 30 {
		return m.FPS
	}
	return 4
}
func (m Model) Interval() time.Duration {
	if m.FrameActive() {
		return time.Second / time.Duration(m.rate())
	}
	return 250 * time.Millisecond
}
func (m Model) FrameActive() bool {
	if m.alerting() || m.Line.busy() || m.Nav.Result != "" || m.Reduced || m.Management.Config.Indicator != "pulse" || m.Page != "" && m.Page != "Conversation" {
		return false
	}
	switch m.Status() {
	case "Ready when you are", "Follow-up listening", "Listening", "Thinking", "Speaking", "Replying":
		return true
	}
	return false
}

// Confirmed is only for a matching authoritative completion, never a button tap.
func (m *Model) Confirmed(id uint64, now time.Time) {
	if id == m.Generation && m.Phase != "" && m.Phase != "Error" && m.Known && !m.Muted && m.Voice {
		m.Cancel()
		m.success = now
	}
}
func (m Model) successAt(t time.Time) bool {
	return !m.success.IsZero() && m.Phase == "" && m.Voice && !m.Muted && m.Known && !t.Before(m.success) && t.Sub(m.success) < 1200*time.Millisecond
}

// Banners have their own window, independent of the persistent ambient slot.
func (m Model) bannerAt(t time.Time) notice {
	if !m.Demo.Enabled || m.Demo.Stale {
		return notice{}
	}
	var best notice
	for _, n := range m.Demo.items[:m.Demo.count] {
		if !n.pending() || n.acknowledged {
			continue
		}
		if n.kind == urgent {
			return n
		}
		if n.kind == banner && m.Phase == "" && !t.Before(n.at) && t.Sub(n.at) < 5*time.Second && n.at.After(best.at) {
			best = n
		}
	}
	return best
}

// Budget only lowers the requested cadence. The next interaction starts fresh.
type Budget struct{ limit, slow int }

func (b *Budget) Adapt(m Model, elapsed time.Duration) int {
	if !m.FrameActive() || m.Phase == "" {
		*b = Budget{}
		return m.rate()
	}
	if b.limit == 0 {
		b.limit = m.rate()
	}
	if elapsed == 0 {
		return min(b.limit, m.rate())
	}
	if elapsed > time.Second/time.Duration(b.limit) {
		b.slow++
	} else {
		b.slow = 0
	}
	if b.slow >= 3 {
		if b.limit == 30 {
			b.limit = 15
		} else {
			b.limit = 4
		}
		b.slow = 0
	}
	return min(b.limit, m.rate())
}

// ArrivalFixture creates one local presentation example with an explicit class.
func ArrivalFixture(now time.Time, important bool) Demo {
	d := Fixtures(now, 3)
	d.items[1].at = now
	if important {
		d.items[0].kind = urgent
	}
	return d
}
