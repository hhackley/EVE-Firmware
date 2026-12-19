package glass

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Stored locally. Keys select projections and never confer authority.
type Layout struct {
	Version   int
	Favorites [8]string
	Widgets   [6]string
	Apps      [8]string
	Stars     [8]uint16
}
type LayoutStore interface {
	Get() Layout
	Set(Layout) error
}

func (m *Model) LoadLayout(s LayoutStore) {
	l := s.Get()
	if l.Version != 1 {
		l = Layout{Version: 1, Widgets: [6]string{"This room", "Favorites", "Availability"}}
	}
	m.House.Layout = l
	m.Viewer.Stars = l.Stars
}
func (m *Model) SaveLayout(s LayoutStore) {
	m.House.Stars = m.Viewer.Stars
	if s.Set(m.House.Layout) != nil {
		m.LoadLayout(s)
		m.House.Message = "Save failed"
		return
	}
	m.House.Message = "Saved locally"
}

var favoritesApps = []string{"house", "cameras", "media", "intercom", "clock", "weather", "timers", "alarms"}

func (m Model) widget(key string) homeCard {
	c := m.House.Catalog
	if strings.HasPrefix(key, "device/") {
		if d, ok := c.Find(strings.TrimPrefix(key, "device/")); ok {
			return homeCard{d.Name, d.Reading, key, deviceIcon(d)}
		}
		return homeCard{"Unavailable", "Check access", "", "box"}
	}
	if !slices.Contains([]string{"This room", "All devices", "Availability", "Favorites", "Climate", "Lighting", "Sensors"}, key) && !strings.HasPrefix(key, "area/") {
		return homeCard{}
	}
	m.Nav = Navigation{}
	m.Nav.push(key)
	m.Page = "house"
	title, cards := m.cards()
	if strings.HasPrefix(key, "area/") && (len(cards) == 0 || c.Status != "Connected") {
		return homeCard{"Unavailable", "Check access", "", "box"}
	}
	label := fmt.Sprintf("%d devices", len(cards))
	if key == "Availability" {
		label = fmt.Sprintf("%d offline", len(cards))
	}
	if key == "This room" {
		label = "Unavailable"
	}
	if c.Status != "Connected" {
		label = c.Status
	}
	if c.Count == 0 {
		title = "Household"
		label = c.Status
	}
	return homeCard{title, label, key, "bulb"}
}
func (m Model) customCards(r string) ([]homeCard, bool) {
	h := m.House
	var list []homeCard
	add := func(title, value, action string) { list = append(list, homeCard{title, value, action, "box"}) }
	switch r {
	case "Shortcuts":
		for _, key := range h.Widgets {
			if key != "" && key != "This room" {
				w := m.widget(key)
				if w.action != "" {
					list = append(list, w)
				}
			}
		}
	case "Customize":
		add("Add widget", "Device, room or group", "Widgets")
		add("Favorite devices", "Manage shortcuts", "Pin devices")
		add("Favorite apps", "Move to launcher front", "Pin apps")
		for i, key := range h.Widgets {
			if key != "" {
				add(fmt.Sprintf("%d   %s", i+1, m.widget(key).title), "Move or remove", fmt.Sprintf("Edit %d", i))
			}
		}
	case "Widgets":
		if !slices.Contains(h.Widgets[:], "") {
			add("Dashboard full", "Remove a widget first", "")
			return list, true
		}
		keys := []string{"This room", "All devices", "Availability", "Favorites", "Lighting", "Climate", "Sensors"}
		if m.Prefs.Native {
			keys = keys[1:]
		}
		for _, d := range h.Catalog.Devices[:h.Catalog.Count] {
			key := "area/" + d.AreaID
			if d.AreaID != "" && !slices.Contains(keys, key) {
				keys = append(keys, key)
			}
			keys = append(keys, "device/"+d.ID)
		}
		for _, key := range keys {
			if !slices.Contains(h.Widgets[:], key) {
				w := m.widget(key)
				add(w.title, w.value, "add/"+key)
			}
		}
	case "Pin devices":
		for _, d := range h.Catalog.Devices[:h.Catalog.Count] {
			add(d.Name, choose(slices.Contains(h.Favorites[:], d.ID), "Remove favorite", "Add favorite"), "pin/"+d.ID)
		}
	case "Pin apps":
		for _, id := range favoritesApps {
			if m.Prefs.Native && (id == "cameras" && !m.Viewer.Enabled ||
				m.Day == nil && dailyPage(id)) {
				continue
			}
			add(strings.ToUpper(id[:1])+id[1:], choose(slices.Contains(h.Apps[:], id), "Remove favorite", "Add favorite"), "app/"+id)
		}
	case "Household apps":
		for _, p := range h.Catalog.Panels {
			if p.Name == "" {
				continue
			}
			d, ok := h.Catalog.Find(p.ID)
			add(p.Name, choose(ok, d.Reading, "Integration missing"), choose(ok, "device/"+d.ID, ""))
		}
	default:
		if !strings.HasPrefix(r, "Edit ") {
			return nil, false
		}
		var i int
		fmt.Sscanf(r, "Edit %d", &i)
		if i > 0 {
			add("Move up", "Earlier in dashboard", "up")
		}
		if i < 5 && h.Widgets[i+1] != "" {
			add("Move down", "Later in dashboard", "down")
		}
		add("Remove widget", "Keep device", "remove")
	}
	return list, true
}
func (m *Model) customize(a string) bool {
	h := &m.House
	w := h.Widgets[:]
	op, key, _ := strings.Cut(a, "/")
	switch op {
	case "pin":
		toggle(h.Favorites[:], key)
	case "app":
		toggle(h.Apps[:], key)
	case "add":
		if i := slices.Index(w, ""); i >= 0 {
			w[i] = key
		}
		m.Nav.pop()
	case "up", "down", "remove":
		var i int
		fmt.Sscanf(m.Nav.route(), "Edit %d", &i)
		if op == "remove" {
			copy(w[i:], w[i+1:])
			w[len(w)-1] = ""
		} else {
			j := choose(op == "up", i-1, i+1)
			w[i], w[j] = w[j], w[i]
		}
		m.Nav.pop()
	default:
		return false
	}
	return true
}
func (m *Model) HouseholdEvents(now time.Time) {
	c := m.House.Catalog
	if c == nil {
		return
	}
	id := ""
	for _, d := range c.Devices[:c.Count] {
		if d.Offline {
			id = d.ID
			break
		}
	}
	m.syncEvent(now, "Smart home", id, "Lab / Device unavailable", "Check availability in Smart home.", banner)
}
