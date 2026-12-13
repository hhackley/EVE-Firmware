package glass

import (
	"fmt"
	"github.com/ygelfand/libcountertop/pkg/homeassistant/todo"
)

// Only the isolated fixture supplies these application values. No native
// product session, recipe URL, calendar description or HA controller.
type Everyday struct {
	Items [6]todo.Item
}

func EverydayFixture() Everyday {
	var f Everyday
	f.Items[0] = todo.Item{Summary: "Oats", Status: "needs_action"}
	f.Items[1] = todo.Item{Summary: "Blueberries", Status: "needs_action"}
	f.Items[2] = todo.Item{Summary: "Milk", Status: "completed"}
	return f
}
func (m Model) utilityCards() (string, []homeCard) {
	f := m.Admin.Everyday
	r := m.Nav.route()
	switch r {
	case "":
		return "Everyday apps", []homeCard{link("Shopping", "Sample checklist"), link("Native layouts", "Availability"), link("Privacy", "Restricted features")}
	case "Native layouts":
		return r, []homeCard{item("Rings", "Scoped access required"), item("Tessera", "Layout access required"), item("Lovelace", "Session access required"), item("Dashboard", "Use Smart home simulation")}
	case "Privacy":
		return r, []homeCard{item("Snapshot", "Native privacy checks only"), item("Mirror", "Native only"), item("Alarm panel", "Protected / unavailable"), item("Follow-up", "Disabled"), item("Voice identification", "Disabled"), item("Recording", "Disabled")}
	}
	var cards []homeCard
	switch r {
	case "Shopping":
		for i, t := range f.Items {
			if t.Summary != "" {
				cards = append(cards, homeCard{t.Summary, choose(t.Done(), "Completed", "Needed"), fmt.Sprintf("check%d", i), "box"})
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
