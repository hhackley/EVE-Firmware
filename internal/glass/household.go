package glass

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ygelfand/LANovo/internal/house"
)

type Household struct {
	CycleID, CycleAction string
	Choice               int
	Desired              string
	CycleRevision        uint64
	Command
	Catalog *house.Catalog
	Layout
	Message    string
	Restricted bool
}

func (m Model) smart() bool     { return m.operations() || m.Page == "house" || m.Page == "cameras" }
func houseEnabled(m Model) bool { return m.House.Catalog != nil }

// ObserveHouse replaces the published projection before processing any input.
func (m *Model) ObserveHouse(next *house.Catalog, resetScope bool) {
	h := &m.House
	previous := h.Catalog
	if next == previous && !resetScope {
		return
	}
	h.Catalog = next
	epochChanged := previous != nil && next != nil && previous.Epoch != next.Epoch
	lost := next == nil || next.Status != "Connected"
	if resetScope || lost || epochChanged {
		inbox := &m.Tools.Inbox
		for _, n := range inbox.items[:inbox.count] {
			if n.source == "Smart home" && n.id() == m.Tools.SelectedNotice {
				m.Tools.SelectedNotice = ""
				if m.Page == "Notifications" && m.Nav.route() == "Details" {
					m.Nav.pop()
				}
				break
			}
		}
		m.dropSource("Smart home", nil)
		if (m.Page == "house" || m.Page == "litter") && m.Nav.Depth != 0 {
			m.Nav = Navigation{}
			h.Restricted = !lost
		}
		if lost {
			h.Restricted = false
		}
		h.Command = Command{}
		h.Message = ""
		for i, id := range h.Favorites {
			if _, ok := next.Find(id); resetScope || !ok {
				h.Favorites[i] = ""
			}
		}
		for i, key := range h.Widgets {
			if id, device := strings.CutPrefix(key, "device/"); device {
				if _, ok := next.Find(id); resetScope || !ok {
					h.Widgets[i] = ""
				}
			} else if id, room := strings.CutPrefix(key, "area/"); room {
				allowed := false
				if !resetScope && !lost {
					for _, d := range next.Devices[:next.Count] {
						allowed = allowed || d.AreaID == id
					}
				}
				if !allowed {
					h.Widgets[i] = ""
				}
			}
		}
	}
	if h.Request.ID != "" {
		q := h.Request
		d, _ := next.Find(q.ID)
		if !h.Command.applicable(next, d) || h.Result == house.Requested && !d.Allows(q) {
			h.Command = Command{}
		}
	}
	if previous != nil && previous.Status != "Connected" && !lost {
		h.Restricted = false
	}
}

type homeCard struct{ title, value, action, icon string }

func (m Model) cards() (string, []homeCard) {
	if m.operations() {
		return m.adminCards()
	}
	h := m.House
	c := h.Catalog
	r := m.Nav.route()
	var list []homeCard
	add := func(name, value, id, icon string) { list = append(list, homeCard{name, value, id, icon}) }
	if c.Status != "Connected" {
		add("Home Assistant", c.Status, "", "cloud")
		return c.Title, list
	}
	if custom, ok := m.customCards(r); ok {
		return r, custom
	}
	if c.Count == 0 {
		return "No shared devices", nil
	}
	if r == "" {
		for _, key := range h.Widgets {
			if key != "" {
				list = append(list, m.widget(key))
			}
		}

		for _, a := range [][3]string{{"All devices", fmt.Sprintf("%d shared devices", c.Count), "box"}, {"Rooms", "Browse by area", "lens"}, {"This room", "Unavailable", "bulb"}, {"Favorites", "Pinned devices", "bell"}, {"Frequently used", "Recent activity", "clock"}, {"Lighting", "Lights", "bulb"}, {"Climate", "Heating and cooling", "sun"}, {"Sensors", "Read only", "cloud"}, {"Availability", "Offline devices", "cloud"}} {
			if !slices.Contains(h.Widgets[:], a[0]) {
				add(a[0], a[1], a[0], a[2])
			}
		}
		return c.Title, list
	}
	if strings.HasPrefix(r, "device/") {
		d, ok := c.Find(strings.TrimPrefix(r, "device/"))
		if !ok {
			return "Access unavailable", nil
		}
		add(d.Area, d.Reading, "", deviceIcon(d))
		return d.Name, list
	}
	areas := map[string]int{}
	for _, d := range c.Devices[:c.Count] {
		if d.AreaID != "" || m.Prefs.Native {
			areas[d.AreaID]++
		}
	}
	var order [house.Limit]int
	for i := range c.Count {
		order[i] = i
	}
	if r == "Frequently used" {
		slices.SortStableFunc(order[:c.Count], func(a, b int) int { return c.Devices[b].Uses - c.Devices[a].Uses })
	}
	for _, i := range order[:c.Count] {
		d := c.Devices[i]
		if r == "Rooms" {
			if areas[d.AreaID] > 0 {
				add(fallback(d.Area, "Unassigned"), fmt.Sprintf("%d devices", areas[d.AreaID]), "area/"+d.AreaID, "room")
				delete(areas, d.AreaID)
			}
			continue
		}
		if r == "All devices" || r == "area/"+d.AreaID || r == "Favorites" && slices.Contains(h.Favorites[:], d.ID) || r == "Frequently used" && d.Uses > 0 || r == "Lighting" && d.Kind == "light" || r == "Climate" && d.Kind == "climate" || r == "Sensors" && strings.HasSuffix(d.Kind, "sensor") || r == "Availability" && d.Offline || r == "Switches & more" && (d.Kind == "switch" || d.Kind == "fan" || d.Kind == "humidifier") {
			item := houseDeviceRow(d)
			list = append(list, item)
		}
	}
	if id, ok := strings.CutPrefix(r, "area/"); ok {
		for _, d := range c.Devices[:c.Count] {
			if d.AreaID == id {
				return fallback(d.Area, "Unassigned"), list
			}
		}
		return "Access unavailable", nil
	}
	return r, list
}
func deviceIcon(d house.Device) string {
	switch d.Kind {
	case "light":
		return "bulb"
	case "climate":
		return "sun"
	case "fan", "humidifier":
		return "cloud"
	}
	return "box"
}

// Catalog refreshes can replace unrelated readings during a press. Preserve
// navigation and a control on the same observed revision through that update.
func (m Model) SameHouseTarget(old Model, action string) bool {
	h, prior := m.House, old.House
	if !m.KitchenHouse() || old.Portrait != m.Portrait || m.Nav != old.Nav ||
		m.Line.busy() || m.Nav.Result != "" || m.alerting() ||
		h.Restricted || h.Catalog == nil || prior.Catalog == nil ||
		h.Catalog.Status != "Connected" || h.Catalog.Epoch != prior.Catalog.Epoch {
		return false
	}
	id, device := strings.CutPrefix(m.Nav.route(), "device/")
	if device && (strings.HasPrefix(action, "set/") || action == "submit" || action == "Cancel request") {
		d, ok := h.Catalog.Find(id)
		was, existed := prior.Catalog.Find(id)
		return ok && existed && d == was && h.Command == prior.Command
	}
	// The route action still re-resolves the selected room, device or
	// customization row against the current authorized catalog.
	return h.Layout == prior.Layout
}

func (m *Model) houseAction(a string) string {
	h := &m.House
	if h.Restricted || h.Catalog == nil || h.Catalog.Status != "Connected" {
		switch a {
		case "Back", "Overview":
			h.Restricted = false
			m.Nav.pop()
		case "Refresh":
			return "house-refresh"
		}
		return ""
	}
	h.Message = ""
	if slices.Contains(houseNav[:], a) {
		m.Nav = Navigation{}
		if a != "Overview" {
			m.Nav.push(a)
		}
		return ""
	}
	if id, ok := strings.CutPrefix(m.Nav.route(), "device/"); ok {
		d, _ := h.Catalog.Find(id)
		if nextID, switchDevice := strings.CutPrefix(a, "house-device/"); m.KitchenHouse() && switchDevice {
			if next, allowed := h.Catalog.Find(nextID); allowed && next.Kind == d.Kind {
				m.Nav.Stack[m.Nav.Depth-1] = "device/" + nextID
			}
			return ""
		}
		switch a {
		case "submit":
			if h.Result == house.Requested && h.Request.Epoch == h.Catalog.Epoch && d.Allows(h.Request) {
				h.Result = house.Pending
			}
			return ""
		case "Cancel request":
			if h.Result == house.Requested {
				h.Command = Command{}
			}
			return ""
		}
		var op, value int
		if strings.HasPrefix(a, "set/") {
			if n, _ := fmt.Sscanf(a, "set/%d/%d", &op, &value); n == 2 && op >= 0 && op < len(d.Controls) && a == fmt.Sprintf("set/%d/%d", op, value) {
				q := house.Request{ID: id, Epoch: h.Catalog.Epoch, Revision: d.Revision, Op: house.Operation(op), Value: value}
				if d.Allows(q) && h.canDraft(id) {
					control := d.Controls[q.Op]
					control.Current = 0
					h.Command = Command{Request: q, Result: house.Requested, Control: control}
				}
			}
			return ""
		}
	}
	if a == "Customize" || a == "Household apps" {
		m.Nav = Navigation{}
		m.Nav.push(a)
		return ""
	}
	if m.Nav.Depth == 0 {
		if id, ok := strings.CutPrefix(a, "area/"); ok && (id != "" || m.KitchenHouse()) {
			for _, d := range h.Catalog.Devices[:h.Catalog.Count] {
				if d.AreaID == id {
					m.Nav.push(a)
					return ""
				}
			}
		}
		switch a {
		case "Shortcuts", "All devices", "Rooms", "Favorites", "Lighting", "Climate", "Sensors", "Availability", "This room", "Switches & more":
			m.Nav.push(a)
			return ""
		}
		if id, ok := strings.CutPrefix(a, "device/"); ok {
			if _, allowed := h.Catalog.Find(id); allowed {
				m.Nav.push(a)
			}
			return ""
		}
	}
	_, list := m.cards()
	switch a {
	case "Back":
		m.Nav.pop()
	case "Scroll up", "Scroll down":
		delta := choose(a == "Scroll up", -2, 2)
		m.Nav.Offset = min(max(0, len(list)-8), max(0, m.Nav.Offset+delta))
	case "Next":
		if m.Nav.Offset+9 < len(list) {
			m.Nav.Offset += 9
		}
	case "Previous":
		m.Nav.Offset = max(0, m.Nav.Offset-9)
	case "Refresh":
		return "house-refresh"
	default:
		for _, item := range list {
			if a != "" && item.action == a {
				if m.customize(a) {
					return "house-save"
				}
				m.Nav.push(a)
				break
			}
		}
	}
	return ""
}

func (v *View) household(m Model) {
	if m.Page == "house" {
		v.smartHome(m)
		return
	}
	if m.Page == "cameras" {
		v.cameraView(m)
		return
	}
	w, h := v.Rect.Dx(), v.Rect.Dy()
	title, list := m.cards()
	v.background(grid, min(9, max(0, len(list)-m.Nav.Offset)))
	v.button(34, 30, 132, "< Back", "Back")
	v.button(w-166, 30, 132, "Apps", "Apps")
	v.text(w/2, 59, 32, ink, w-350, true, title)
	caption := "Simulation   /   Video only"
	if m.operations() {
		caption = "Local terminal"
		if m.Page == "everyday" {
			caption = "Simulation  /  No live operations"
		}
	}
	if !m.operations() && m.House.Message != "" {
		caption += "   /   " + m.House.Message
	}
	v.text(w/2, 112, 19, secondary, w-62, false, caption)
	cols, dx, dy := gridSize(w)
	start := min(m.Nav.Offset, len(list))
	if start == len(list) {
		v.text(w/2, h/2, 26, secondary, w-80, true, "No matching devices")
	}
	for i, item := range list[start:min(start+9, len(list))] {
		x, y := 34+i%cols*dx, 154+i/cols*dy
		if item.icon == "clock" {
			v.dial(x+47, y+54, violet, false)
		} else {
			v.mark(x+47, y+54, item.icon, violet)
		}
		v.text(x+dx/2+21, y+54, 23, ink, dx-104, true, item.title)
		v.text(x+dx/2-8, y+100, 19, secondary, dx-42, false, item.value)
		if item.action != "" {
			v.hit(x, y, dx-16, dy-16, item.action)
		}
	}
	if start > 0 {
		v.button(34, h-91, 142, "Previous", "Previous")
	}
	if start+9 < len(list) {
		v.button(w-176, h-91, 142, "Next", "Next")
	}
	v.button(w/2-85, h-91, 170, "Home", "Home")
}
