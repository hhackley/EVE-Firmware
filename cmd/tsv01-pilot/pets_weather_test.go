//go:build linux && payload && eve_native && tsv01_pilot && !eve_glass_primary

package main

import (
	"image"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/house"
)

func testSoftPane(t *testing.T, p *page, now time.Time) *screen {
	t.Helper()
	v := glass.PilotDrawLayered(p.model, now, nil, new(atomic.Bool), nil)
	if !v.Soft || len(v.Pix) != 0 {
		t.Fatal("expected the shared layered renderer")
	}
	f := &screen{frameKey: keyFor(p.model, v.Rect.Dx(), v.Rect.Dy(), now), view: v}
	p.current = f
	p.updateViewport(f)
	return f
}

func testPaneAction(v *nativeViewport, action string) image.Rectangle {
	for _, layer := range v.source.Overlays {
		for y := layer.Rect.Min.Y + 5; y < layer.Rect.Max.Y; y += 13 {
			for x := layer.Rect.Min.X + 5; x < layer.Rect.Max.X; x += 13 {
				if a, r := v.hit(image.Pt(x, y)); a == action {
					return r
				}
			}
		}
	}
	return image.Rectangle{}
}

func TestSoftformPetsActions(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		t.Run(strconv.FormatBool(portrait), func(t *testing.T) {
			p := &page{}
			m := &p.model
			m.Prefs.Native, m.Portrait = true, portrait
			m.OpenHouseApp("litter")
			now := time.Now()
			c := &house.Catalog{Status: "Connected", RobotCount: 1}
			c.Robots[0] = house.LitterObservation{
				ID: "fixture", Name: "Synthetic Litter-Robot", Revision: 1, State: "Ready", Cycle: "Docked", Start: true,
				Drawer: house.LitterMetric{Percent: 38, Numeric: true},
				Details: &house.RobotDetails{Settings: []house.Setting{
					{ID: "fixture-night-light", Name: "Night light", Current: "off", Revision: 4, Options: []string{"off", "on"}},
				}},
			}
			m.House.Catalog = c
			testSoftPane(t, p, now)
			if testPaneAction(&p.viewport, "cycle").Empty() {
				t.Fatal("start target missing")
			}
			if m.Apply("cycle") != "" || m.House.Message != "Confirm" {
				t.Fatal("cycle skipped confirmation")
			}
			testSoftPane(t, p, now)
			if testPaneAction(&p.viewport, "confirm-cycle").Empty() {
				t.Fatal("confirm target missing")
			}
			m.Apply("cancel-cycle")
			if m.House.Message != "" {
				t.Fatal("cancel did not dismiss the draft")
			}
			m.Apply("cycle")
			changed := *c
			changed.Robots[0].Revision++
			m.House.Catalog = &changed
			if effect := m.Apply("confirm-cycle"); effect != "" {
				t.Fatalf("accepted a stale revision: %s", effect)
			}
			m.Apply("cycle")
			if effect := m.Apply("confirm-cycle"); effect != "start" || m.House.Message != "Pending" {
				t.Fatal("existing start action did not enter its pending state")
			}
			m.House.Message = "Awaiting HA"
			m.CheckRobot(false)
			if m.House.Message != "Awaiting HA" {
				t.Fatal("a same-revision reading confirmed physical state")
			}
			m.Apply("cycle")
			if m.House.Message != "Awaiting HA" {
				t.Fatal("a second tap replaced the outstanding request")
			}
			testSoftPane(t, p, now)
			if !testPaneAction(&p.viewport, "cycle").Empty() {
				t.Fatal("pending cycle exposed another start")
			}
			clean := changed
			clean.Robots[0].Revision++
			clean.Robots[0].Start, clean.Robots[0].Stop = false, true
			clean.Robots[0].Cycle = "Cleaning"
			clean.Robots[0].Warning = "Synthetic maintenance observation"
			m.House.Catalog = &clean
			m.CheckRobot(false)
			if m.House.Message != "Confirmed" {
				t.Fatal("new cleaning observation did not confirm")
			}
			m.ObserveMaintenance(now)
			m.Apply("Notifications")
			if m.Page == "Notifications" {
				m.Apply("Back")
			}
			m.Apply("Controls")
			if m.HouseAppRoute() != "Controls" {
				t.Fatal("settings route missing")
			}
			f := testSoftPane(t, p, now)
			v := f.view.Viewport()
			hit, _ := glass.PilotViewportBand(v, 0).Hit(v.Bounds.Min.Add(image.Pt(v.Bounds.Dx()*3/4, 74)), v.Bounds, 0)
			if hit != "option/fixture-night-light/1" {
				t.Fatalf("setting hit = %q", hit)
			}
			m.Apply(hit)
			testSoftPane(t, p, now)
			if testPaneAction(&p.viewport, "apply-option").Empty() ||
				!testPaneAction(&p.viewport, "Home").Empty() {
				t.Fatal("setting modal did not isolate confirmation")
			}
			m.Apply("cancel-option")
			m.Apply(hit)
			if effect := m.Apply("apply-option"); effect != "setting" {
				t.Fatalf("setting effect = %q", effect)
			}
			m.Apply("Back")
			m.House.Message = ""
			offline := clean
			offline.Robots[0].Offline = true
			m.House.Catalog = &offline
			m.Portrait = !portrait
			testSoftPane(t, p, now)
			if !testPaneAction(&p.viewport, "cycle").Empty() || testPaneAction(&p.viewport, "Controls").Empty() {
				t.Fatal("offline layout lost settings or exposed a cycle")
			}
		})
	}
}

func TestSoftformWeatherRoutesAndScroll(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		t.Run(strconv.FormatBool(portrait), func(t *testing.T) {
			p := &page{}
			m := &p.model
			m.Prefs.Native, m.Portrait = true, portrait
			now := time.Now()
			d := glass.Daily{Weather: glass.Conditions{Title: "snowy", Temperature: "-19 C", DayCount: 10, HourCount: 24,
				WarningID: "fixture/alert", Warning: "Synthetic winter warning", Severity: "Severe",
				Headline:    "Ice accumulations may affect exposed roads.",
				Instruction: strings.Repeat("Check the next scheduled update. ", 92),
				Effective:   "2026-12-19T13:00:00Z", Expires: "2026-12-20T00:00:00Z"}}
			for i := range d.Weather.DayCount {
				d.Weather.Days[i] = glass.ForecastDay{Date: "Sat " + strconv.Itoa(i+1), Condition: "snowy", High: "-12 C", Low: "-24 C"}
			}
			for i := range d.Weather.HourCount {
				d.Weather.Hours[i] = glass.Hour{Time: "Sat " + strconv.Itoa(i) + ":00", Condition: "snowy", Temperature: "-19 C", Chance: "54%"}
			}
			m.ObserveDay(&d, now)
			m.OpenHouseApp("weather")
			testSoftPane(t, p, now)
			for _, a := range []string{"Radar", "Weather settings", "Warning", "Hourly", "Daily forecast"} {
				if testPaneAction(&p.viewport, a).Empty() {
					t.Fatalf("missing %s", a)
				}
			}
			m.Apply("Daily forecast")
			testSoftPane(t, p, now)
			m.Apply("forecast/2")
			testSoftPane(t, p, now)
			if testPaneAction(&p.viewport, "from/0").Empty() {
				t.Fatal("day detail lost access to related hours")
			}
			m.Apply("from/10")
			hourly := testSoftPane(t, p, now)
			if p.viewport.offset != 8*glass.WeatherForecastRowHeight {
				t.Fatal("related hourly navigation lost its position")
			}
			sink := new(nativeSink)
			sub := submission{Sink: sink}
			v := &p.viewport
			first, end := v.source.VisibleBands(v.offset)
			draw := func() {
				if _, _, err := sub.composeViewport(v, hourly.width, hourly.height, hourly.view.Rect.Size(), nil, nil); err != nil {
					t.Fatal(err)
				}
			}
			for i := first; i <= end; i++ {
				v.ready = viewportBand{tile: glass.PilotViewportBand(v.source, i), index: i, key: v.source.BandKey(i)}
				draw()
			}
			if !p.canScrollViewport() {
				t.Fatal("forecast not scrollable")
			}
			before := sink.uploaded
			v.move(v.offset+48, now)
			draw()
			if sink.uploaded != before {
				t.Fatal("cached forecast scroll uploaded textures")
			}
			m.OpenHouseApp("weather")
			m.Apply("Warning")
			f := testSoftPane(t, p, now)
			if f.view.Viewport().MaxOffset == 0 || testPaneAction(&p.viewport, "Dismiss warning").Empty() {
				t.Fatal("long warning did not scroll independently of Acknowledge")
			}
			m.Apply("Dismiss warning")
			testSoftPane(t, p, now)
			if testPaneAction(&p.viewport, "Confirm").Empty() || !testPaneAction(&p.viewport, "Home").Empty() {
				t.Fatal("weather acknowledgment did not isolate the confirmation")
			}
			m.Apply("Confirm")
			if m.HouseAppRoute() != "" || m.Day.Weather.WarningID == "" {
				t.Fatal("acknowledgment resolved an active provider warning")
			}
			m.Apply("Radar")
			testSoftPane(t, p, now)
			if testPaneAction(&p.viewport, "Retry radar").Empty() {
				t.Fatal("existing radar retry missing")
			}
			m.Apply("Back")
			m.Apply("Weather settings")
			n := projection()
			n.home.refresh = make(chan struct{}, 1)
			n.apply(p, "Refresh weather")
			if len(n.home.refresh) != 1 || m.Tools.Hint != "Refreshing..." {
				t.Fatal("refresh did not schedule asynchronous work")
			}
			n.apply(p, "Back")
			n.apply(p, "Home")
			if m.Page != "" {
				t.Fatal("delayed refresh blocked Back or Home")
			}
		})
	}
}
