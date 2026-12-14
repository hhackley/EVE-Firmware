package glass

import (
	"bytes"
	"slices"
	"testing"

	"github.com/ygelfand/LANovo/internal/house"
	ha "github.com/ygelfand/libcountertop/pkg/homeassistant"
)

func openLitter(c *house.Catalog, portrait bool) Model {
	m := Model{Portrait: portrait, Reduced: true}
	m.ObserveHouse(c, false)
	m.Apply("Apps")
	m.Apply("litter")
	return m
}

func TestLitterRestrictedPixelsAndTouch(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		l := house.LitterFixture()
		l.Rows = l.Rows[:3]
		base := Render(openLitter(l.Discover(), portrait), instant)
		extra := house.LitterFixture()
		extra.Rows = append(extra.Rows, house.Entry{
			Entity: ha.Entity{ID: "sensor.cat_weight", Name: "Protected cat name", Area: "Protected location", AreaID: "private"},
			Device: house.Device{Reading: "4 kg"},
		})
		hidden := Render(openLitter(extra.Discover(), portrait), instant)
		if !bytes.Equal(base.Pix, hidden.Pix) || !slices.Equal(base.targets, hidden.targets) {
			t.Fatalf("private catalog altered frame or geometry at portrait=%v", portrait)
		}
		for _, action := range hidden.targets {
			if !action.Rectangle.In(hidden.Rect) || action.Dx() < 60 || action.Dy() < 60 {
				t.Fatalf("invalid target %v", action)
			}
		}
	}
}

func TestLitterSelectionAndWithdrawal(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		l := house.LitterFixture()
		l.Rows[3].Visible = true
		m := openLitter(l.Discover(), portrait)
		var v View
		v.Draw(m, instant)
		row := litterGeometry(portrait).hero.Min
		action := v.Tap(row.X+45, row.Y+28+48+79+30)
		if action != "appliance/sensor.second_appliance" || m.Apply(action) != "" || m.Nav.route() != action {
			t.Fatalf("selection failed at portrait=%v", portrait)
		}
		v.Draw(m, instant)
		published := append([]byte(nil), v.Pix...)
		l.Change(func(l *house.Lab) { l.Rows[3].Visible = false })
		m.ObserveHouse(l.Discover(), true)
		m.Apply(action)
		v.Draw(m, instant)
		if !m.House.Restricted || m.Nav.route() != "" || bytes.Equal(published, v.Pix) {
			t.Fatal("obsolete selection or frame survived withdrawal")
		}
		for _, target := range v.targets {
			if target.action != "Back" && target.action != "Home" && target.action != "Apps" {
				t.Fatalf("unexpected restricted target %q", target.action)
			}
		}
		for _, a := range []string{"Resolve", "Run Cycle", "submit", "set/0/1"} {
			if m.Apply(a) != "" {
				t.Fatal("unexpected appliance effect")
			}
		}
		m.Apply("Back")
		m.Apply("litter")
		if m.House.Restricted || m.Nav.route() != "" {
			t.Fatal("restriction or selection survived re-entry")
		}
	}
}

func TestLitterObservedUpdatesAndReducedMotion(t *testing.T) {
	l := house.LitterFixture()
	m := openLitter(l.Discover(), false)
	var v View
	v.Draw(m, instant)
	ready := append([]byte(nil), v.Pix...)
	l.Change(func(l *house.Lab) {
		l.Rows[0].Device.Reading = "Fault"
		l.Rows[1].Device.Reading = "Near capacity"
	})
	m.ObserveHouse(l.Discover(), false)
	v.Draw(m, instant)
	if bytes.Equal(ready, v.Pix) || m.FrameActive() {
		t.Fatal("observations failed to draw or requested animation")
	}
	observed := append([]byte(nil), v.Pix...)
	m.Reduced = false
	v.Draw(m, instant)
	if !bytes.Equal(observed, v.Pix) {
		t.Fatal("static appliance frame changed with motion setting")
	}
	l.Change(func(l *house.Lab) { l.Status = "Disconnected" })
	m.ObserveHouse(l.Discover(), false)
	v.Draw(m, instant)
	if bytes.Equal(observed, v.Pix) {
		t.Fatal("disconnection did not invalidate frame")
	}
	l.Change(func(l *house.Lab) { l.Status = "Connected"; l.Rows[0].Device.Offline = true })
	m.ObserveHouse(l.Discover(), false)
	if m.House.Request.ID != "" || m.House.Catalog.LitterAt(0).State != "" {
		t.Fatal("reconnect retained stale data or an appliance request")
	}
}
