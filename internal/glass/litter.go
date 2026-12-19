package glass

import (
	"image"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ygelfand/LANovo/internal/house"
)

const litterInk = 0x454582

func robotPending(message string) bool { return message == "Pending" || message == "Awaiting HA" }

func (d Model) robotSettingStable(old Model, id string) bool {
	a, b := d.currentRobot().Details, old.currentRobot().Details
	if a == nil || b == nil {
		return false
	}
	before := slices.IndexFunc(b.Settings, func(c house.Setting) bool { return c.ID == id })
	after := slices.IndexFunc(a.Settings, func(c house.Setting) bool { return c.ID == id })
	if before < 0 || after < 0 {
		return false
	}
	p, q := b.Settings[before], a.Settings[after]
	return p.Revision == q.Revision && p.Current == q.Current && slices.Equal(p.Options, q.Options)
}

func (m Model) currentRobot() house.LitterObservation {
	h := m.House
	if h.Restricted {
		return house.LitterObservation{}
	}
	count, _ := h.Catalog.LitterCount()
	for i := range count {
		d := h.Catalog.LitterAt(i)
		if count == 1 && m.Nav.Depth == 0 || m.Nav.route() == "appliance/"+d.ID ||
			m.Nav.route() == "Controls" && m.Nav.Selected == d.ID {
			return d
		}
	}
	return house.LitterObservation{}
}

func (m Model) SamePetTarget(old Model, action string) bool {
	if m.Page != "litter" || old.Page != m.Page || m.Portrait != old.Portrait || m.Nav != old.Nav ||
		m.House.Restricted || old.House.Restricted || m.alerting() || old.alerting() || m.Line.busy() || old.Line.busy() {
		return false
	}
	if action == "Profiles" {
		return m.House.Catalog != nil && m.House.Catalog.Pets != nil
	}
	if action == "Controls" || action == "cycle" || action == "confirm-cycle" ||
		action == "cancel-cycle" || action == "apply-option" || action == "cancel-option" || strings.HasPrefix(action, "option/") {
		d, prior := m.currentRobot(), old.currentRobot()
		a, b := m.House, old.House
		if d.ID == "" || d.ID != prior.ID || a.Message != b.Message || a.CycleID != b.CycleID ||
			a.CycleRevision != b.CycleRevision || a.Choice != b.Choice || a.Desired != b.Desired {
			return false
		}
		if raw, ok := strings.CutPrefix(action, "option/"); ok {
			id, _, _ := strings.Cut(raw, "/")
			return m.robotSettingStable(old, id)
		}
		if action == "apply-option" {
			return m.robotSettingStable(old, a.CycleID)
		}
		return d.Revision == prior.Revision && d.Start == prior.Start && d.Stop == prior.Stop &&
			d.Offline == prior.Offline && (d.Details != nil && d.Details.Stale) == (prior.Details != nil && prior.Details.Stale)
	}
	return false
}

type litterLayout struct {
	hero, drawer, level, maintenance, controls image.Rectangle
}

func litterGeometry(portrait bool) litterLayout {
	if portrait {
		return litterLayout{
			rect(36, 130, 728, 440), rect(36, 590, 354, 192), rect(410, 590, 354, 192),
			rect(36, 802, 728, 206), rect(36, 1028, 728, 196),
		}
	}
	return litterLayout{
		rect(36, 130, 788, 405), rect(844, 130, 400, 192), rect(844, 343, 400, 192),
		rect(36, 555, 584, 199), rect(640, 555, 604, 199),
	}
}

func litterCollection(portrait bool) image.Rectangle {
	if portrait {
		return rect(36, 130, 728, 770)
	}
	return rect(36, 130, 1208, 604)
}

func (c canvas) litterPlate(r image.Rectangle) {
	c.box(r.Min.X, r.Min.Y, r.Dx(), r.Dy(), 29, 0xf4f6ff, .82, false)
	c.box(r.Min.X+2, r.Min.Y+2, r.Dx()-4, r.Dy()-4, 27, 0xbfc8f5, .37, false)
}

func (c canvas) litterBase(portrait, detail bool) {
	if !detail {
		c.litterPlate(litterCollection(portrait))
		return
	}
	l := litterGeometry(portrait)
	for _, r := range [...]image.Rectangle{l.hero, l.drawer, l.level, l.maintenance, l.controls} {
		c.litterPlate(r)
	}
	c.litterShape(l.hero.Min.X+157, l.hero.Min.Y+l.hero.Dy()/2, 215)
}

// The selection offset refers only to the positively projected appliance list.
func (m *Model) litterAction(action string) string {
	count, _ := m.House.Catalog.LitterCount()
	h := &m.House
	if m.Prefs.Native && !h.Restricted {
		if action == "Profiles" && h.Catalog != nil && h.Catalog.Pets != nil {
			m.Nav.push(action)
			return ""
		}
		if m.Nav.route() == "Profiles" {
			if action == "Back" {
				m.Nav.pop()
				return ""
			}
			return m.careAction(house.LitterObservation{}, action)
		}
		if m.Nav.route() == "Controls" {
			if action == "Back" {
				m.Nav.pop()
				if !robotPending(h.Message) {
					h.Message = ""
				}
				return ""
			}
			for i := range count {
				d := h.Catalog.LitterAt(i)
				if d.ID == m.Nav.Selected {
					return m.careAction(d, action)
				}
			}
			return ""
		}
		for i := range count {
			d := h.Catalog.LitterAt(i)
			if !(count == 1 && m.Nav.Depth == 0 || m.Nav.route() == "appliance/"+d.ID) {
				continue
			}
			if action == "Profiles" || action == "Controls" {
				m.Nav.Selected = d.ID
				m.Nav.push(action)
				if !robotPending(h.Message) {
					h.Message = ""
				}
				return ""
			}
			if d.Offline || d.Details != nil && d.Details.Stale {
				continue
			}
			if action == "cycle" && (d.Start || d.Stop) && !robotPending(h.Message) {
				h.CycleID, h.CycleRevision, h.CycleAction = d.ID, d.Revision, choose(d.Start, "start", "stop")
				h.Choice = 0
				h.Message = "Confirm"
				return ""
			}
			if action == "confirm-cycle" && h.Message == "Confirm" && h.CycleID == d.ID && h.CycleRevision == d.Revision && (h.CycleAction == "start" && d.Start || h.CycleAction == "stop" && d.Stop) {
				h.Message = "Pending"
				return h.CycleAction
			}
		}
		if !robotPending(h.Message) {
			h.Message = ""
		}
	}
	if m.House.Restricted || count < 2 {
		return ""
	}
	if action == "Back" {
		m.Nav.pop()
		return ""
	}
	if m.Nav.Depth != 0 {
		return ""
	}
	switch action {
	case "Next":
		if m.Nav.Offset+3 < count {
			m.Nav.Offset += 3
		}
	case "Previous":
		m.Nav.Offset = max(0, m.Nav.Offset-3)
	default:
		for i := m.Nav.Offset; i < min(m.Nav.Offset+3, count); i++ {
			d := m.House.Catalog.LitterAt(i)
			if action == "appliance/"+d.ID && d.ID != "" {
				m.Nav.push(action)
				break
			}
		}
	}
	return ""
}

func (v *View) litterApp(m Model) {
	c := m.House.Catalog
	w := v.Rect.Dx()
	l := litterGeometry(m.Portrait)
	n, available := c.LitterCount()

	status, body := "", ""
	switch {
	case m.House.Restricted || c != nil && c.Status == "Restricted":
		status, body = "Access restricted", "Appliance data is unavailable on this display."
	case !available:
		status, body = "Appliance service unavailable", "No appliance source is available on this display."
	case n == 0:
		status, body = "No shared appliances", "The authorized appliance catalog is empty."
	}
	var d house.LitterObservation
	if status == "" {
		if n == 1 && m.Nav.Depth == 0 {
			d = c.LitterAt(0)
		} else if m.Nav.Depth != 0 {
			for i := range n {
				item := c.LitterAt(i)
				if m.Nav.route() == "appliance/"+item.ID || (m.Nav.route() == "Profiles" || m.Nav.route() == "Controls") && m.Nav.Selected == item.ID {
					d = item
					break
				}
			}
			if d.ID == "" {
				status, body = "Access restricted", "Choose a currently shared appliance."
			}
		}
	}
	sub := m.Nav.route() == "Profiles" || m.Nav.route() == "Controls"
	layout := choose(d.ID != "" && !sub, litterShell, litterCollectionShell)
	layers.Lock()
	copy(v.Pix, layers.load(layerKey{layout: layout, field: litterField, portrait: m.Portrait}).Pix)
	layers.Unlock()
	v.cameraKey(36, 30, 100, "Back", "Back", false)
	v.cameraKey(w-168, 30, 62, "Home", "Home", false)
	v.cameraKey(w-98, 30, 62, "Apps", "Apps", false)
	v.aligned(154, 52, choose(m.Portrait, 25, 34), ink, choose(m.Portrait, 166, w-650), true, "Litter-Robot", true)
	v.aligned(161, 87, 18, litterInk, w-350, false, choose(c.LitterSynthetic(), "Synthetic appliance data", "Appliance status"), true)
	if m.Prefs.Native && c != nil && c.Pets != nil && !m.House.Restricted {
		if m.Nav.route() == "Profiles" {
			v.carePanel(m, d)
			return
		}
		v.cameraKey(w-458, 30, 128, "Pet profiles", "Profiles", false)
	}
	if d.ID == "" {
		r := litterCollection(m.Portrait)
		if status == "" {
			v.litterCatalog(l.hero, m, n)
			if m.Portrait {
				v.litterShape(w/2, r.Max.Y-196, 245)
			} else {
				v.litterShape(r.Max.X-220, r.Min.Y+r.Dy()/2, 254)
			}
		} else {
			x, y := r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2
			v.litterShape(x, y-82, 154)
			v.text(x, y+48, 30, ink, r.Dx()-48, true, status)
			v.text(x, y+93, 19, secondary, r.Dx()-48, false, body)
		}
		return
	}
	if sub {
		v.carePanel(m, d)
		return
	}
	if m.Prefs.Native {
		v.cameraKey(w-322, 30, 135, "Settings", "Controls", true)
	}
	v.litterHero(l.hero, d)
	v.litterGauge(l.drawer, "Waste drawer", "box", 0x26796a, d.Drawer)
	v.litterGauge(l.level, "Litter level", "cloud", 0x6254a8, d.Level)
	v.litterMaintenance(l.maintenance, d)
	r := l.controls
	v.aligned(r.Min.X+26, r.Min.Y+38, 24, ink, r.Dx()-52, true, "Appliance controls", true)
	v.box(r.Min.X+26, r.Min.Y+72, r.Dx()-52, 73, 16, 0xf3f4fc, .86, false)
	if m.Prefs.Native && d.Details != nil {
		v.aligned(r.Min.X+28, r.Min.Y+169, 17, litterInk, r.Dx()-56, false, "Sleep window   "+fallback(d.Details.From, "--")+"  to  "+fallback(d.Details.Until, "--"), true)
	}
	if m.Prefs.Native && (d.Start || d.Stop) {
		label := choose(d.Start, "Start cycle", "Stop cycle")
		msg := m.House.Message
		if m.House.CycleID != d.ID || m.House.CycleAction == "setting" || msg == "Confirm" && m.House.CycleRevision != d.Revision {
			msg = ""
		}
		if msg == "Confirm" {
			v.cameraKey(r.Min.X+30, r.Min.Y+78, 220, "Confirm "+label, "confirm-cycle", true)
			v.cameraKey(r.Min.X+270, r.Min.Y+78, 144, "Cancel", "cancel-cycle", false)
		} else {
			v.cameraKey(r.Min.X+30, r.Min.Y+78, 200, label, choose(msg == "Pending", "", "cycle"), true)
			v.aligned(r.Min.X+250, r.Min.Y+108, 18, secondary, r.Dx()-280, false, msg, true)
		}
		return
	}
	if m.House.CycleID == d.ID && m.House.CycleAction != "setting" && m.House.Message != "" {
		v.text(r.Min.X+r.Dx()/2, r.Min.Y+108, 19, litterInk, r.Dx()-50, true, m.House.Message)
		return
	}
	v.cameraGlyph(r.Min.X+61, r.Min.Y+108, "lock")
	v.aligned(r.Min.X+109, r.Min.Y+108, 20, secondary, r.Dx()-135, false, "Remote controls unavailable", true)
}

func (v *View) litterCatalog(r image.Rectangle, m Model, count int) {
	x, y, width := r.Min.X+26, r.Min.Y+28, r.Dx()-52
	v.aligned(x, y+10, 25, ink, width, true, "Shared appliances", true)
	for i := m.Nav.Offset; i < min(count, m.Nav.Offset+3); i++ {
		d := m.House.Catalog.LitterAt(i)
		row := y + 48 + (i-m.Nav.Offset)*79
		v.box(x, row, width, 68, 16, 0xf4f5ff, .91, false)
		v.mark(x+31, row+34, "cat", litterInk)
		v.aligned(x+64, row+22, 20, ink, width-254, true, d.Name, true)
		v.aligned(x+64, row+47, 16, secondary, width-254, false, d.Area, true)
		state, tone := litterState(d)
		v.aligned(x+width-123, row+34, 19, tone, 141, true, state, false)
		v.text(x+width-25, row+34, 22, litterInk, 30, true, ">")
		v.hit(x, row, width, 68, "appliance/"+d.ID)
	}
	if m.Nav.Offset > 0 {
		v.cameraKey(x, r.Max.Y-80, 116, "Previous", "Previous", false)
	}
	if m.Nav.Offset+3 < count {
		v.cameraKey(r.Max.X-142, r.Max.Y-80, 116, "Next", "Next", false)
	}
}

// A stylized enclosure and drawer use the existing rounded raster primitives.
func (v canvas) litterShape(x, y, size int) {
	v.box(x-size/2-8, y+size/2-9, size+16, 18, 9, 0x7986bd, .24, false)
	v.box(x-size*3/8, y+size/4, size*3/4, size/3, size/9, 0x8a91bf, 1, false)
	v.box(x-size/2, y-size/2, size, size, size*46/100, 0xadb8e1, 1, false)
	v.box(x-size*43/100, y-size*44/100, size*86/100, size*86/100, size*39/100, 0xe5eaff, 1, false)
	v.box(x-size*35/100, y-size*36/100, size*70/100, size*70/100, size*32/100, 0x373f69, 1, false)
	v.box(x-size*28/100, y+size/8, size*56/100, size/8, size/15, 0x5c658b, 1, false)
	v.box(x-size/4, y+size*39/100, size/2, size/11, size/25, 0xc3c9e8, 1, false)
}

func litterState(d house.LitterObservation) (string, int) {
	state, tone := fallback(d.State, "Unknown"), litterInk
	switch {
	case d.Offline:
		state, tone = "Unavailable", secondary
	case d.State == "Ready":
		tone = 0x26735d
	case d.State == "Fault":
		tone = 0x923c46
	}
	return state, tone
}

func (v *View) litterHero(r image.Rectangle, d house.LitterObservation) {
	x, y, width := r.Min.X+300, r.Min.Y+47, r.Dx()-326
	v.aligned(x, y, 33, ink, width, true, d.Name, true)
	if d.Area != "" {
		v.aligned(x, y+43, 20, secondary, width, false, d.Area, true)
	}
	state, tone := litterState(d)
	v.box(x, y+93, width, 152, 21, 0xf4f6ff, .88, false)
	caption := "Operating state"
	if d.Since != "" {
		caption += "   /   since " + d.Since
	}
	v.aligned(x+21, y+122, 18, secondary, width-42, false, caption, true)
	v.aligned(x+21, y+171, 37, tone, width-42, true, state, true)
	freshness := "No current observation"
	if d.State != "" && !d.Offline {
		freshness = choose(d.Cycle != "", "Cycle  /  "+d.Cycle, "Connected  /  Fixture observation")
	}
	if a := d.Details; a != nil {
		freshness = choose(a.Stale, "Stale   /   ", "") + "Last seen   " + fallback(a.Seen, "Unavailable")
		v.aligned(x, y+322, 18, litterInk, width, false, "Last weight   "+fallback(a.LastWeight, "--"), true)
	}
	v.aligned(x, y+282, 19, secondary, width, false, freshness, true)
}

func (v *View) litterGauge(r image.Rectangle, title, icon string, tone int, value house.LitterMetric) {
	x, y, width := r.Min.X+26, r.Min.Y+38, r.Dx()-52
	v.mark(x+19, y, icon, tone)
	v.aligned(x+49, y, 22, ink, width-49, true, title, true)
	label := fallback(value.Status, "Unavailable")
	if value.Numeric {
		label = strconv.Itoa(value.Percent) + "%"
		v.box(x, y+104, width, 13, 6, 0xc0c9ec, 1, false)
		if bar := width * value.Percent / 100; bar > 0 {
			v.box(x, y+104, bar, 13, min(6, bar/2), tone, 1, false)
		}
	}
	v.aligned(x, y+57, choose(value.Numeric, 43, 30), choose(label == "Unavailable", secondary, tone), width, true, label, true)
}

func (v *View) litterMaintenance(r image.Rectangle, d house.LitterObservation) {
	x, y, width := r.Min.X+26, r.Min.Y+38, r.Dx()-52
	v.aligned(x, y, 24, ink, width, true, "Status & maintenance", true)
	if a := d.Details; a != nil {
		v.aligned(x, y+117, 19, litterInk, width, true, "Hopper   /   "+fallback(a.Hopper, "Unavailable")+choose(a.Update, "     Firmware available", ""), true)
	}
	line := 1
	for _, message := range [...]string{
		d.Warning,
		choose(d.State == "Fault" && d.Warning == "", "Appliance reports a fault", ""),
		choose(d.Drawer.Status == "Near capacity" || d.Drawer.Status == "Full", "Waste drawer needs attention", ""),
		choose(d.Level.Status == "Low", "Litter level is low", ""),
	} {
		if message != "" {
			v.mark(x+16, y+line*40, "bell", 0x8d512f)
			v.aligned(x+47, y+line*40, 18, 0x774124, width-47, true, message, true)
			line++
		}
	}
	if line == 1 {
		label := "No maintenance status reported"
		if d.Details != nil {
			label = "No active warnings reported"
		}
		if d.ID == "" || d.Offline {
			label = "Maintenance status unavailable"
		}
		v.aligned(x, y+55, 19, secondary, width, false, label, true)
	}
}

func (m *Model) ObserveMaintenance(now time.Time) {
	c := m.House.Catalog
	if c == nil || c.Status != "Connected" {
		return
	}
	n, ok := c.LitterCount()
	id, body := "", ""
	if ok {
		for i := range n {
			d := c.LitterAt(i)
			if d.Offline || d.Details != nil && d.Details.Stale {
				return
			}
			if d.Warning != "" {
				id += d.ID + d.Warning
				body += d.Name + " - " + d.Warning + "  "
			}
		}
	}
	m.syncEvent(now, "Litter-Robot", id, "Litter-Robot maintenance", body, banner)
}
