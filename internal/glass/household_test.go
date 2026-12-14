package glass

import (
	"github.com/ygelfand/LANovo/internal/house"
	"testing"
)

func TestHouseBoard(t *testing.T) {
	l := house.Fixture()
	var m Model
	stop := l.Subscribe(func(c *house.Catalog) { m.House.Catalog = c })
	m.Management.Config.Room = "Studio"
	m.House.Favorites[0] = "light.desk"
	for _, a := range []string{"Apps", "house", "Rooms", "area/studio"} {
		m.Apply(a)
	}
	check := func(n int) {
		t.Helper()
		_, cards := m.cards()
		if len(cards) != n {
			t.Fatal(m.Nav, cards)
		}
	}
	check(5)
	m.Apply("Back")
	check(3)
	m.Apply("Back")
	m.Apply("Favorites")
	check(1)
	l.Change(func(l *house.Lab) { l.Pick.All = false; l.Pick.Areas = []string{"studio"}; l.Rows[0].Visible = false })
	check(0)
	if m.House.Catalog.Count != 4 {
		t.Fatal("filter")
	}
	for _, s := range []string{"Loading", "Disconnected", "Connected"} {
		l.Change(func(l *house.Lab) { l.Status = s })
		if s != "Connected" && m.House.Catalog.Count != 0 {
			t.Fatal("stale")
		}
	}
	stop()
	c := m.House.Catalog
	l.Refresh()
	if c != m.House.Catalog {
		t.Fatal("leak")
	}
}
func TestHouseActions(t *testing.T) {
	for _, out := range []house.Result{house.Confirmed, house.Unknown, house.Failed, house.Denied} {
		l := house.Fixture()
		l.Outcome = out
		var m Model
		m.House.Catalog = l.Discover()
		for _, a := range []string{"Apps", "house", "Lighting", "device/light.desk", "set/1/65", "submit", "submit"} {
			m.Apply(a)
		}
		h := &m.House
		if h.Result != house.Pending {
			t.Fatal(h.Command)
		}
		if out == house.Denied {
			l.Change(func(l *house.Lab) { l.Rows[0].Visible = false })
		}
		m.Advance(l)
		if out == house.Confirmed {
			if h.Result != house.Accepted || l.Submit(h.Request) != house.Unknown {
				t.Fatal(h.Command)
			}
			l.Observe(h.Request)
			h.Catalog = l.Discover()
			m.Advance(l)
		}
		if h.Result != out {
			t.Fatal(out, h.Command)
		}
	}
}
func TestHouseCapabilities(t *testing.T) {
	l := house.Fixture()
	for _, tc := range []struct {
		i  int
		op house.Operation
		v  int
		ok bool
	}{{0, house.Power, 0, true}, {0, house.Kelvin, 3400, true}, {0, house.Color, 1, true}, {1, house.HVAC, 2, true}, {1, house.Target, 29, false}, {1, house.Target, 23, true}, {2, house.Power, 1, true}, {3, house.Speed, 1, true}, {8, house.Humidity, 50, true}, {1, house.HVAC, 4, false}, {4, house.Power, 1, false}, {0, house.Brightness, 101, false}, {0, 99, 0, false}} {
		d := l.Rows[tc.i]
		q := house.Request{ID: d.Entity.ID, Epoch: 1, Revision: 1, Op: tc.op, Value: tc.v}
		if l.Authorize(q) != tc.ok {
			t.Fatal(tc)
		}
		q.Revision = 0
		if l.Authorize(q) {
			t.Fatal("stale")
		}
	}
}
func TestHouseSafety(t *testing.T) {
	l := house.Fixture()
	var m Model
	m.House.Catalog = l.Discover()
	for _, a := range []string{"Apps", "lights", "device/light.desk", "set/0/0", "submit"} {
		m.Apply(a)
	}
	m.Advance(l)
	for range 5 {
		m.Advance(l)
	}
	if m.House.Result != house.Unknown {
		t.Fatal("unobserved success")
	}
	l.Change(func(l *house.Lab) { l.Status = "Disconnected" })
	if l.Authorize(m.House.Request) {
		t.Fatal("offline")
	}
	l.Change(func(l *house.Lab) { l.Status = "Connected" })
	if l.Authorize(m.House.Request) {
		t.Fatal("epoch")
	}
	for _, id := range []string{"lock.test", "cover.garage", "alarm_control_panel.test", "script.test"} {
		l.Rows[0].Entity.ID = id
		if _, ok := l.Discover().Find(id); ok {
			t.Fatal(id)
		}
	}
	m.Observe(Line{State: "ringing"})
	m.Observe(Line{})
	m.Apply("Done")
	if m.Nav.route() != "device/light.desk" {
		t.Fatal(m.Nav)
	}
}
