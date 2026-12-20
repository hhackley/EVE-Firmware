//go:build linux && payload && eve_native && tsv01_pilot && !eve_glass_primary

package main

import (
	"context"
	"fmt"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/terminal"
)

func testCalendarModel(portrait bool) glass.Model {
	m := glass.Model{Portrait: portrait, Prefs: glass.Preferences{Native: true}, Day: &glass.Daily{Zone: "America/Chicago"}}
	m.Management.State = terminal.Connected
	m.OpenHouseApp("calendar-view")
	var events []glass.AgendaEvent
	for i := range 25 {
		events = append(events, glass.AgendaEvent{Start: fmt.Sprintf("2026-12-29T%02d:%02d:00-06:00", 8+i/4, (i%4)*15), Name: "Synthetic event " + fmt.Sprint(i),
			Description: strings.Repeat("This description should scroll within the event detail region. ", 40)})
	}
	m.HouseApps.Agenda = &glass.AppReply{Now: "2026-12-29T10:00:00-06:00", Calendars: []glass.AgendaCalendar{
		{AppSource: glass.AppSource{ID: "fixture", Name: "Synthetic Calendar"}, Events: events, More: true},
	}}
	m.Apply("calendar/fixture")
	return m
}

func TestSoftformCalendarViewport(t *testing.T) {
	now := time.Date(2026, 12, 29, 16, 0, 0, 0, time.UTC)
	for _, portrait := range []bool{false, true} {
		t.Run(fmt.Sprint(portrait), func(t *testing.T) {
			p := &page{model: testCalendarModel(portrait)}
			m := &p.model
			frame := testSoftPane(t, p, now)
			v := &p.viewport
			if !p.canScrollViewport() || v.source.Bands <= 10 || testPaneAction(v, "calendar-date/6").Empty() {
				t.Fatal("calendar did not expose its full bounded schedule and date range")
			}
			_, end := v.source.VisibleBands(0)
			sink := new(nativeSink)
			sub := submission{Sink: sink}
			draw := func() {
				t.Helper()
				if _, _, err := sub.composeViewport(v, frame.width, frame.height, frame.view.Rect.Size(), nil, nil); err != nil {
					t.Fatal(err)
				}
			}
			for i := 0; i <= end; i++ {
				v.ready = viewportBand{tile: glass.PilotViewportBand(v.source, i), index: i, key: v.source.BandKey(i)}
				draw()
			}
			before := sink.uploaded
			v.move(82, now)
			draw()
			if sink.uploaded != before {
				t.Fatal("cached Calendar scroll uploaded textures")
			}
			v.displayed = v.offset
			pt := v.source.Bounds.Min.Add(image.Pt(52, 5))
			if !portrait {
				pt.X += 320
			}
			action, bounds := v.hit(pt)
			if action != "event/0" || bounds.Min.Y != v.source.Bounds.Min.Y {
				t.Fatalf("clipped event hit %q %v", action, bounds)
			}
			m.Apply(action)
			testSoftPane(t, p, now)
			if !p.canScrollViewport() || m.HouseApps.AgendaSelection == nil {
				t.Fatal("long event details are not scrollable")
			}
			m.Portrait = !portrait
			testSoftPane(t, p, now)
			if m.HouseApps.AgendaSelection.Name != "Synthetic event 0" {
				t.Fatal("rotation changed the open event")
			}
			m.Portrait = portrait
			m.Apply("Back")
			testSoftPane(t, p, now)
			if v.offset != 82 {
				t.Fatalf("Back lost schedule scroll position: %d", v.offset)
			}
			m.Apply("calendar-date/6")
			testSoftPane(t, p, now)
			if v.offset != 0 || m.HouseApps.CalendarDay != 6 {
				t.Fatal("date navigation retained the previous day's scroll")
			}
			m.OpenHouseApp("calendar")
			m.Apply("calendar/fixture")
			testSoftPane(t, p, now)
			if testPaneAction(v, "soft/open/reminders").Empty() {
				t.Fatal("Agenda lost the Reminders destination")
			}
			m.Apply("soft/open/reminders")
			if m.Page != "reminders" || m.HouseAppLoad() != "app/tasks" {
				t.Fatal("Reminders route changed")
			}
		})
	}
}

func TestCalendarNavigationDuringRefresh(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	p := &page{model: testCalendarModel(false)}
	n := projection()
	n.home.ctx = ctx
	started, stopped := make(chan struct{}), make(chan struct{})
	n.apps.client = appFixture(func(ctx context.Context, action, id, item string, value int) ([]byte, error) {
		if action != "agenda" {
			return nil, terminal.Invalid
		}
		close(started)
		<-ctx.Done()
		close(stopped)
		return nil, ctx.Err()
	})
	cached := p.model.HouseApps.Agenda
	n.apply(p, "Reload")
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("refresh did not start")
	}
	n.apply(p, "calendar-date/4")
	if p.model.HouseApps.CalendarDay != 4 || p.model.HouseApps.Agenda != cached ||
		p.model.HouseApps.Status != "Showing last update while refreshing" {
		t.Fatal("refresh blocked date navigation or hid the cached snapshot")
	}
	n.apply(p, "Back")
	if p.model.HouseAppRoute() != "" || n.apps.pending == nil {
		t.Fatal("Back failed to return to the source picker with the shared refresh in flight")
	}
	n.apply(p, "Home")
	if p.model.Page != "" || n.apps.pending != nil {
		t.Fatal("Home did not leave the calendar")
	}
	select {
	case <-stopped:
	case <-ctx.Done():
		t.Fatal("obsolete refresh was not cancelled")
	}

	p.model = testCalendarModel(false)
	n.apps.apply(&p.model, appResult{request: "agenda", ok: false})
	if p.model.HouseApps.Agenda == nil || !strings.HasPrefix(p.model.HouseApps.Status, "Update failed") {
		t.Fatal("retrieval failure did not identify the retained snapshot")
	}
}
