//go:build linux && payload && eve_native && tsv01_pilot && !eve_glass_primary

package glass

import (
	"reflect"
	"strings"
	"testing"
)

func TestCalendarLocalDatesAndOrder(t *testing.T) {
	m := Model{Prefs: Preferences{Native: true}, Day: &Daily{Zone: "America/Chicago", Hours24: true}}
	m.OpenHouseApp("calendar-view")
	m.HouseApps.Agenda = &AppReply{Now: "2026-12-29T10:00:00-06:00", Calendars: []AgendaCalendar{{AppSource: AppSource{ID: "fixture"}}}}
	m.Apply("calendar/fixture")
	m.Apply("calendar-date/3")
	c := m.calendar()
	c.Events = []AgendaEvent{
		{Start: "2027-01-01T12:00:00-06:00", End: "2027-01-01T13:00:00-06:00", Name: "Later overlap"},
		{Start: "2027-01-01T11:30:00-06:00", End: "2027-01-01T13:00:00-06:00", Name: "Earlier overlap"},
		{Start: "2026-12-31T23:45:00-06:00", End: "2027-01-01T00:45:00-06:00", Name: "Crosses midnight"},
		{Start: "2026-12-31", End: "2027-01-02", Name: "Spans New Year"},
		{Start: "2026-12-31", End: "2027-01-01", Name: "Ends at midnight"},
		{Start: "2027-01-02", End: "2027-01-03", Name: "Tomorrow"},
		{Start: "2027-01-01T17:00:00-06:00", Name: "End was not provided"},
	}
	rows, at := m.agendaEvents()
	if got := at.Format("2006-01-02"); got != "2027-01-01" {
		t.Fatal(got)
	}
	var names []string
	for _, e := range rows {
		names = append(names, e.Name)
	}
	want := []string{"Spans New Year", "Crosses midnight", "Earlier overlap", "Later overlap", "End was not provided"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("got %v, want %v", names, want)
	}
	if got := calendarEventTime(rows[1], at.Location(), true, false); got != "Thu, Dec 31 · 23:45 – Fri, Jan 1 00:45" {
		t.Fatal(got)
	}
	if got := calendarEventTime(rows[0], at.Location(), true, true); got != "Thu, Dec 31 – Fri, Jan 1 · All day" {
		t.Fatal(got)
	}
	if got := calendarEventTime(rows[4], at.Location(), true, false); got != "17:00" {
		t.Fatal(got)
	}
	m.Apply("calendar-date/6")
	m.Apply("Later date")
	if m.HouseApps.CalendarDay != 6 {
		t.Fatal("went past the seven-day range")
	}

	m.Page, m.Nav, m.HouseApps.CalendarDay = "calendar", Navigation{}, 0
	m.Apply("calendar/fixture")
	m.Apply("Upcoming")
	start, _, _ := m.agendaWindow()
	rows, _ = m.agendaEvents()
	grouped := (&softScene{m: m}).calendarAgendaRows(*c, rows, start)
	var headings []string
	for _, row := range grouped {
		if row.action == "" {
			headings = append(headings, row.title)
		}
	}
	if !reflect.DeepEqual(headings, []string{"Thursday, December 31", "Friday, January 1", "Saturday, January 2"}) {
		t.Fatal(headings)
	}
}

func TestCalendarDSTAndUnchangedEventIdentity(t *testing.T) {
	m := Model{Prefs: Preferences{Native: true}, Day: &Daily{Zone: "America/Chicago"}}
	m.OpenHouseApp("calendar")
	repeat := AgendaEvent{Start: "2026-11-01T01:25:00-05:00", End: "2026-11-01T01:10:00-06:00", Name: "Repeated local hour"}
	m.HouseApps.Agenda = &AppReply{Now: "2026-11-01T08:00:00-06:00", Calendars: []AgendaCalendar{{AppSource: AppSource{ID: "fixture"}, Events: []AgendaEvent{repeat}}}}
	m.Apply("calendar/fixture")
	start, end, _ := m.agendaWindow()
	if end.Sub(start).Hours() != 25 {
		t.Fatal("fall-back day does not have 25 hours")
	}
	got := calendarEventTime(repeat, start.Location(), false, false)
	if got != "1:25 AM CDT – 1:10 AM CST" {
		t.Fatal(got)
	}
	m.Apply("event/0")
	if m.HouseApps.AgendaSelection == nil || *m.HouseApps.AgendaSelection != repeat {
		t.Fatal("event selection lost the source event")
	}
	reply := *m.HouseApps.Agenda
	reply.Calendars = append([]AgendaCalendar(nil), reply.Calendars...)
	reply.Calendars[0].Events = []AgendaEvent{{Start: "2026-11-01", End: "2026-11-02", Name: "New all-day event"}, repeat}
	m.HouseApps.Agenda = &reply
	if *m.HouseApps.AgendaSelection != repeat {
		t.Fatal("refresh retargeted the selected event")
	}
	reply.Now = "2026-03-08T10:00:00-05:00"
	start, end, _ = m.agendaWindow()
	if end.Sub(start).Hours() != 23 {
		t.Fatal("spring-forward day does not have 23 hours")
	}
}

func TestCalendarExtendedTextWraps(t *testing.T) {
	defer lockPainter()()
	title := strings.Repeat("Wider synthetic conference title ", 12)
	if !calendarMoreText(title, 34, 701, 3, true) {
		t.Fatal("overflow title was not carried into details")
	}
	for _, line := range contentWrap(strings.Repeat("W", 200), 24, 612) {
		if softWidth(softFace(24, false), line) > 612 {
			t.Fatal("event detail text exceeded its measure")
		}
	}
}
