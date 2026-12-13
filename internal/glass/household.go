package glass

import (
	"fmt"
	"github.com/ygelfand/LANovo/internal/house"
	"image"
	"slices"
	"strings"
	"sync"
)

type Household struct {
	Command
	Catalog *house.Catalog
	Layout
	Message string
}

func (m Model) smart() bool     { return m.operations() || m.Page == "house" || m.Page == "cameras" }
func houseEnabled(m Model) bool { return m.House.Catalog != nil }

type homeCard struct{ title, value, action, icon string }

func (m Model) cards() (string, []homeCard) {
	if m.operations() {
		return m.adminCards()
	}
	if m.Page == "cameras" {
		return m.cameraCards()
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

		for _, a := range [][3]string{{"All devices", fmt.Sprintf("%d shared devices", c.Count), "box"}, {"Rooms", "Browse by area", "lens"}, {"This room", fallback(m.Management.Config.Room, "Unassigned"), "bulb"}, {"Favorites", "Pinned devices", "bell"}, {"Frequently used", "Recent activity", "clock"}, {"Lighting", "Lights", "bulb"}, {"Climate", "Heating and cooling", "sun"}, {"Sensors", "Read only", "cloud"}, {"Availability", "Offline devices", "cloud"}} {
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
		return d.Name, append(list, h.choices(d)...)
	}
	areas := map[string]int{}
	for _, d := range c.Devices[:c.Count] {
		areas[d.Area]++
	}
	devices := c.Devices
	if r == "Frequently used" {
		slices.SortStableFunc(devices[:c.Count], func(a, b house.Device) int { return b.Uses - a.Uses })
	}
	for _, d := range devices[:c.Count] {
		if r == "Rooms" {
			if areas[d.Area] > 0 {
				add(d.Area, fmt.Sprintf("%d devices", areas[d.Area]), "area/"+d.Area, "box")
				delete(areas, d.Area)
			}
			continue
		}
		if r == "All devices" || r == "area/"+d.Area || r == "This room" && d.Area != "" && d.Area == m.Management.Config.Room || r == "Favorites" && slices.Contains(h.Favorites[:], d.ID) || r == "Frequently used" && d.Uses > 0 || r == "Lighting" && d.Kind == "light" || r == "Climate" && d.Kind == "climate" || r == "Sensors" && strings.HasSuffix(d.Kind, "sensor") || r == "Availability" && d.Offline {
			add(d.Name, d.Area+"  /  "+d.Reading, "device/"+d.ID, deviceIcon(d))
		}
	}
	return strings.TrimPrefix(r, "area/"), list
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
func (m *Model) houseAction(a string) string {
	m.House.Message = ""
	if a == "Customize" || a == "Household apps" {
		m.Nav = Navigation{}
		m.Nav.push(a)
		return ""
	}
	_, list := m.cards()
	switch a {
	case "Back":
		m.Nav.pop()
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
				h := &m.House
				if a == "submit" && h.Result == house.Requested {
					h.Result = house.Pending
					return ""
				}
				if strings.HasPrefix(a, "set/") {
					d, ok := h.Catalog.Find(strings.TrimPrefix(m.Nav.route(), "device/"))
					var op house.Operation
					var value int
					fmt.Sscanf(a, "set/%d/%d", &op, &value)
					q := house.Request{ID: d.ID, Epoch: h.Catalog.Epoch, Revision: d.Revision, Op: op, Value: value}
					if ok && d.Allows(q) && !h.busy() {
						h.Command = Command{Request: q, Result: house.Requested}
					}
					return ""
				}
				m.Nav.push(a)
				break
			}
		}
	}
	return ""
}

// Cache the common nine-card landscape shell only. It never holds display data.
var boardBase = sync.OnceValue(func() *image.RGBA {
	c := canvas{image.NewRGBA(image.Rect(0, 0, W, H))}
	copy(c.Pix, wallpaper().Pix)
	dx := (W - 54) / 3
	for i := range 9 {
		c.panel(34+i%3*dx, 154+i/3*161, dx-16, 145, 34)
	}
	return c.RGBA
})

func (v *View) household(m Model) {
	if m.Page == "cameras" && v.video(m) {
		return
	}
	w, h := v.Rect.Dx(), v.Rect.Dy()
	title, list := m.cards()
	cached := !m.Portrait && len(list)-m.Nav.Offset >= 9
	if cached {
		copy(v.Pix, boardBase().Pix)
	}
	v.button(34, 30, 132, "< Back", "Back")
	if m.Page == "house" {
		v.button(w-166, 30, 132, "Refresh", "Refresh")
	} else {
		v.button(w-166, 30, 132, "Apps", "Apps")
	}
	v.text(w/2, 59, 32, ink, w-350, true, title)
	caption := "Simulation   /   Video only"
	if m.Page == "house" {
		caption = "Simulation   /   Home Assistant   /   " + m.House.Catalog.Status
	}
	if m.operations() {
		caption = "Local terminal"
		if m.Page == "everyday" || m.Admin.Demo != 0 || m.Nav.route() == "Release simulation" || m.Nav.route() == "Maintenance" {
			caption = "Simulation  /  No live operations"
		}
		if m.Admin.Message != "" {
			caption += "  /  " + m.Admin.Message
		}
	}
	if !m.operations() && m.House.Message != "" {
		caption += "   /   " + m.House.Message
	}
	v.text(w/2, 112, 19, secondary, w-62, false, caption)
	cols, dy := 3, 161
	if m.Portrait {
		cols, dy = 2, 192
	}
	dx := (w - 54) / cols
	start := min(m.Nav.Offset, len(list))
	if start == len(list) {
		v.text(w/2, h/2, 26, secondary, w-80, true, "No matching devices")
	}
	for i, item := range list[start:min(start+9, len(list))] {
		x, y := 34+i%cols*dx, 154+i/cols*dy
		if !cached {
			v.panel(x, y, dx-16, dy-16, 34)
		}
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
	if m.Page == "house" {
		v.button(w/2-196, h-91, 120, "Home", "Home")
		v.button(w/2-66, h-91, 132, "Panels", "Household apps")
		v.button(w/2+76, h-91, 130, "Customize", "Customize")
	} else {
		v.button(w/2-85, h-91, 170, "Home", "Home")
	}
}
