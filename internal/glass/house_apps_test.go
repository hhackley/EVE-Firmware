package glass

import (
	"image"
	"strings"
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

func TestKitchenRenderedAppControls(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		t.Run(choose(portrait, "Portrait", "Landscape"), func(t *testing.T) {
			m := Model{Portrait: portrait, Prefs: Preferences{Native: true, Enabled: true, Board: true, Brightness: 65, Timeout: "Core"}, Admin: Administration{Enabled: true}, Day: &Daily{ClockValid: true, Zone: "America/Chicago"}}
			var view View
			tap := func(action string) string {
				t.Helper()
				view.Draw(m, instant)
				for _, target := range view.targets {
					if target.action == action {
						pt := target.Min.Add(target.Max).Div(2)
						if got := view.Tap(pt.X, pt.Y); got != action {
							t.Fatalf("%s / %s: %s obscures %s", m.Page, m.Nav.route(), got, action)
						}
						return m.Apply(action)
					}
				}
				t.Fatalf("%s / %s: no target for %q", m.Page, m.Nav.route(), action)
				return ""
			}
			expect := func(action, effect string) {
				t.Helper()
				if got := tap(action); got != effect {
					t.Fatalf("%q dispatched %q, want %q", action, got, effect)
				}
			}
			tap("Apps")
			for !findTap(view.Draw(m, instant), "browser") {
				if !findTap(&view, "More apps") {
					t.Fatal("Reader missing from launcher")
				}
				tap("More apps")
			}
			tap("browser")
			rows := []AppContent{{ID: "article", Name: "Fixture article", Status: "Article text"}}
			m.HouseApps.Inbox = &rows
			expect("content/article", "app/content/article")
			m.HouseApps.Detail = &AppReply{AppContent: AppContent{
				ID: "article", Name: "Fixture article", Status: "Article text",
				Paragraphs: []string{strings.Repeat("A readable paragraph with café, smart quotes and punctuation. ", 220)},
			}}
			tap("More")
			for range 100 {
				m.Apply(m.HouseSwipe(-110))
			}
			if m.HouseApps.StepPage < 1 || findTap(view.Draw(m, instant), "More") {
				t.Fatal("article did not stop on its last readable page")
			}
			tap("Earlier")
			tap("Remove shared page")
			if findTap(view.Draw(m, instant), "Home") {
				t.Fatal("removal confirmation leaked background input")
			}
			tap("Back")
			tap("Remove shared page")
			expect("Confirm removal", "app/remove-content/article")
			tap("Home")

			m.OpenHouseApp("recipes")
			m.HouseApps.Inbox = &[]AppContent{{ID: "recipe", Name: "Soup", Status: "Recipe"}}
			expect("content/recipe", "app/content/recipe")
			m.HouseApps.Detail = &AppReply{AppContent: AppContent{
				ID: "recipe", Name: "Soup", Status: "Recipe", Yield: "4 servings",
				Ingredients: []string{"1½ cups flour", "2 carrots"},
				Steps:       []string{strings.Repeat("Stir gently. ", 170), "Serve"},
			}}
			tap("Scale more")
			if m.HouseApps.Scale != 3 || scaleIngredient("1½ cups flour", 3) != "2.25 cups flour" {
				t.Fatal("recipe quantities")
			}
			expect("app/save-content/recipe", "app/save-content/recipe")
			tap("Cooking")
			tap("Step more")
			tap("Next step")
			tap("Finish cooking")
			if m.Nav.route() != "content/recipe" {
				t.Fatal("finish failed to return to the recipe")
			}

			m.OpenHouseApp("intercom")
			m.HouseApps.Reply = &AppReply{Terminals: []AppSource{{ID: "den", Name: "Den"}}}
			tap("room/den")
			tap("Announcement")
			if findTap(view.Draw(m, instant), "Send") {
				t.Fatal("empty announcement can be sent")
			}
			for _, action := range []string{"key/h", "key/i", "Shift", "key/ ", "key/a", "Erase", "key/b"} {
				tap(action)
			}
			if m.HouseApps.Draft != "hi B" {
				t.Fatal(m.HouseApps.Draft)
			}
			expect("Send", "app/announce/den")
			tap("Back")
			tap("Back")
			expect("Reload", "app/directory")
			tap("Home")

			m.OpenHouseApp("reminders")
			m.Apply("Tasks")
			m.HouseApps.Lists = &AppReply{Lists: []AppSource{{ID: "todo", Name: "Shopping"}}}
			expect("list/todo", "app/tasks/todo")
			m.HouseApps.Detail = &AppReply{List: AppSource{ID: "todo", Name: "Shopping"},
				Items: []TaskItem{{Name: "Milk", UID: "item"}}, Controls: []string{"task-add", "task-done", "task-remove"}}
			tap("task/0")
			expect("app/task-done/todo/item", "app/task-done/todo/item")
			expect("app/task-remove/todo/item", "app/task-remove/todo/item")
			tap("Back")
			tap("New item")
			tap("key/t")
			expect("Send", "app/task-add/todo")
			tap("Home")

			for _, app := range []string{"calendar", "calendar-view"} {
				m.OpenHouseApp(app)
				m.HouseApps.Agenda = &AppReply{Now: "2026-12-18T20:30:00-06:00", Calendars: []AgendaCalendar{{
					AppSource: AppSource{ID: "family", Name: "Family"},
					Events: []AgendaEvent{
						{Name: "Yesterday through today", Start: "2026-12-17", End: "2026-12-19"},
						{Name: "Tomorrow", Start: "2026-12-19T14:00:00Z", End: "2026-12-19T15:00:00Z"},
					},
				}}}
				tap("calendar/family")
				tap("event/0")
				tap("Back")
				tap(choose(app == "calendar", "Upcoming", "Later date"))
				got, _ := m.agendaEvents()
				if len(got) != 1 || got[0].Name != "Tomorrow" {
					t.Fatal("calendar date navigation", got)
				}
				tap("event/0")
				tap("Home")
			}

			tap("Apps")
			m.Apply("Settings") // The Settings category list is on the first launcher page.
			tap("category/Display")
			tap("pref/brightness")
			view.Draw(m, instant)
			slider := view.preferenceSlider.Rectangle
			if slider.Empty() {
				t.Fatal("no brightness slider")
			}
			drag := view.SliderRelease(slider.Min.Add(slider.Max).Div(2), image.Pt(slider.Max.X+10, slider.Min.Y))
			m.Apply(drag)
			if m.UI.Draft != 100 {
				t.Fatal("brightness drag did not reach the limit")
			}
			expect("Apply", "protected-setting")
			m.FinishSetting("Saved")
			if portrait {
				tap("Back")
			}
			tap("category/diagnostics")
			tap("Back")
			if m.Page != "Settings" {
				t.Fatal("diagnostics Back lost Settings")
			}
		})
	}
}
