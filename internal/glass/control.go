package glass

import (
	"fmt"
	"github.com/ygelfand/LANovo/internal/house"
)

type Command struct {
	Request house.Request
	Result  house.Result
	Wait    int
}

func (m *Model) Advance(actions house.Actions) {
	h := &m.House
	q := h.Request
	if q.ID == "" {
		return
	}
	d, ok := h.Catalog.Find(q.ID)
	if !ok || h.Catalog.Epoch != q.Epoch || !d.Writable || d.Offline {
		h.Result = house.Denied
		return
	}
	switch h.Result {
	case house.Pending:
		if m.Page != "house" || m.Nav.Result != "" || m.Phase != "" || m.Line.busy() || m.alerting() || m.Nav.route() != "device/"+q.ID {
			h.Result = house.Denied
			return
		}
		if !actions.Authorize(q) {
			h.Result = house.Denied
			return
		}
		h.Result = actions.Submit(q)
	case house.Accepted:
		h.Wait++
		if d.Revision > q.Revision && d.Controls[q.Op].Current == q.Value {
			h.Result = house.Confirmed
		} else if h.Wait >= 5 {
			h.Result = house.Unknown
		}
	}
}
func (h Household) busy() bool { return h.Result == house.Pending || h.Result == house.Accepted }
func (h Household) choices(d house.Device) []homeCard {
	var out []homeCard
	if d.Offline {
		return []homeCard{{"Unavailable", "Device offline", "", "cloud"}}
	}
	if !d.Writable {
		return []homeCard{{choose(h.Request.ID == d.ID && h.Result == house.Denied, "Access denied", "Read only"), "Control unavailable", "", "lens"}}
	}
	if h.Request.ID == d.ID && h.Result != "" {
		q := h.Request
		a := ""
		if h.Result == house.Requested {
			a = "submit"
		}
		out = append(out, homeCard{choose(a == "submit", "Tap to confirm", string(h.Result)), fmt.Sprintf("%s  /  %s", q.Op, d.Controls[q.Op].Label(q.Value)), a, "bell"})
	}
	for i, c := range d.Controls {
		if !c.Enabled {
			continue
		}
		for _, delta := range []int{-c.Step, c.Step} {
			q := house.Request{ID: d.ID, Epoch: h.Catalog.Epoch, Revision: d.Revision, Op: house.Operation(i), Value: c.Current + delta}
			if !d.Allows(q) {
				continue
			}
			a := fmt.Sprintf("set/%d/%d", i, q.Value)
			if h.busy() || h.Result == house.Unknown && h.Request.ID == d.ID {
				a = ""
			}
			out = append(out, homeCard{q.Op.String() + "  /  " + c.Label(c.Current), "Set to " + c.Label(q.Value), a, deviceIcon(d)})
		}
	}
	return out
}
