package glass

import (
	"image"
	"slices"
	"strconv"
	"strings"

	"github.com/ygelfand/LANovo/internal/house"
)

const houseInk = 0x28594b

type houseLayout struct {
	x, y, w  int
	portrait bool
}

func smartLayout(portrait bool) houseLayout {
	if portrait {
		return houseLayout{36, 217, H - 72, true}
	}
	return houseLayout{246, 129, W - 282, false}
}

func (c canvas) smartBase(portrait bool) {
	l := smartLayout(portrait)
	if !portrait {
		c.veil(rect(36, l.y, 190, 598), 28)
	}
	c.veil(rect(l.x, l.y, l.w, choose(portrait, 961, 598)), 30)
}

var houseNav = [...]string{"Overview", "Rooms", "All devices", "Favorites"}

func (v *View) smartHome(m Model) {
	l := smartLayout(m.Portrait)
	w, h := v.Rect.Dx(), v.Rect.Dy()
	c := m.House.Catalog
	r := m.Nav.route()
	key := layerKey{layout: smartShell, field: smartField, portrait: m.Portrait}
	if !pilotBuild || !v.pilotLayer(key) {
		layers.Lock()
		copy(v.Pix, layers.load(key).Pix)
		layers.Unlock()
	}
	v.button(36, 32, 112, "Back", "Back")
	v.button(w-148, 32, 112, "Home", "Home")
	v.aligned(174, 61, 34, ink, w-340, true, "Smart Home", true)
	if m.Prefs.Native && c == nil {
		v.houseEmpty(l, "Home Assistant unavailable", "No household controls are connected.")
		v.houseKey(w-160, h-68, 124, "Refresh", "Refresh", false)
		return
	}
	connected := c != nil && c.Status == "Connected" && !m.House.Restricted
	v.aligned(175, 97, 17, houseInk, w-205, true, choose(m.Prefs.Native, choose(connected, "Home Assistant  /  Connected", "Home Assistant"), choose(connected, "Synthetic preview  /  Fixture connected", "Synthetic preview")), true)
	for i, tab := range houseNav {
		x, y, width := 49, l.y+23+i*66, 164
		if l.portrait {
			width = (l.w - 24) / 4
			x, y = l.x+i*(width+8), 132
		}
		selected := r == tab || i == 0 && r == "" && connected
		v.houseKey(x, y, width, tab, choose(connected, tab, ""), selected)
	}
	v.houseKey(w-160, h-68, 124, "Refresh", "Refresh", false)
	if !connected {
		title, detail := "Home Assistant unavailable", "Waiting for a fresh authorized catalog."
		if m.House.Restricted {
			title, detail = "Access unavailable", "Return to the overview after access is restored."
		} else if c != nil {
			switch c.Status {
			case "Disconnected":
				title = "Home Assistant disconnected"
			case "Loading":
				title = "Waiting for Home Assistant"
			case "Stale":
				title = "Device observations are stale"
			}
		}
		v.houseEmpty(l, title, detail)
		return
	}
	if c.Count == 0 && r != "Customize" && r != "Pin apps" {
		v.houseEmpty(l, "No shared devices", "The authorized catalog is connected and empty.")
		return
	}
	if r == "" {
		if slices.ContainsFunc(m.House.Widgets[:], func(key string) bool {
			return key != "" && key != "This room" && m.widget(key).action != ""
		}) {
			v.houseKey(l.x, h-68, 124, "Shortcuts", "Shortcuts", false)
		}
		v.houseOverview(l, m)
		return
	}
	if id, ok := strings.CutPrefix(r, "device/"); ok {
		if d, found := c.Find(id); found {
			v.houseDetail(l, m.House, d)
		} else {
			v.houseEmpty(l, "Access unavailable", "Choose a currently shared device.")
		}
		return
	}
	title, list := m.cards()
	if m.Prefs.Native && len(list) > 8 {
		v.aligned(l.x+l.w-190, l.y+41, 16, secondary, 169, false, "Swipe to scroll", true)
	}
	v.aligned(l.x+30, l.y+41, 30, ink, l.w-60, true, title, true)
	if m.House.Message != "" {
		v.aligned(l.x+30, v.Rect.Dy()-86, 18, houseInk, l.w-64, false, m.House.Message, true)
	}
	if len(list) == 0 {
		v.text(l.x+l.w/2, l.y+193, 23, secondary, l.w-64, false, "No matching shared devices")
	}
	start := min(m.Nav.Offset, len(list))
	end := min(start+9, len(list))
	if m.Prefs.Native {
		start = min(start, max(0, len(list)-8))
		end = min(start+8, len(list))
	}
	cols := choose(l.portrait, 1, 2)
	span := (l.w - 60) / cols
	for i, item := range list[start:end] {
		x, y := l.x+30+(i%cols)*span, l.y+82+(i/cols)*choose(l.portrait, 86, 81)
		v.houseRow(x, y, span-10, item)
	}
	if start > 0 {
		v.houseKey(l.x+30, h-68, 134, "Previous", choose(m.Prefs.Native, "Scroll up", "Previous"), false)
	}
	if end < len(list) {
		v.houseKey(l.x+178, h-68, 134, "Next", choose(m.Prefs.Native, "Scroll down", "Next"), false)
	}
}

func (v *View) houseEmpty(l houseLayout, title, detail string) {
	x, y := l.x+l.w/2, l.y+choose(l.portrait, 344, 225)
	v.houseIcon(x, y-64, "lens")
	v.text(x, y, 32, ink, l.w-60, true, title)
	v.text(x, y+54, 21, secondary, l.w-70, false, detail)
}

func (v *View) houseKey(x, y, w int, title, action string, selected bool) {
	fill, label := 0xf3f5fc, houseInk
	if selected {
		fill, label = houseInk, white
	} else if action == "" {
		label = secondary
	}
	v.box(x, y, w, 54, 13, fill, .88, false)
	v.text(x+w/2, y+27, 18, label, w-14, true, title)
	if action != "" {
		v.hit(x, y, w, 54, action)
	}
}

func (v *View) houseOverview(l houseLayout, m Model) {
	h := m.House
	x, y, width := l.x+30, l.y+22, l.w-60
	v.aligned(x, y+25, 36, ink, width-42, true, "Home overview", true)
	caption := choose(m.Prefs.Native, "Home Assistant  /  Nearby devices first", "Shared devices from the fixture")
	v.aligned(x, y+65, 19, houseInk, width-48, true, fallback(h.Message, caption), true)

	var favorites [3]house.Device
	n := 0
	for _, id := range h.Favorites {
		if d, ok := h.Catalog.Find(id); ok && n < len(favorites) {
			favorites[n] = d
			n++
		}
	}
	// Use the catalog as a browse shortcut when no favorites are configured.
	v.aligned(x, y+123, 24, ink, width, true, choose(n > 0, "Favorites", "Shared devices"), true)
	if n == 0 {
		n = min(len(favorites), h.Catalog.Count)
		copy(favorites[:], h.Catalog.Devices[:n])
	}
	cols := choose(l.portrait, 2, 3)
	tile := width / cols
	for i, d := range favorites[:n] {
		v.houseRow(x+(i%cols)*tile, y+151+(i/cols)*90, tile-12, houseDeviceRow(d))
	}
	roomTop := y + 271 + choose(l.portrait, 118, 0)
	v.aligned(x, roomTop, 24, ink, width, true, "Rooms", true)
	var shown [3]string
	count := 0
	catalog := h.Catalog.Devices[:h.Catalog.Count]
	for _, d := range catalog {
		if d.AreaID == "" || slices.Contains(shown[:count], d.AreaID) {
			continue
		}
		total := 0
		for _, other := range catalog {
			if other.AreaID == d.AreaID {
				total++
			}
		}
		rx, ry := x+(count%cols)*tile, roomTop+35+(count/cols)*95
		v.houseTile(rx, ry, tile-12, homeCard{d.Area, strconv.Itoa(total) + " shared", "area/" + d.AreaID, "room"}, count)
		shown[count] = d.AreaID
		count++
		if count == len(shown) {
			break
		}
	}
	if count == 0 {
		v.aligned(x, roomTop+62, 20, secondary, width, false, "No authorized room assignments", true)
	}
	section := roomTop + choose(l.portrait, 263, 155)
	v.aligned(x, section, 24, ink, width, true, "Browse by type", true)
	tile = width / choose(l.portrait, 2, 4)
	for i, name := range [...]string{"Lighting", "Climate", "Switches & more", "Sensors"} {
		c := choose(l.portrait, 2, 4)
		v.houseKey(x+(i%c)*tile, section+32+(i/c)*68, tile-12, name, name, false)
	}
	v.houseKey(l.x+l.w-154, y+4, 124, "Customize", "Customize", false)
}

func houseDeviceRow(d house.Device) homeCard {
	value := d.Reading
	if d.Offline {
		value = "Unavailable"
	} else if !d.Writable {
		value += "  /  Read only"
	}
	return homeCard{d.Name, value, "device/" + d.ID, houseDeviceIcon(d)}
}

func houseDeviceIcon(d house.Device) string {
	switch d.Kind {
	case "climate":
		return "thermostat"
	case "switch":
		return "switch"
	case "sensor", "binary_sensor":
		return "sensor"
	default:
		return deviceIcon(d)
	}
}

func (v *View) houseRow(x, y, w int, item homeCard) {
	v.line(x, y+70, x+w, y+70, 2, white)
	v.houseIcon(x+27, y+35, item.icon)
	v.aligned(x+61, y+24, 21, ink, w-93, true, item.title, true)
	v.aligned(x+61, y+51, 17, secondary, w-88, false, item.value, true)
	if item.action != "" {
		v.text(x+w-11, y+33, 20, houseInk, 18, true, ">")
		v.hit(x, y, w, 70, item.action)
	}
}

func (v *View) houseTile(x, y, w int, item homeCard, style int) {
	fill := [...]int{0xd3e5dc, 0xeeebf8, 0xe0ebf7}[style]
	v.box(x, y, w, 81, 18, fill, .88, false)
	v.houseIcon(x+28, y+40, item.icon)
	v.aligned(x+58, y+28, 21, ink, w-85, true, item.title, true)
	v.aligned(x+58, y+56, 17, secondary, w-80, false, item.value, true)
	v.hit(x, y, w, 81, item.action)
}

func (v *View) houseIcon(x, y int, icon string) {
	v.box(x-22, y-22, 44, 44, 14, 0xd9e9e3, 1, false)
	switch icon {
	case "room", "house":
		v.line(x-12, y-1, x, y-12, 3, houseInk)
		v.line(x, y-12, x+12, y-1, 3, houseInk)
		v.box(x-8, y-1, 16, 12, 2, houseInk, 1, false)
	case "thermostat":
		v.box(x-3, y-12, 6, 23, 3, houseInk, 1, false)
		v.box(x-6, y+3, 12, 12, 6, houseInk, 1, false)
	case "switch":
		v.box(x-12, y-7, 24, 14, 7, houseInk, 1, false)
		v.box(x-9, y-5, 10, 10, 5, white, 1, false)
	case "sensor":
		v.line(x-13, y+3, x-5, y+3, 2, houseInk)
		v.line(x-5, y+3, x+1, y-8, 2, houseInk)
		v.line(x+1, y-8, x+6, y+6, 2, houseInk)
		v.line(x+6, y+6, x+13, y, 2, houseInk)
	default:
		v.mark(x, y, icon, houseInk)
	}
}

type houseSlider struct {
	image.Rectangle
	op               house.Operation
	min, step, steps int
}

func (v *View) houseDetail(l houseLayout, h Household, d house.Device) {
	x, y, width := l.x+30, l.y+24, l.w-60
	v.houseIcon(x+24, y+28, houseDeviceIcon(d))
	v.aligned(x+62, y+25, 35, ink, width-70, true, d.Name, true)
	v.aligned(x+63, y+64, 19, secondary, width-70, false, fallback(d.Area, "No room assigned"), true)
	value := d.Reading
	if d.Offline {
		value = "Unavailable"
	} else if d.Kind == "climate" && d.Measured != "" {
		value = d.Measured
	}
	v.aligned(x, y+138, 39, ink, width, true, value, true)
	label := "Observed state"
	if d.Offline {
		label = "Device offline"
	} else if !d.Writable {
		label = "Read only"
	} else if d.Kind == "climate" {
		label = fallback(d.Operating, "Operating state unavailable")
		if d.Measured != "" {
			label = "Measured temperature  /  " + label
		}
	}
	v.aligned(x, y+182, 20, houseInk, width, true, label, true)
	if d.Offline || !d.Writable {
		return
	}
	cols := choose(l.portrait, 1, 2)
	span := width / cols
	i := 0
	for op, c := range d.Controls {
		if !c.Enabled || c.Step <= 0 || c.Min >= c.Max {
			continue
		}
		px, py := x+i%cols*span, y+224+i/cols*110
		v.houseControl(px, py, span-22, d, house.Operation(op), c, h)
		i++
	}
	if h.Request.ID == d.ID {
		q := h.Request
		label := string(h.Result)
		switch h.Result {
		case house.Requested:
			label = "Confirm " + q.Op.String() + " / " + d.Controls[q.Op].Label(q.Value)
		case house.Pending:
			label = "Pending / Submitting request"
		case house.Accepted:
			label = "Accepted / Waiting for observed state"
		case house.Confirmed:
			label = "Requested value observed"
		case house.Unknown:
			label = "Uncertain / No matching observation"
		case house.Failed:
			label = "Request failed"
		}
		at := l.y + choose(l.portrait, 875, 506)
		v.aligned(x, at, 20, houseInk, width, true, label, true)
		if h.Result == house.Requested {
			v.houseKey(x, at+17, 122, "Confirm", "submit", true)
			v.houseKey(x+136, at+17, 122, "Cancel", "Cancel request", false)
		}
	}
}

func houseSet(op house.Operation, value int) string {
	return "set/" + strconv.Itoa(int(op)) + "/" + strconv.Itoa(value)
}

func (v *View) houseControl(x, y, w int, d house.Device, op house.Operation, c house.Capability, h Household) {
	enabled := h.canDraft(d.ID)
	v.aligned(x, y+13, 20, ink, w/2, true, op.String(), true)
	v.text(x+w-54, y+13, 19, houseInk, 105, true, c.Label(c.Current))
	if c.Options[0] != "" {
		n := 0
		for _, option := range c.Options {
			if option != "" {
				n++
			}
		}
		span := w / max(1, n)
		place := 0
		for value, option := range c.Options {
			if option == "" {
				continue
			}
			a := ""
			if enabled && d.Allows(house.Request{ID: d.ID, Revision: d.Revision, Op: op, Value: value}) {
				a = houseSet(op, value)
			}
			v.houseKey(x+place*span, y+32, span-7, option, a, value == c.Current)
			place++
		}
		return
	}
	left, right := x+14, x+w-14
	steps := (c.Max - c.Min) / c.Step
	if steps <= 0 {
		return
	}
	end := c.Min + steps*c.Step
	if op == house.Target || op == house.Humidity {
		for i, delta := range [...]int{-c.Step, c.Step} {
			val := c.Current + delta
			a := ""
			if enabled && d.Allows(house.Request{ID: d.ID, Revision: d.Revision, Op: op, Value: val}) {
				a = houseSet(op, val)
			}
			v.houseKey(x+i*70, y+31, 60, choose(i == 0, "-", "+"), a, false)
		}
		v.aligned(x+152, y+59, 18, secondary, w-155, false, c.Label(c.Min)+" to "+c.Label(end), true)
		return
	}
	progress := left + (right-left)*(min(max(c.Current, c.Min), end)-c.Min)/(end-c.Min)
	v.line(left, y+54, right, y+54, 8, 0xb0c4bd)
	v.line(left, y+54, progress, y+54, 8, choose(enabled, houseInk, 0x658479))
	v.box(progress-11, y+43, 22, 22, 11, white, 1, false)
	if h.Request.ID == d.ID && h.Request.Op == op && (h.Result == house.Requested || h.busy()) {
		target := left + (right-left)*(h.Request.Value-c.Min)/(end-c.Min)
		v.box(target-3, y+37, 6, 15, 3, violet, 1, false)
	}
	v.aligned(x, y+82, 15, secondary, w/2, false, c.Label(c.Min), true)
	v.text(x+w-32, y+82, 15, secondary, 75, false, c.Label(end))
	if enabled && (op == house.Brightness || op == house.Kelvin) {
		v.sliders[v.sliderCount] = houseSlider{rect(left, y+28, right-left+1, 53), op, c.Min, c.Step, steps}
		v.sliderCount++
	}
}
