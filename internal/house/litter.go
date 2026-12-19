package house

import (
	"strconv"
	"strings"

	ha "github.com/ygelfand/libcountertop/pkg/homeassistant"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

// litterBinding associates synthetic sensor aliases explicitly. It is owned
// by the fixture and unavailable to native discovery or generic actions.
type litterBinding struct{ device, drawer, level string }

// A one-based index refers only to an already projected sensor. Zero
// indicates a missing or withdrawn row and stores no hidden alias.
type litterRow struct{ device, drawer, level uint8 }

func (c *Catalog) LitterSynthetic() bool { return c != nil && c.litterSource }

func (c *Catalog) litterIndex(id string) uint8 {
	if id != "" {
		for i, d := range c.Devices[:c.Count] {
			if d.ID == id && d.Kind == "sensor" {
				return uint8(i + 1)
			}
		}
	}
	return 0
}

type LitterMetric struct {
	Status  string
	Percent int
	Numeric bool
}

type LitterObservation struct {
	Details               *RobotDetails
	Cycle, Warning, Since string
	Start, Stop           bool
	Revision              uint64
	ID, Name, Area        string
	State                 string
	Offline               bool
	Drawer, Level         LitterMetric
}

func (c *Catalog) LitterCount() (int, bool) {
	if c == nil || c.Status != "Connected" || (!c.litterSource && c.RobotCount == 0) {
		return 0, false
	}
	if c.RobotCount > 0 {
		return c.RobotCount, true
	}
	return int(c.litterCount), true
}

func (c *Catalog) LitterAt(i int) LitterObservation {
	if n, _ := c.LitterCount(); i < 0 || i >= n {
		return LitterObservation{}
	}
	if c.RobotCount > 0 {
		return c.Robots[i]
	}
	b := c.litter[i]
	d := &c.Devices[b.device-1]
	o := LitterObservation{ID: d.ID, Name: d.Name, Area: d.Area, Offline: d.Offline}
	if o.Offline {
		return o
	}
	switch d.Reading {
	case "Ready", "Cleaning", "Waiting", "Paused", "Fault":
		o.State = d.Reading
	}
	o.Drawer = c.litterMetric(b.drawer, "Near capacity", "Full")
	o.Level = c.litterMetric(b.level, "Low", "Adequate")
	return o
}

func (c *Catalog) litterMetric(index uint8, warning, other string) LitterMetric {
	if index == 0 {
		return LitterMetric{}
	}
	d := &c.Devices[index-1]
	if d.Offline {
		return LitterMetric{}
	}
	if d.Reading == warning || d.Reading == other {
		return LitterMetric{Status: d.Reading}
	}
	if digits, ok := strings.CutSuffix(d.Reading, "%"); ok {
		value, err := strconv.Atoi(digits)
		if err == nil && value >= 0 && value <= 100 && digits == strconv.Itoa(value) {
			return LitterMetric{Percent: value, Numeric: true}
		}
	}
	return LitterMetric{}
}

// LitterFixture is for the offline renderer and host tests. The tagged GUI
// continues to receive the ordinary P2.5 catalog with no appliance bindings.
func LitterFixture() *Lab {
	l := &Lab{Status: "Connected", Epoch: 1, Pick: schema.HomePick{All: true}}
	l.litter[0] = litterBinding{"sensor.appliance", "sensor.drawer", "sensor.litter_level"}
	l.litter[1] = litterBinding{"sensor.second_appliance", "", ""}
	l.Rows = []Entry{
		{ha.Entity{ID: "sensor.appliance", Name: "Litter-Robot", Area: "Utility Room", AreaID: "utility"}, Device{Reading: "Ready", Revision: 1}, true},
		{ha.Entity{ID: "sensor.drawer"}, Device{Reading: "38%", Revision: 1}, true},
		{ha.Entity{ID: "sensor.litter_level"}, Device{Reading: "72%", Revision: 1}, true},
		{ha.Entity{ID: "sensor.second_appliance", Name: "Second appliance", Area: "Mudroom", AreaID: "mudroom"}, Device{Reading: "Waiting", Revision: 1}, false},
	}
	return l
}

type PetDay struct{ Date, Weight, Visits string }
type Pet struct {
	ID, Name, Weight, Unit, Visits         string
	Breed, LastSeen, LastRoom, Observation string
	Reference                              bool
	History                                []PetDay
}
type PetList struct{ Rows []Pet }
type Setting struct {
	ID, Name, Current string
	Options           []string
	Revision          uint64
}
type RobotDetails struct {
	Seen, From, Until, Hopper, LastWeight string
	Update, Stale                         bool
	Settings                              []Setting
}
