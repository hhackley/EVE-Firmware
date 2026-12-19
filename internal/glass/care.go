package glass

import (
	"fmt"
	"strconv"
	"time"

	"github.com/ygelfand/LANovo/internal/house"
)

func (m *Model) careAction(d house.LitterObservation, a string) string {
	h := &m.House
	if m.Nav.route() == "Profiles" {
		if p := h.Catalog.Pets; p != nil {
			for i, row := range p.Rows {
				if a == "pet/"+row.ID {
					m.Nav.Offset = i
				}
			}
		}
		if pet := m.PetProfile(); pet.Reference && a == "Pet photo" {
			return "app/pet-photo/" + pet.ID
		}
		return ""
	}
	if d.Details == nil || robotPending(h.Message) {
		return ""
	}
	for _, c := range d.Details.Settings {
		for i, option := range c.Options {
			if option == c.Current {
				continue
			}
			if a == fmt.Sprintf("option/%s/%d", c.ID, i) {
				h.CycleID, h.CycleRevision, h.Choice, h.Desired, h.CycleAction = c.ID, c.Revision, i, option, "setting"
				h.Message = "Confirm"
				return ""
			}
			if a == "apply-option" && h.Message == "Confirm" && h.CycleID == c.ID && h.CycleRevision == c.Revision && h.Choice == i && h.Desired == option {
				h.Message = "Pending"
				return "setting"
			}
		}
	}
	h.Message = ""
	return ""
}

func (m Model) PetProfile() house.Pet {
	if m.Page == "litter" && m.Nav.route() == "Profiles" && m.House.Catalog != nil && m.House.Catalog.Pets != nil {
		rows := m.House.Catalog.Pets.Rows
		if len(rows) > 0 {
			return rows[min(m.Nav.Offset, len(rows)-1)]
		}
	}
	return house.Pet{}
}

func (v *View) carePanel(m Model, d house.LitterObservation) {
	w := v.Rect.Dx()
	p := m.Portrait
	if m.Nav.route() == "Profiles" {
		list := m.House.Catalog.Pets
		if list == nil || len(list.Rows) == 0 {
			v.text(w/2, 280, 24, ink, 580, true, "Pet profiles unavailable")
			return
		}
		index := min(m.Nav.Offset, len(list.Rows)-1)
		pet := list.Rows[index]
		x := 60
		width := (w - 120) / 4
		for i := index / 4 * 4; i < min(index/4*4+4, len(list.Rows)); i++ {
			row := list.Rows[i]
			v.cameraKey(x+i%4*width, 156, width-10, row.Name, "pet/"+row.ID, i == index)
		}
		if len(list.Rows) > 4 {
			next := (index/4 + 1) * 4
			if next >= len(list.Rows) {
				next = 0
			}
			v.cameraKey(w-340, 30, 144, "More pets", "pet/"+list.Rows[next].ID, false)
		}
		v.mark(88, 266, "cat", litterInk)
		v.aligned(126, 253, 29, ink, w-338, true, pet.Name+"   /   "+fallback(pet.Breed, "Last 7 days"), true)
		last := "No timestamped camera sighting"
		if stamp, err := time.Parse(time.RFC3339, pet.LastSeen); err == nil {
			last = "Last observed " + stamp.Format("Jan 2 15:04") + " / " + pet.LastRoom
		}
		v.aligned(126, 283, 18, secondary, w-340, false, last, true)
		v.aligned(126, 305, 16, secondary, w-340, false, pet.Observation, true)
		if pet.Reference {
			if m.HouseApps.Art != nil && m.HouseApps.Photo == pet.ID {
				v.box(w-180, 216, 106, 106, 16, white, .72, false)
				v.cover(w-172, 224, 90, m.HouseApps.Art)
			} else {
				label := "Reference photo"
				if m.HouseApps.Photo == pet.ID && m.HouseApps.Status != "" {
					label = "Retry photo"
				}
				v.cameraKey(w-214, 231, 154, label, "Pet photo", false)
			}
		}
		for i := range 2 {
			x, y, width := 60+i*(w-100)/2, 334, (w-140)/2
			if p {
				x, y, width = 60, 334+i*410, w-120
				if i == 1 {
					v.litterPlate(rect(36, 730, 728, 432))
				}
			}
			v.petChart(x, y, width, pet, i == 0)
		}
		return
	}
	if d.Details == nil || len(d.Details.Settings) == 0 {
		v.text(w/2, 282, 24, ink, 580, true, "No settings shared")
		return
	}
	v.aligned(64, 170, 26, ink, w-130, true, "Robot settings", true)
	h := m.House
	for i, c := range d.Details.Settings {
		x, y, width := 64, 201+i*choose(p, 120, 71), w-128
		v.box(x, y, width, choose(p, 112, 66), 18, 0xf5f6ff, .84, false)
		v.aligned(x+18, y+choose(p, 24, 33), 19, ink, 255, true, c.Name, true)
		v.aligned(x+280, y+choose(p, 24, 33), 18, secondary, choose(p, 320, 180), false, c.Current, true)
		if len(c.Options) == 0 {
			v.aligned(x+choose(p, 18, 480), y+choose(p, 78, 33), 17, secondary, 350, false, "Control unavailable", true)
			continue
		}
		start := choose(p, x+10, x+472)
		step := (w - 66 - start) / len(c.Options)
		for j, o := range c.Options {
			action := fmt.Sprintf("option/%s/%d", c.ID, j)
			if o == c.Current {
				action = ""
			}
			v.cameraKey(start+j*step, y+choose(p, 44, 2), step-8, o, action, o == c.Current)
		}
		if h.CycleID == c.ID && h.CycleRevision == c.Revision && h.Message == "Confirm" {
			v.targets = v.targets[:0]
			v.box(0, 0, w, v.Rect.Dy(), 0, ink, .35, false)
			cy := v.Rect.Dy() / 2
			v.box(w/2-340, cy-142, 680, 284, 34, 0xf6f7ff, 1, true)
			v.text(w/2, cy-75, 25, ink, 630, true, c.Name+"   /   "+h.Desired)
			v.text(w/2, cy-20, 18, secondary, 630, false, choose(c.ID == d.ID, "Applies to all days. Check the schedule in Whisker.", "Confirm this change on "+d.Name+"?"))
			v.cameraKey(w/2-279, cy+39, 259, "Cancel", "cancel-option", false)
			v.cameraKey(w/2+20, cy+39, 259, "Confirm", "apply-option", true)
			return
		}
	}
	v.text(w/2, choose(p, 1100, 715), 19, litterInk, w-100, true, fallback(h.Message, "Settings reflect Home Assistant readings"))
}

func (v *View) petChart(x, y, w int, p house.Pet, weight bool) {
	tone := choose(weight, litterInk, 0x167667)
	v.box(x, y, w, 374, 28, 0xf6f8ff, .91, false)
	v.aligned(x+24, y+37, 21, secondary, w-48, true, choose(weight, "Recorded weight", "Visits today"), true)
	label := fallback(p.Visits, "Unavailable")
	if weight {
		label = fallback(p.Weight, "Unavailable")
		if label != "Unavailable" {
			label += " " + p.Unit
		}
	}
	v.aligned(x+24, y+88, 38, tone, w-48, true, label, true)
	lo, hi, count := 1e6, 0., 0
	for _, d := range p.History {
		value, err := strconv.ParseFloat(choose(weight, d.Weight, d.Visits), 64)
		if err != nil {
			continue
		}
		count++
		lo = min(value, lo)
		hi = max(value, hi)
	}
	if count == 0 {
		v.text(x+w/2, y+212, 20, secondary, w-60, false, "No recorded samples")
		return
	}
	if !weight {
		lo = 0
	} else {
		lo -= .25
		hi += .25
	}
	if count == 1 {
		v.aligned(x+24, y+133, 17, secondary, w-48, false, "History starts with this reading", true)
	}
	v.line(x+20, y+310, x+w-20, y+310, 2, 0xd2d9ed)
	lastX, lastY := 0, 0
	for i, d := range p.History {
		cx := x + 20 + (2*i+1)*(w-40)/14
		v.text(cx, y+340, 16, secondary, 60, true, d.Date)
		raw := choose(weight, d.Weight, d.Visits)
		value, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			lastX = 0
			continue
		}
		cy := y + 302 - int(119*(value-lo)/max(.01, hi-lo))
		if weight {
			if lastX != 0 {
				v.line(lastX, lastY, cx, cy, 4, tone)
			}
			v.box(cx-6, cy-6, 12, 12, 6, tone, 1, false)
		} else {
			v.box(cx-14, cy, 28, y+310-cy, 4, tone, .84, false)
		}
		v.text(cx, cy-23, 16, tone, 65, true, raw)
		lastX, lastY = cx, cy
	}
}

// CheckRobot confirms only a later matching observation. A button press
// or sleep request alone cannot establish the resulting physical state.
func (m *Model) CheckRobot(expired bool) {
	h := &m.House
	if h.Message != "Awaiting HA" {
		return
	}
	if expired {
		h.Message = "Not verified"
	}
	count, _ := h.Catalog.LitterCount()
	for i := range count {
		d := h.Catalog.LitterAt(i)
		if h.CycleAction != "setting" && (d.Offline || d.Details != nil && d.Details.Stale) {
			continue
		}
		if h.CycleAction == "setting" && d.Details != nil {
			for _, c := range d.Details.Settings {
				if c.ID == h.CycleID && c.Revision > h.CycleRevision && c.Current == h.Desired {
					h.Message = "Confirmed"
				}
			}
		} else if d.ID == h.CycleID && d.Revision > h.CycleRevision && (h.CycleAction == "start" && d.Cycle == "Cleaning" || h.CycleAction == "stop" && d.State == "Off") {
			h.Message = "Confirmed"
		}
	}
}
