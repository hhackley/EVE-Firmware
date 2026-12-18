package house

import "strconv"

type Operation uint8

const (
	Power Operation = iota
	Brightness
	Kelvin
	Color
	Target
	HVAC
	Speed
	Humidity
	operations
)

type Capability struct {
	Enabled                 bool
	Min, Max, Step, Current int
	Options                 [6]string
	Unit                    string
}
type Controls [operations]Capability

func (c Capability) Label(v int) string {
	if c.Options[0] != "" && v >= 0 && v < len(c.Options) {
		return c.Options[v]
	}
	if c.Unit == " C" || c.Unit == " F" {
		return strconv.FormatFloat(float64(v)/10, 'f', -1, 64) + c.Unit
	}
	return strconv.Itoa(v) + c.Unit
}
func (o Operation) String() string {
	if o >= operations {
		return "Unsupported"
	}
	return [...]string{"Power", "Brightness", "White tone", "Color", "Target", "HVAC", "Fan mode", "Humidity"}[o]
}

type Request struct {
	ID              string
	Epoch, Revision uint64
	Op              Operation
	Value           int
}

func (d Device) Allows(q Request) bool {
	if !d.Writable || d.Offline || d.ID != q.ID || q.Revision != d.Revision || q.Op >= operations {
		return false
	}
	c := d.Controls[q.Op]
	v := q.Value
	if !c.Enabled || c.Step <= 0 || v < c.Min || v > c.Max || (v-c.Min)%c.Step != 0 || c.Current == v {
		return false
	}
	if c.Options[0] != "" && (v < 0 || v >= len(c.Options) || c.Options[v] == "") {
		return false
	}
	switch q.Op {
	case Power:
		return (v == 0 || v == 1) && (d.Kind == "light" || d.Kind == "switch" || d.Kind == "fan" || d.Kind == "humidifier")
	case Brightness:
		return d.Kind == "light" && v >= 1 && v <= 100
	case Color:
		return d.Kind == "light" && c.Options[0] != ""
	case Kelvin:
		return d.Kind == "light" && v > 0
	case Target:
		return d.Kind == "climate"
	case HVAC:
		return d.Kind == "climate" && c.Options[0] != ""
	case Speed:
		return (d.Kind == "fan" || d.Kind == "climate") && c.Options[0] != ""
	case Humidity:
		return d.Kind == "humidifier" && v >= 0 && v <= 100
	}
	return false
}

type Result string

const (
	Requested Result = "Requested"
	Pending   Result = "Pending"
	Accepted  Result = "Accepted"
	Confirmed Result = "Confirmed"
	Denied    Result = "Access denied"
	Failed    Result = "Failed"
	Unknown   Result = "Uncertain"
)

type Actions interface {
	Authorize(Request) bool
	Submit(Request) Result
}

func (l *Lab) valid(q Request) bool {
	var c Catalog
	l.project(&c)
	d, ok := c.Find(q.ID)
	return ok && q.Epoch == l.Epoch && d.Allows(q)
}
func (l *Lab) Authorize(q Request) bool { l.mu.Lock(); defer l.mu.Unlock(); return l.valid(q) }
func (l *Lab) Submit(q Request) Result {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.valid(q) {
		return Denied
	}
	if l.reserved == nil {
		l.reserved = make(map[string]Request)
	}
	if prior, ok := l.reserved[q.ID]; ok && prior.Revision == q.Revision {
		return Unknown
	}
	l.reserved[q.ID] = q
	switch l.Outcome {
	case Failed, Denied:
		delete(l.reserved, q.ID)
		return l.Outcome
	case Unknown:
		return l.Outcome
	}
	return Accepted
}

// Simulate a later independent subscription update. Never called by Submit.
func (l *Lab) Observe(q Request) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if q != l.reserved[q.ID] || !l.valid(q) || l.Outcome == Unknown {
		return
	}
	for i := range l.Rows {
		r := &l.Rows[i]
		if r.Entity.ID != q.ID || !l.includes(r) {
			continue
		}
		d := &r.Device
		d.Controls[q.Op].Current = q.Value
		d.Revision++
		d.Uses++
		if d.Controls[Power].Enabled {
			d.Reading = d.Controls[Power].Label(d.Controls[Power].Current)
			if r.Entity.Domain() == "light" && d.Controls[Power].Current == 1 && d.Controls[Brightness].Enabled {
				d.Reading += "  /  " + d.Controls[Brightness].Label(d.Controls[Brightness].Current)
			}
		}
		delete(l.reserved, q.ID)
		l.publishDevice(q.ID, *d)
		return
	}
}
func fixtureControls(l *Lab) {
	choice := func(n int, names ...string) Capability {
		c := Capability{Enabled: true, Max: len(names) - 1, Step: 1, Current: n}
		copy(c.Options[:], names)
		return c
	}
	number := func(min, max, step, n int, u string) Capability {
		return Capability{true, min, max, step, n, [6]string{}, u}
	}
	for _, i := range []int{0, 1, 2, 3, 8} {
		l.Rows[i].Device.Writable = true
	}
	for _, i := range []int{0, 2, 3, 8} {
		l.Rows[i].Device.Controls[Power] = choice(0, "Off", "On")
	}
	a := &l.Rows[0].Device.Controls
	a[Power].Current = 1
	a[Brightness] = number(5, 100, 5, 60, "%")
	a[Kelvin] = number(2200, 6200, 200, 3200, " K")
	a[Color] = choice(0, "Amber", "Rose", "Blue")
	b := &l.Rows[1].Device.Controls
	b[Target] = number(16, 28, 1, 22, " C")
	b[HVAC] = choice(1, "Off", "Heat", "Cool")
	b[Speed] = choice(0, "Auto", "Low", "High")
	l.Rows[3].Device.Controls[Power].Current = 1
	l.Rows[3].Device.Controls[Speed] = choice(0, "Low", "High")
	l.Rows[8].Device.Controls[Humidity] = number(35, 65, 5, 45, "%")
}
