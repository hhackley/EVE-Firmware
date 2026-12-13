// Package house projects explicitly permitted shared-display data. GUI consumers
// see immutable snapshots. No terminal client or service registry is used here.
package house

import (
	ha "github.com/ygelfand/libcountertop/pkg/homeassistant"
	"github.com/ygelfand/libcountertop/pkg/homeassistant/homecontrol"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
	"strings"
	"sync"
)

const Limit = 32

type Device struct {
	Controls                      Controls
	ID, Name, Area, Kind, Reading string
	Offline, Writable             bool
	Revision                      uint64
	Uses                          int
}
type Panel struct{ Name, ID string }
type Catalog struct {
	Panels        [8]Panel
	Status, Title string
	Epoch         uint64
	Devices       [Limit]Device
	Count         int
}

func (c *Catalog) Find(id string) (Device, bool) {
	for i := range c.Count {
		if c.Devices[i].ID == id {
			return c.Devices[i], true
		}
	}
	return Device{}, false
}

type Discovery interface {
	Discover() *Catalog
	Subscribe(func(*Catalog)) func()
	Refresh()
}
type Entry struct {
	Entity  ha.Entity
	Device  Device
	Visible bool
}
type Lab struct {
	Panels     [8]Panel
	reserved   map[string]Request
	Outcome    Result
	mu         sync.Mutex
	Rows       []Entry
	Pick       schema.HomePick
	Status     string
	Epoch      uint64
	listener   func(*Catalog)
	last       *Catalog
	generation uint64
}

func (l *Lab) snapshot() *Catalog {
	c := new(Catalog)
	l.project(c)
	return c
}

// project fills a fresh zeroed catalog under the lab lock.
func (l *Lab) project(c *Catalog) {
	c.Panels, c.Status, c.Title, c.Epoch = l.Panels, l.Status, "Household", l.Epoch
	if c.Status != "Connected" {
		return
	}
	for i := range l.Rows {
		r := &l.Rows[i]
		e := r.Entity
		if !r.Visible || !homecontrol.Includes(l.Pick, e) {
			continue
		}
		switch e.Domain() {
		case "light", "switch", "climate", "sensor", "binary_sensor", "fan", "humidifier":
		default:
			continue
		}
		if _, ok := c.Find(e.ID); ok || c.Count == Limit {
			continue
		}
		d := r.Device
		d.ID, d.Name, d.Area, d.Kind = e.ID, e.Name, e.Area, e.Domain()
		c.Devices[c.Count] = d
		c.Count++
	}
}
func (l *Lab) Discover() *Catalog { l.mu.Lock(); defer l.mu.Unlock(); return l.snapshot() }

// Single display subscription. Cancellation fences subsequent deliveries.
func (l *Lab) Subscribe(fn func(*Catalog)) func() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.generation++
	g := l.generation
	l.listener = fn
	l.publish()
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		if g == l.generation {
			l.listener = nil
			l.last = nil
		}
	}
}

// Callback only publishes an immutable value, never re-enters the source.
func (l *Lab) publish() {
	if l.listener != nil {
		l.last = l.snapshot()
		l.listener(l.last)
	}
}
func (l *Lab) Refresh() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.listener == nil {
		return
	}
	// Change always advances the authorization epoch. Only a refresh
	// with an identical projection, including epoch, can be suppressed.
	var next Catalog
	l.project(&next)
	if l.last != nil && next == *l.last {
		return
	}
	l.last = new(Catalog)
	*l.last = next
	l.listener(l.last)
}
func (l *Lab) Change(fn func(*Lab)) { l.mu.Lock(); defer l.mu.Unlock(); fn(l); l.Epoch++; l.publish() }
func Fixture() *Lab {
	l := &Lab{Status: "Connected", Epoch: 1, Pick: schema.HomePick{All: true}}
	add := func(id, name, area, value string) {
		l.Rows = append(l.Rows, Entry{ha.Entity{ID: id, Name: name, Area: area, AreaID: strings.ToLower(area)}, Device{Reading: value, Revision: 1}, true})
	}
	add("light.desk", "Desk lamp", "Studio", "On  /  60%")
	add("climate.hall", "Thermostat", "Hall", "21 C  /  Heating")
	add("switch.plug", "Reading nook", "Studio", "Off")
	add("fan.loft", "Ceiling fan", "Loft", "On")
	add("sensor.air", "Air quality", "Studio", "32 AQI")
	add("binary_sensor.window", "Window", "Loft", "Closed")
	add("sensor.cell", "Battery", "Hall", "82%")
	add("sensor.power", "Power", "Studio", "420 W")
	add("humidifier.loft", "Humidifier", "Loft", "Off")
	add("light.hall", "Hall light", "Hall", "Unavailable")
	l.Rows[9].Device.Offline = true
	l.Rows[0].Device.Uses = 4
	add("binary_sensor.private", "Occupancy", "Studio", "Occupied")
	l.Rows[10].Visible = false
	add("sensor.temp", "Temperature", "Studio", "21 C")
	add("sensor.humidity", "Humidity", "Loft", "48%")
	add("binary_sensor.motion", "Motion", "Hall", "Clear")
	add("binary_sensor.door", "Door", "Hall", "Closed")
	add("sensor.washer", "Laundry", "Loft", "Cycle complete")
	l.Panels = [8]Panel{{"Energy", "sensor.power"}, {"Laundry", "sensor.washer"}, {"Maintenance", ""}, {"Litter-Robot", ""}, {"Doorbell", ""}, {"Air quality", "sensor.air"}}
	fixtureControls(l)
	return l
}
