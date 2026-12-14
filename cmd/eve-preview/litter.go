package main

import (
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/house"
)

func litterPreview() {
	now := time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)
	scenes := [...]struct {
		name string
		edit func(*house.Lab)
	}{
		{"overview", func(l *house.Lab) { l.Rows[3].Visible = true }},
		{"ready", nil},
		{"cleaning", func(l *house.Lab) { l.Rows[0].Device.Reading = "Cleaning" }},
		{"drawer", func(l *house.Lab) { l.Rows[1].Device.Reading = "Near capacity" }},
		{"low-litter", func(l *house.Lab) { l.Rows[2].Device.Reading = "Low" }},
		{"fault", func(l *house.Lab) { l.Rows[0].Device.Reading = "Fault" }},
		{"unavailable-controls", func(l *house.Lab) { l.Rows[1].Visible, l.Rows[2].Visible = false, false }},
		{"empty", func(l *house.Lab) { l.Rows = nil }},
		{"disconnected", func(l *house.Lab) { l.Status = "Disconnected" }},
		{"stale", func(l *house.Lab) { l.Rows[0].Device.Offline = true }},
		{"revoked", func(l *house.Lab) { l.Status = "Restricted" }},
	}
	for _, portrait := range []bool{false, true} {
		orientation := "landscape"
		if portrait {
			orientation = "portrait"
		}
		var v glass.View
		for _, scene := range scenes {
			l := house.LitterFixture()
			m := glass.Model{Portrait: portrait, Reduced: true}
			m.ObserveHouse(l.Discover(), false)
			m.Apply("Apps")
			m.Apply("litter")
			if scene.edit != nil {
				l.Change(scene.edit)
				m.ObserveHouse(l.Discover(), false)
			}
			save(orientation+"-"+scene.name, v.Draw(m, now).RGBA)
		}
	}
}
