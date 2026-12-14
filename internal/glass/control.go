package glass

import (
	"github.com/ygelfand/LANovo/internal/house"
)

type Command struct {
	Request house.Request
	Result  house.Result
	Wait    int
	Control house.Capability
}

func (c Command) applicable(catalog *house.Catalog, d house.Device) bool {
	q := c.Request
	if catalog == nil || catalog.Epoch != q.Epoch || d.ID != q.ID ||
		!d.Writable || d.Offline || q.Op >= house.Operation(len(d.Controls)) {
		return false
	}
	spec := d.Controls[q.Op]
	spec.Current = 0
	return spec.Enabled && spec == c.Control
}

func (m *Model) Advance(actions house.Actions) {
	h := &m.House
	q := h.Request
	if q.ID == "" {
		return
	}
	d, ok := h.Catalog.Find(q.ID)
	if !ok || h.Catalog.Epoch != q.Epoch {
		h.Command = Command{}
		return
	}
	if !h.Command.applicable(h.Catalog, d) {
		h.Command = Command{}
		return
	}
	current := d.Controls[q.Op]
	switch h.Result {
	case house.Requested:
		if !d.Allows(q) {
			h.Command = Command{}
		}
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
		if d.Revision > q.Revision && current.Current == q.Value {
			h.Result = house.Confirmed
		} else if h.Wait >= 5 {
			h.Result = house.Unknown
		}
	}
}
func (h Household) canDraft(id string) bool {
	return !h.busy() && !(h.Result == house.Unknown && h.Request.ID == id)
}

func (h Household) busy() bool { return h.Result == house.Pending || h.Result == house.Accepted }
