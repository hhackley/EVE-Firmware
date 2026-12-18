//go:build linux && tsv01_pilot && payload && eve_native && !eve_glass_primary

package main

import (
	"encoding/json"
	"image/png"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/house"
)

func TestKitchenCare(t *testing.T) {
	details := &house.RobotDetails{Seen: "Thu 19:12", From: "Thu 22:00", Until: "Fri 06:00", Hopper: "Ready", LastWeight: "10.4 lb", Settings: []house.Setting{
		{ID: "delay", Name: "Cycle delay (min)", Current: "unknown", Options: []string{"3", "7", "15", "25", "30"}, Revision: 3},
		{ID: "globe", Name: "Globe brightness", Current: "high", Options: []string{"low", "medium", "high"}},
		{ID: "light", Name: "Night light", Current: "on", Options: []string{"off", "on", "auto"}},
		{ID: "panel", Name: "Panel brightness", Current: "high", Options: []string{"low", "medium", "high"}},
		{ID: "lock", Name: "Panel lockout", Current: "off", Options: []string{"off", "on"}},
		{ID: "reset", Name: "Reset (may cycle)", Current: "Ready", Options: []string{"Globe clear - reset"}},
		{ID: "box", Name: "Sleep mode (all days)", Current: "See schedule", Options: []string{"off", "on"}},
	}}
	cat := &house.Catalog{RobotCount: 1, Status: "Connected", Pets: &house.PetList{}}
	cat.Robots[0] = house.LitterObservation{ID: "box", Name: "Litter-Robot 4", Area: "Utility room", State: "Ready", Cycle: "Docked", Start: true, Details: details, Drawer: house.LitterMetric{Numeric: true, Percent: 38}, Level: house.LitterMetric{Numeric: true, Percent: 74}}
	for _, name := range []string{"Maple", "Milo", "Pip", "Theo"} {
		pet := house.Pet{ID: name, Name: name, Weight: "10.4", Unit: "lb", Visits: "3"}
		for i, day := range []string{"Fri", "Sat", "Sun", "Mon", "Tue", "Wed", "Thu"} {
			pet.History = append(pet.History, house.PetDay{Date: day, Weight: []string{"10.2", "10.3", "10.1", "", "10.3", "10.3", "10.4"}[i], Visits: []string{"3", "2", "4", "2", "3", "4", "3"}[i]})
		}
		cat.Pets.Rows = append(cat.Pets.Rows, pet)
	}
	dir := os.Getenv("KITCHEN_PREVIEWS")
	for _, portrait := range []bool{false, true} {
		m := glass.Model{Portrait: portrait, Page: "litter", Prefs: glass.Preferences{Native: true}}
		m.ObserveHouse(cat, false)
		now := time.Now()
		snap := func(name string) *glass.View {
			v := glass.PilotDraw(m, now, nil, new(atomic.Bool), nil)
			if dir != "" {
				orientation := "landscape"
				if portrait {
					orientation = "portrait"
				}
				f, err := os.Create(dir + "/" + name + "-" + orientation + ".png")
				if err != nil {
					t.Fatal(err)
				}
				if err = png.Encode(f, v.RGBA); err != nil {
					t.Fatal(err)
				}
				f.Close()
			}
			return v
		}
		snap("robot")
		m.Apply("Profiles")
		snap("pets")
		m.Apply("pet/Milo")
		if m.Nav.Offset != 1 {
			t.Fatal("profile selection")
		}
		m.Apply("Back")
		m.Apply("Controls")
		snap("settings")
		if m.Apply("option/delay/2") != "" || m.House.Message != "Confirm" {
			t.Fatal("confirmation")
		}
		if m.Apply("apply-option") != "setting" || m.House.Choice != 2 || m.House.Message != "Pending" {
			t.Fatal("command")
		}
		m.House.Message = "Awaiting HA"
		m.CheckRobot(false)
		if m.House.Message != "Awaiting HA" {
			t.Fatal("optimistic success")
		}
		before := details.Settings[0]
		details.Settings[0].Current = "15"
		details.Settings[0].Revision++
		m.CheckRobot(false)
		if m.House.Message != "Confirmed" {
			t.Fatal("missing observed confirmation")
		}
		details.Settings[0] = before
		if dir == "" {
			continue
		}
		b, err := os.ReadFile(os.Getenv("KITCHEN_WEATHER"))
		if err != nil {
			t.Fatal(err)
		}
		day := glass.Daily{ClockValid: true, Zone: "America/Chicago"}
		if err = json.Unmarshal(b, &day.Weather); err != nil {
			t.Fatal(err)
		}
		m.ObserveDay(&day, now)
		m.Apply("Apps")
		m.Apply("weather")
		snap("weather")
		m.Apply("Daily forecast")
		snap("forecast")
		m.Apply("Hourly")
		snap("hourly")
		m.Apply("Back")
		m.Apply("Back")
		m.Apply("Radar")
		raw, err := os.ReadFile(os.Getenv("KITCHEN_RADAR"))
		if err != nil {
			t.Fatal(err)
		}
		batch := decodeScans(raw)
		if len(batch.frames) != 4 {
			t.Fatal("decode")
		}
		loc, _ := time.LoadLocation(day.Zone)
		now = now.In(loc)
		player := radarPlayer{inbox: make(chan scans, 1)}
		player.inbox <- batch
		player.update(t.Context(), now, &day.Weather, false)
		if !day.Weather.Animated || day.Weather.Radar == nil {
			t.Fatal("no playback")
		}
		snap("radar")
		m.Apply("Radar playback")
		player.update(t.Context(), now.Add(3*time.Second), &day.Weather, true)
		if m.Nav.Selected != "paused" || player.index != 3 {
			t.Fatal("pause")
		}
		m.Apply("Radar playback")
		player.update(t.Context(), now.Add(4*time.Second), &day.Weather, false)
		if player.index != 0 {
			t.Fatal("play")
		}
	}
}
