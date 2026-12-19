package glass

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ygelfand/libcountertop/pkg/homeassistant/calendar"
)

func everydayPage(page string) bool {
	return page == "calendar" || page == "recipes" || page == "browser"
}

// Only the renderer preview command installs this immutable snapshot. The
// terminal sampler has no calendar or recipe projection.
type everydayReview struct {
	now             time.Time
	today, upcoming []calendar.Event
	recipes         []reviewRecipe
}

type reviewRecipe struct {
	name, description, preparation string
	ingredients, steps             []string
}

type reviewEvent struct {
	event  calendar.Event
	shared bool
}

// Filter before assigning positions, sorting or copying into the model.
func sharedReviewEvents(candidates []reviewEvent) []calendar.Event {
	var events []calendar.Event
	for _, row := range candidates {
		if row.shared {
			events = append(events, row.event)
		}
	}
	slices.SortStableFunc(events, func(a, b calendar.Event) int {
		return a.Start.Compare(b.Start)
	})
	return events
}

const everydayPageSize = 4

func everydayRows(count, offset int) (int, int) {
	start := min(max(0, offset), max(0, (count-1)/everydayPageSize*everydayPageSize))
	return start, min(start+everydayPageSize, count)
}

func reviewSchedule(events []calendar.Event, now time.Time, upcoming bool) []calendar.Event {
	from := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	to := from.AddDate(0, 0, 1)
	if upcoming {
		from, to = to, to.AddDate(0, 0, 6)
	}
	var visible []calendar.Event
	for _, event := range events {
		if event.Overlaps(from, to) {
			visible = append(visible, event)
		}
	}
	return visible
}

func (m Model) reviewIndex(prefix string, count int) int {
	for i := m.Nav.Depth - 1; i >= 0; i-- {
		if index, ok := everydayIndex(m.Nav.Stack[i], prefix, 0, count); ok {
			return index
		}
	}
	return -1
}

func everydayIndex(action, prefix string, start, end int) (int, bool) {
	value, found := strings.CutPrefix(action, prefix)
	i, err := strconv.Atoi(value)
	return i, found && err == nil && i >= start && i < end
}

func (m *Model) everydayAction(action string) string {
	if m.Prefs.Native {
		return m.houseAppAction(action)
	}
	n, r := &m.Nav, m.everyday
	if action == "Back" {
		n.pop()
		return ""
	}
	if r == nil {
		return ""
	}
	route := n.route()
	switch m.Page {
	case "calendar":
		if route != "" && route != "Upcoming" {
			break
		}
		if action == "Upcoming" && route == "" {
			n.push(action)
			break
		}
		if action == "Today" && route == "Upcoming" {
			n.pop()
			break
		}
		count := len(choose(route == "Upcoming", r.upcoming, r.today))
		start, end := everydayRows(count, n.Offset)
		if _, ok := everydayIndex(action, "event/", start, end); ok {
			n.push(action)
		} else {
			n.pageEveryday(action, count)
		}
	case "recipes":
		i := m.reviewIndex("recipe/", len(r.recipes))
		switch {
		case route == "":
			start, end := everydayRows(len(r.recipes), n.Offset)
			if _, ok := everydayIndex(action, "recipe/", start, end); ok {
				n.push(action)
			} else {
				n.pageEveryday(action, len(r.recipes))
			}
		case i < 0:
		case route == "Cooking":
			steps := len(r.recipes[i].steps)
			switch action {
			case "Previous step":
				n.Offset = max(0, n.Offset-1)
			case "Next step":
				n.Offset = min(steps-1, n.Offset+1)
			case "Finish cooking":
				if n.Offset == steps-1 && steps > 0 {
					n.pop()
				}
			}
		default:
			if action == "Cooking" && len(r.recipes[i].steps) > 0 {
				n.push(action)
			} else {
				n.pageEveryday(action, len(r.recipes[i].ingredients))
			}
		}
	}
	return ""
}

func (n *Navigation) pageEveryday(action string, count int) {
	start, end := everydayRows(count, n.Offset)
	switch action {
	case "More":
		if end < count {
			n.Offset = end
		}
	case "Earlier":
		n.Offset = max(0, start-everydayPageSize)
	}
}
