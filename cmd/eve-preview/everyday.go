package main

import (
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
)

func everydayPreview() {
	now := time.Date(2026, 12, 14, 10, 30, 0, 0, time.FixedZone("CST", -6*3600))
	for _, orientation := range []string{"landscape", "portrait"} {
		base := glass.Model{Page: "Apps", Portrait: orientation == "portrait", Known: true, Reduced: true, Day: &glass.Daily{ClockValid: true}}
		var v glass.View
		show := func(m glass.Model, name string) {
			save(orientation+"-"+name, v.Draw(m, now).RGBA)
		}
		m := glass.WithEverydayReview(base, now, false)
		m.Apply("calendar")
		show(m, "agenda")
		m.Apply("event/2")
		show(m, "agenda-detail")
		m.Apply("Back")
		m.Apply("Upcoming")
		show(m, "agenda-upcoming")
		m = glass.WithEverydayReview(base, now, true)
		m.Apply("calendar")
		show(m, "agenda-empty")
		m = glass.WithEverydayReview(base, now, false)
		m.Apply("recipes")
		show(m, "recipes")
		m.Apply("recipe/0")
		show(m, "recipe-ingredients")
		m.Apply("Cooking")
		m.Apply("Next step")
		show(m, "recipe-step")
		base.Apply("recipes")
		show(base, "recipes-unavailable")
	}
}
