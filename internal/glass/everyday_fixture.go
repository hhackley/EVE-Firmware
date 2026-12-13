package glass

import (
	"time"

	"github.com/ygelfand/libcountertop/pkg/homeassistant/calendar"
)

// WithEverydayReview supplies explicitly synthetic data for offline rendering.
// Passing empty demonstrates a connected source with no visible records.
func WithEverydayReview(m Model, now time.Time, empty bool) Model {
	m.Nav = Navigation{}
	m.everyday = &everydayReview{now: now}
	if empty {
		return m
	}
	local := func(day, hour, minute int) time.Time {
		return time.Date(now.Year(), now.Month(), now.Day()+day, hour, minute, 0, 0, now.Location())
	}
	events := sharedReviewEvents([]reviewEvent{
		{calendar.Event{Summary: "Garden workshop", Start: local(0, 14, 30), Location: "Community greenhouse", Description: "Bring a notebook and meet by the potting benches for the seed-starting demonstration."}, true},
		{calendar.Event{Summary: "Restricted fixture", Start: local(0, 11, 0), Location: "Unlisted venue", Description: "Private fixture details."}, false},
		{calendar.Event{Summary: "Library returns", Start: local(0, 9, 0)}, true},
		{calendar.Event{Summary: "Book exchange", Start: local(0, 0, 0), End: local(1, 0, 0), AllDay: true}, true},
		{calendar.Event{Summary: "Neighborhood walk", Start: local(2, 17, 15)}, true},
	})
	m.everyday.today = reviewSchedule(events, now, false)
	m.everyday.upcoming = reviewSchedule(events, now, true)
	m.everyday.recipes = []reviewRecipe{
		{"Berry overnight oats", "A chilled oat and berry breakfast.", "Chill overnight",
			[]string{"Rolled oats", "Milk", "Plain yogurt", "Blueberries", "Lemon zest", "Maple syrup"},
			[]string{"Stir the oats, milk and yogurt in a jar until the oats are evenly moistened.", "Cover the jar and refrigerate overnight.", "Top with blueberries and lemon zest. Add maple syrup to taste."}},
		{"Tomato toast", "Toasted bread with tomatoes and basil.", "",
			[]string{"Bread", "Tomatoes", "Basil", "Olive oil"},
			[]string{"Toast the bread.", "Add sliced tomatoes, basil and olive oil."}},
	}
	return m
}
