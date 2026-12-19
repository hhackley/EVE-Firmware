package glass

import (
	"testing"
	"time"
)

func TestKitchenIngredientScaling(t *testing.T) {
	for _, check := range []struct{ input, want string }{
		{"1 1/2 cups flour", "3 cups flour"},
		{"1/4 tsp salt", "0.5 tsp salt"},
		{"1.5 tbsp oil", "3 tbsp oil"},
		{"1 cup (240 ml) water", "1 cup (240 ml) water"},
		{"1 to 2 onions", "1 to 2 onions"},
		{"1-2 onions", "1-2 onions"},
		{"Salt to taste", "Salt to taste"},
	} {
		if got := scaleIngredient(check.input, 4); got != check.want {
			t.Errorf("%q: got %q, want %q", check.input, got, check.want)
		}
	}
}

func TestKitchenAgendaAndRecipeActions(t *testing.T) {
	m := Model{Prefs: Preferences{Native: true}, Day: &Daily{Zone: "America/Chicago"}}
	m.OpenHouseApp("calendar")
	m.HouseApps.Agenda = &AppReply{
		Now: "2026-12-18T20:30:00-06:00",
		Calendars: []AgendaCalendar{{
			AppSource: AppSource{ID: "calendar", Name: "Family"},
			Events: []AgendaEvent{
				{Name: "Overnight", Start: "2026-12-18T03:00:00Z", End: "2026-12-18T16:00:00Z"},
				{Name: "All day", Start: "2026-12-18", End: "2026-12-19"},
				{Name: "Tomorrow", Start: "2026-12-19", End: "2026-12-20"},
			},
		}},
	}
	m.Apply("calendar/calendar")
	got, now := m.agendaEvents()
	if len(got) != 2 || got[0].Name != "Overnight" || now.Day() != 18 {
		t.Fatalf("today: %v %v", got, now)
	}
	m.Apply("Upcoming")
	if got, _ := m.agendaEvents(); len(got) != 1 || got[0].Name != "Tomorrow" {
		t.Fatalf("upcoming: %v", got)
	}

	m.OpenHouseApp("recipes")
	m.Apply("content/recipe")
	m.HouseApps.Detail = &AppReply{AppContent: AppContent{Steps: []string{"Mix", "Cook"}}}
	m.Apply("Cooking")
	if !m.ApplyDisplayVoice("recipe-next") || m.Nav.Offset != 1 || m.ApplyDisplayVoice("recipe-next") {
		t.Fatal("next should move an open recipe by one step and stop at the end")
	}
	if !m.ApplyDisplayVoice("recipe-previous") || m.Nav.Offset != 0 {
		t.Fatal("previous should move back to the first step")
	}
	m.OpenHouseApp("calendar")
	if m.ApplyDisplayVoice("recipe-next") {
		t.Fatal("step navigation should require a recipe in cooking mode")
	}
}

func TestKitchenAnnouncementsCanBeAcknowledged(t *testing.T) {
	m := Model{}
	row := AppContent{ID: "room-message", Name: "Kitchen", Status: "Announcement", Description: "Dinner is ready"}
	m.ObserveAppNotice(time.Unix(100, 0), row)
	m.ObserveAppNotice(time.Unix(100, 0), row)
	if m.Tools.Inbox.count != 1 || !m.Tools.Inbox.items[0].pending() {
		t.Fatalf("expected one actionable announcement: %+v", m.Tools.Inbox)
	}
}

func TestKitchenLauncherAndCalendarRoutes(t *testing.T) {
	m := Model{Page: "Apps", Prefs: Preferences{Native: true}}
	names := map[string]bool{}
	for _, tile := range m.tiles() {
		if names[tile.name] {
			t.Fatalf("duplicate application %q", tile.name)
		}
		names[tile.name] = true
	}
	for _, name := range []string{"Reader", "Calendar", "Agenda", "Reminders", "Music"} {
		if !names[name] {
			t.Errorf("missing %q", name)
		}
	}
	m.Apply("calendar-view")
	if m.Page != "calendar-view" || m.HouseAppLoad() != "app/agenda" {
		t.Fatal("Calendar did not open with the shared events loader")
	}
	m.Apply("Later date")
	if m.HouseApps.CalendarDay != 1 {
		t.Fatal("Calendar did not advance to the next day")
	}
}
