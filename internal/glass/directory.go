package glass

import (
	"math/bits"
	"strconv"
)

// Targets have a fixed vocabulary for the bounded directory.
var roomActions = func() (actions [32]string) {
	for i := range actions {
		actions[i] = "room" + strconv.Itoa(i)
	}
	return
}()

// Only geometry enters the shared layer cache.
func (c canvas) directoryBase(rows int) {
	w, h := c.Rect.Dx(), c.Rect.Dy()
	c.veil(rect(34, 126, w-68, 184), 34)
	c.veil(rect(34, 330, w-68, h-365), 34)
	for i := range rows {
		x, y, b, d := c.roomBounds(i)
		c.veil(rect(x, y, b, d), 26)
	}
}
func (c canvas) roomBounds(i int) (int, int, int, int) {
	w := c.Rect.Dx()
	if w == H {
		return 58, 405 + i*177, w - 116, 161
	}
	dx := (w - 100) / 2
	return 58 + i%2*dx, 396 + i/2*133, dx - 16, 118
}
func (v *View) directory(m Model) {
	l, n := m.Line, m.Nav
	w, h := v.Rect.Dx(), v.Rect.Dy()
	route := n.route()
	multi := route == "Multiple"
	announce := route == "Broadcast" || multi
	start := min(n.Offset, max(0, (l.Count-1)/4*4))
	rows := min(4, l.Count-start)
	v.background(directoryShell, rows)
	v.button(40, 32, 148, "< Back", "Back")
	v.button(w-188, 32, 148, "Home", "Home")
	v.text(w/2, 64, 36, ink, w-390, true, choose(announce, "Announcements", "Intercom"))
	v.symbolAt(symbol{id: choose(announce, "broadcast", "intercom"), tone: choose(announce, blue, iris)}, 108, 216, 84)
	right := w - 310
	v.aligned(174, 190, 29, ink, right-192, true, choose(announce, "One-way voice", "Room to room"), true)
	hint := choose(announce, "Choose where to send", "Choose a display to call")
	if multi {
		hint = strconv.Itoa(bits.OnesCount32(n.Audience)) + " selected"
	}
	v.aligned(174, 241, 20, secondary, right-192, false, hint, true)
	any := false
	for _, r := range l.Rooms[:l.Count] {
		any = any || r.ID != "" && r.Available && r.Broadcast
	}
	switch route {
	case "":
		v.key(right, 144, 246, "Announcements", "Broadcast", violet)
		v.button(right, 226, 246, "Call settings", "Call settings")
	case "Rooms":
		v.button(right, 186, 246, "Announcements", "Broadcast")
	case "Broadcast":
		v.key(right, 144, 246, "All eligible displays", choose(any, "All rooms", ""), violet)
		v.button(right, 226, 246, "Select multiple", choose(any, "Multiple", ""))
	case "Multiple":
		v.key(right, 186, 246, "Review selection", choose(n.Audience != 0, "Review", ""), violet)
	}
	v.aligned(68, 365, 24, ink, 380, true, choose(announce, "Destinations", "Rooms"), true)
	if route == "" {
		v.text(w-175, 365, 19, violet, 230, true, "Call options  >")
		v.hit(w-295, 333, 240, 62, "Rooms")
	}
	if rows == 0 {
		v.text(w/2, h/2+140, 25, secondary, w-150, true, choose(l.Loading, "Checking displays", "No eligible displays found"))
	}
	for j := range rows {
		i := start + j
		r := l.Rooms[i]
		x, y, b, d := v.roomBounds(j)
		enabled := r.Available && r.ID != "" && (!announce || r.Broadcast)
		selected := n.Audience&(1<<i) != 0
		cy := y + d/2
		v.symbolAt(symbol{id: roomArt(r.Name), tone: choose(enabled, choose(selected, iris, blue), steel)}, x+60, cy, 62)
		v.aligned(x+111, cy-18, 24, ink, b-287, true, r.Name, true)
		v.box(x+112, cy+16, 12, 12, 6, choose(enabled, green, secondary), 1, false)
		v.aligned(x+134, cy+22, 18, secondary, b-300, false, choose(enabled, "Available", "Unavailable"), true)
		if !enabled && route == "Rooms" {
			v.hit(x, y, b, d, roomActions[i])
		}
		if enabled {
			label := choose(announce, "Record", "Call")
			if multi {
				label = choose(selected, "Selected", "Select")
			}
			v.box(x+b-161, cy-30, 140, 60, 20, choose(selected, violet, white), .85, false)
			v.text(x+b-91, cy, 20, choose(selected, white, violet), 125, true, label)
			v.hit(x, y, b, d, roomActions[i])
		}
	}
	if start > 0 {
		v.button(60, h-111, 163, "Previous", "Earlier")
	}
	if start+4 < l.Count {
		v.button(w-223, h-111, 163, "Next", "More")
	}
	v.text(w/2, h-79, 18, secondary, w-470, false, choose(announce, "Voice only   /   30 seconds max", "Display availability only"))
}

// Artwork only. Discovery labels never establish a room or a permission.
func roomArt(label string) string {
	switch label {
	case "Living Room":
		return "sofa"
	case "Kitchen":
		return "pot"
	case "Bedroom":
		return "bed"
	}
	return "display"
}
