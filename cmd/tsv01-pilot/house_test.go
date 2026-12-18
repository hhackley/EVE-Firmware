//go:build linux && tsv01_pilot && payload && eve_native && !eve_glass_primary

package main

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/house"
)

func TestHouseholdDisplay(t *testing.T) {
	n := projection()
	p := new(page)
	now := time.Now()
	d := house.Device{ID: "fixture", Kind: "light", Name: "Counter", Writable: true, Revision: 1, Reading: "Off", Area: "Kitchen", AreaID: "1"}
	d.Controls[house.Power] = house.Capability{Enabled: true, Max: 1, Step: 1, Options: [6]string{"Off", "On"}}
	n.home.view = observation{Status: "Connected", Weather: glass.Conditions{Temperature: "45 F", Title: "clear night"}, Devices: []house.Device{d}, Robots: []house.LitterObservation{{ID: "box", Name: "Robot", Cycle: "Idle", State: "Ready", Start: true, Warning: "Empty waste drawer"}}, Cameras: []cameraRow{{ID: "cam", Name: "Den", Area: "Den"}}}
	m := &p.model
	n.refresh(p, now)
	if m.Day.Weather.Temperature != "45 F" || m.House.Catalog.Count != 1 {
		t.Fatal("projection")
	}
	for _, portrait := range []bool{false, true} {
		m.Portrait = portrait
		for _, app := range []string{"house", "weather", "cameras", "litter", "Notifications"} {
			m.Apply("Apps")
			m.Apply(app)
			if m.Page != app || glass.PilotDraw(*m, now, nil, new(atomic.Bool), nil) == nil {
				t.Fatal(app, m.Page)
			}
		}
	}
	m.Apply("Apps")
	m.Apply("house")
	m.Apply("device/fixture")
	m.Apply("set/0/1")
	if m.House.Result != house.Requested {
		t.Fatal("power draft", m.House.Result)
	}
	m.Apply("submit")
	if m.House.Result != house.Pending {
		t.Fatal("submit")
	}
	n.home.submitted = m.House.Request
	n.home.result = make(chan house.Result, 1)
	n.home.result <- house.Accepted
	n.refresh(p, now)
	if m.House.Result != house.Accepted {
		t.Fatal("optimistic state")
	}
	d.Controls[house.Power].Current = 1
	d.Revision++
	next := n.home.view
	next.Devices = []house.Device{d}
	n.home.updates = make(chan observation, 1)
	n.home.updates <- next
	n.refresh(p, now)
	if m.House.Result != house.Confirmed {
		t.Fatal("confirmation")
	}
	n.home.update(m, now, false, true)
	if m.House.Catalog.Count != 0 || m.Viewer.List[0].ID != 0 {
		t.Fatal("stale data")
	}
}

func TestUnavailableAtlasIsClear(t *testing.T) {
	n := projection()
	n.settings.AllowMic = true
	p := new(page)
	now := time.Now()
	n.refresh(p, now)
	m := p.model
	for _, portrait := range []bool{false, true} {
		m.Portrait = portrait
		glass.PilotDraw(m, now, nil, new(atomic.Bool), nil)
		atlas := m.PilotOrbAtlas(now)
		if atlas == nil || m.Muted || m.Voice || m.Status() != "Voice unavailable" {
			t.Fatal("unexpected readiness")
		}
		muted := false
		for y := 778; y < 906; y++ {
			for x := 0; x < 128; x++ {
				if atlas.RGBAAt(x, y).A > 0 {
					muted = true
				}
				if atlas.RGBAAt(x+128, y).A > 0 {
					t.Fatal("overlay on unavailable voice")
				}
			}
		}
		if !muted {
			t.Fatal("missing privacy icon")
		}
	}
}
