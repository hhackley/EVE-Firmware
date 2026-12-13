package glass

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/ygelfand/libcountertop/pkg/homeassistant/calendar"
)

var reviewNow = time.Date(2026, 12, 14, 10, 30, 0, 0, time.FixedZone("CST", -6*3600))

func reviewModel(page string) Model {
	m := WithEverydayReview(Model{Page: "Apps"}, reviewNow, false)
	m.Apply(page)
	return m
}

func TestEverydayAgenda(t *testing.T) {
	m := reviewModel("calendar")
	for i, want := range []string{"Book exchange", "Library returns", "Garden workshop"} {
		if got := m.everyday.today[i].Summary; got != want {
			t.Fatalf("event %d = %q", i, got)
		}
	}
	if got := m.everyday.now.Format("Monday, January 2"); got != "Monday, December 14" {
		t.Fatal(got)
	}
	e := m.everyday.today[2]
	if got := agendaStamp(e.Start.UTC(), false, true, reviewNow.Location(), true); got != "Mon, Dec 14  /  14:30" {
		t.Fatal(got)
	}
	if got := agendaStamp(m.everyday.today[0].Start, true, false, reviewNow.Location(), false); got != "All day" {
		t.Fatal(got)
	}
	m.Apply("Upcoming")
	m.Apply("event/2")
	if m.Nav.route() != "Upcoming" || len(m.everyday.upcoming) != 1 {
		t.Fatal("unexpected upcoming route or stale row")
	}
	m.Apply("event/0")
	m.Apply("Back")
	m.Apply("Today")
	if m.Nav.Depth != 0 {
		t.Fatal("today route")
	}
	m.Apply("Back")
	if m.Page != "Apps" {
		t.Fatal(m.Page)
	}
}

func TestEverydayNoPrivateCalendarProjection(t *testing.T) {
	empty := WithEverydayReview(Model{Page: "calendar"}, reviewNow, true)
	private := empty
	snapshot := *empty.everyday
	private.everyday = &snapshot
	events := sharedReviewEvents([]reviewEvent{
		{event: calendar.Event{Summary: "Private title", Location: "Private location", Description: "Private text", Start: reviewNow, End: reviewNow.Add(time.Hour)}},
	})
	snapshot.today = reviewSchedule(events, reviewNow, false)
	snapshot.upcoming = reviewSchedule(events, reviewNow, true)
	if len(events) != 0 {
		t.Fatal("private record reached projection")
	}
	for _, portrait := range []bool{false, true} {
		var v View
		empty.Portrait, private.Portrait = portrait, portrait
		want := bytes.Clone(v.Draw(empty, reviewNow).Pix)
		targetCount := len(v.targets)
		private.Apply("event/0")
		if !bytes.Equal(want, v.Draw(private, reviewNow).Pix) || len(v.targets) != targetCount || private.Nav.Depth != 0 {
			t.Fatal("private data changed pixels, controls or navigation")
		}
		private = WithEverydayReview(private, reviewNow, true)
		unavailable := Model{Page: "calendar", Portrait: portrait}
		if bytes.Equal(want, v.Draw(unavailable, reviewNow).Pix) || len(v.targets) != 2 {
			t.Fatal("unavailable source looks connected")
		}
	}
}

func TestEverydayRecipesNavigation(t *testing.T) {
	m := reviewModel("recipes")
	m.Apply("recipe/0")
	r := m.everyday.recipes[0]
	if r.ingredients[0] != "Rolled oats" {
		t.Fatal(r.ingredients)
	}
	m.Apply("More")
	if start, end := everydayRows(len(r.ingredients), m.Nav.Offset); start != 4 || end != 6 {
		t.Fatal(start, end)
	}
	m.Apply("Cooking")
	m.Apply("Previous step")
	m.Apply("Finish cooking")
	if m.Nav.Offset != 0 || m.Nav.route() != "Cooking" {
		t.Fatal("premature completion")
	}
	for range 5 {
		m.Apply("Next step")
	}
	if m.Nav.Offset != len(r.steps)-1 {
		t.Fatal("step bound")
	}
	m.Apply("Finish cooking")
	if m.Nav.route() != "recipe/0" || m.Nav.Offset != 4 {
		t.Fatal("ingredient page restoration")
	}
	m.Apply("Home")
	m.Apply("Apps")
	m.Apply("recipes")
	m.Apply("recipe/1")
	m.Apply("Cooking")
	if m.Nav.Offset != 0 || m.everyday.recipes[m.reviewIndex("recipe/", 2)].name != "Tomato toast" {
		t.Fatal("recipe selection or progress leaked")
	}
}

func TestEverydayGeometryAndTakeover(t *testing.T) {
	m := reviewModel("recipes")
	m.Apply("recipe/0")
	m.Apply("Cooking")
	m.Apply("Next step")
	m.everyday.recipes[0].steps[1] = strings.Repeat("A long cooking instruction. ", 150)
	var v View
	for _, portrait := range []bool{false, true} {
		m.Portrait = portrait
		v.Draw(m, reviewNow)
		checkEverydayTargets(t, v)
	}
	m.Line = Line{Enabled: true, State: "ringing"}
	v.Draw(m, reviewNow)
	m.Apply("Next step")
	if m.Nav.Offset != 1 {
		t.Fatal("call allowed background step change")
	}
	m.Line = Line{}
	m.Day = &Daily{TimerRinging: true}
	v.Draw(m, reviewNow)
	m.Apply("Next step")
	if m.Nav.Offset != 1 {
		t.Fatal("timer allowed background step change")
	}
	m.Day = nil
	v.Draw(m, reviewNow)
	checkEverydayTargets(t, v)
	for _, page := range []string{"calendar", "recipes"} {
		m = reviewModel(page)
		for _, portrait := range []bool{false, true} {
			m.Portrait = portrait
			v.Draw(m, reviewNow)
			checkEverydayTargets(t, v)
		}
	}
}

func checkEverydayTargets(t *testing.T, v View) {
	t.Helper()
	for i, a := range v.targets {
		if !a.Rectangle.In(v.Rect) || a.Dx() < 60 || a.Dy() < 60 || v.Tap(a.Min.X+1, a.Min.Y+1) != a.action {
			t.Fatalf("invalid target %+v", a)
		}
		for _, b := range v.targets[:i] {
			if a.Overlaps(b.Rectangle) {
				t.Fatalf("overlapping targets %+v %+v", a, b)
			}
		}
	}
}

func BenchmarkEverydayDraw(b *testing.B) {
	for _, name := range []string{"agenda", "detail", "recipe", "ingredients", "step", "empty", "unavailable", "rotate"} {
		b.Run(name, func(b *testing.B) {
			m := reviewModel("calendar")
			switch name {
			case "detail":
				m.Apply("event/2")
			case "recipe", "ingredients", "step":
				m = reviewModel("recipes")
				if name != "recipe" {
					m.Apply("recipe/0")
				}
				if name == "step" {
					m.Apply("Cooking")
					m.Apply("Next step")
				}
			case "empty":
				m = WithEverydayReview(m, reviewNow, true)
			case "unavailable":
				m = Model{Page: "calendar"}
			}
			var v View
			v.Draw(m, reviewNow)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				m.Portrait = name == "rotate" && i%2 == 0
				v.Draw(m, reviewNow)
			}
		})
	}
}
