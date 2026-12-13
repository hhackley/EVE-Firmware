package glass

import (
	"fmt"
	"github.com/ygelfand/libcountertop/pkg/homeassistant/calendar"
	"github.com/ygelfand/libcountertop/pkg/homeassistant/todo"
	"github.com/ygelfand/libcountertop/pkg/media/mealie"
	"time"
)

// Only the isolated fixture supplies these application values. No native
// product session, recipe URL, calendar description or HA controller.
type Everyday struct {
	Mode          Health
	Items         [6]todo.Item
	When          time.Time
	Event, Recipe string
	Steps         [5]string
}

func EverydayFixture() Everyday {
	var f Everyday
	f.Mode = Healthy
	f.Items[0] = todo.Item{Summary: "Oats", Status: "needs_action"}
	f.Items[1] = todo.Item{Summary: "Blueberries", Status: "needs_action"}
	f.Items[2] = todo.Item{Summary: "Milk", Status: "completed"}
	e := calendar.Event{Summary: "Garden workshop", Start: time.Date(2026, 12, 14, 14, 30, 0, 0, time.UTC)}
	f.When, f.Event = e.Start, e.Summary
	r := mealie.Recipe{Summary: mealie.Summary{Name: "Berry oats"}, Steps: []mealie.Step{{Text: "Combine oats and milk"}, {Text: "Chill overnight"}, {Text: "Top with fresh berries"}}}
	f.Recipe = r.Name
	for i, s := range r.Steps {
		f.Steps[i] = s.Text
	}
	return f
}
func (m Model) utilityCards() (string, []homeCard) {
	f := m.Admin.Everyday
	r := m.Nav.route()
	switch r {
	case "":
		return "Everyday apps", []homeCard{link("Shopping", "Sample checklist"), link("Calendar", "Sample agenda"), link("Recipes", "Sample recipe"), link("Native layouts", "Availability"), link("Privacy", "Restricted features")}
	case "Native layouts":
		return r, []homeCard{item("Rings", "Scoped access required"), item("Tessera", "Layout access required"), item("Lovelace", "Session access required"), item("Dashboard", "Use Smart home simulation")}
	case "Privacy":
		return r, []homeCard{item("Snapshot", "Native privacy checks only"), item("Mirror", "Native only"), item("Alarm panel", "Protected / unavailable"), item("Follow-up", "Disabled"), item("Voice identification", "Disabled"), item("Recording", "Disabled")}
	}
	if f.Mode != Healthy {
		return r, []homeCard{item("Integration", f.Mode.String())}
	}
	var cards []homeCard
	switch r {
	case "Shopping":
		for i, t := range f.Items {
			if t.Summary != "" {
				cards = append(cards, homeCard{t.Summary, choose(t.Done(), "Completed", "Needed"), fmt.Sprintf("check%d", i), "box"})
			}
		}
	case "Calendar":
		cards = append(cards, item(f.Event, f.When.Format("Mon 02 Jan 15:04 UTC")))
	case "Recipes":
		cards = append(cards, link("Recipe steps", f.Recipe))
	case "Recipe steps":
		for i, s := range f.Steps {
			if s != "" {
				cards = append(cards, item(fmt.Sprintf("Step %d", i+1), s))
			}
		}
	}
	return r, cards
}
func (m *Model) utilityAction(key string) string {
	if key == "Back" {
		m.Nav.pop()
		return ""
	}
	_, cards := m.utilityCards()
	for i, c := range cards {
		if key != "" && key == c.action {
			if m.Nav.route() == "Shopping" {
				t := &m.Admin.Everyday.Items[i]
				t.Status = choose(t.Done(), "needs_action", "completed")
			} else {
				m.Nav.push(key)
			}
			break
		}
	}
	return ""
}
