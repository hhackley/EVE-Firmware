package main

import (
	"image"
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/house"
)

func smartHomePreview() {
	now := time.Date(2026, 12, 14, 10, 30, 0, 0, time.UTC)
	for _, orientation := range []string{"landscape", "portrait"} {
		src := house.Fixture()
		var v glass.View
		var frames []*image.RGBA
		show := func(m glass.Model, name string) {
			img := v.Draw(m, now).RGBA
			save(orientation+"-"+name, img)
			if orientation == "landscape" {
				switch name {
				case "lighting", "request", "pending", "accepted", "observed":
					frames = append(frames, scale(img, glass.W/2, glass.H/2))
				}
			}
		}
		base := glass.Model{Page: "Apps", Portrait: orientation == "portrait", Reduced: true}
		base.ObserveHouse(src.Discover(), false)
		base.House.Favorites = [8]string{"light.desk", "climate.hall", "switch.plug"}
		view := func(actions ...string) glass.Model {
			m := base
			m.Apply("house")
			for _, a := range actions {
				m.Apply(a)
			}
			return m
		}
		show(view(), "overview")
		show(view("Rooms"), "rooms")
		show(view("Rooms", "area/studio"), "room-studio")
		show(view("Favorites"), "favorites")
		light := view("Lighting", "device/light.desk")
		show(light, "lighting")
		climate := view("Climate", "device/climate.hall")
		show(climate, "climate")
		show(view("All devices", "device/switch.plug"), "switch")
		show(view("Sensors", "device/sensor.air"), "sensor")

		basic := house.Fixture()
		basic.Change(func(l *house.Lab) {
			l.Rows[9].Device.Offline = false
			l.Rows[9].Device.Writable = true
			l.Rows[9].Device.Reading = "Off"
			l.Rows[9].Device.Controls[house.Power] = l.Rows[2].Device.Controls[house.Power]
		})
		m := view()
		m.ObserveHouse(basic.Discover(), false)
		m.Apply("Lighting")
		m.Apply("device/light.hall")
		show(m, "lighting-power-only")

		m = light
		m.Apply("set/1/65")
		show(m, "request")
		m.Apply("submit")
		show(m, "pending")
		m.Advance(src)
		show(m, "accepted")
		uncertain := m
		for range 5 {
			uncertain.Advance(src)
		}
		show(uncertain, "uncertain")
		src.Observe(m.House.Request)
		m.ObserveHouse(src.Discover(), false)
		m.Advance(src)
		show(m, "observed")

		failure := house.Fixture()
		failure.Outcome = house.Failed
		m = climate
		m.Apply("set/4/23")
		m.Apply("submit")
		m.Advance(failure)
		show(m, "failed")

		empty := house.Fixture()
		empty.Change(func(l *house.Lab) { l.Rows = nil })
		m = view()
		m.ObserveHouse(empty.Discover(), false)
		show(m, "empty")
		empty.Change(func(l *house.Lab) { l.Status = "Disconnected" })
		m.ObserveHouse(empty.Discover(), false)
		show(m, "disconnected")
		empty.Change(func(l *house.Lab) { l.Status = "Stale" })
		m.ObserveHouse(empty.Discover(), false)
		show(m, "stale")

		m = light
		src.Change(func(l *house.Lab) { l.Rows[0].Visible = false })
		m.ObserveHouse(src.Discover(), false)
		show(m, "revoked")
		if len(frames) > 0 {
			writeRenderGIF("synthetic-light-request", frames)
		}
	}
}
