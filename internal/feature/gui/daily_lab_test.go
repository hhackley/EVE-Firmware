//go:build eve_synthetic

package gui

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/go-esphome-device/api"
	alarmapi "github.com/ygelfand/libcountertop/pkg/assistant/alarm"
	timerapi "github.com/ygelfand/libcountertop/pkg/assistant/timer"
	"github.com/ygelfand/libcountertop/pkg/homeassistant/states"
	weatherapi "github.com/ygelfand/libcountertop/pkg/homeassistant/weather"
	"github.com/ygelfand/libcountertop/pkg/runtime/remember"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

type section[T any] struct{ value T }

func (s *section[T]) Read() T                 { return s.value }
func (s *section[T]) Update(f func(*T)) error { f(&s.value); return nil }
func TestDailyWeatherNativeReports(t *testing.T) {
	cfg := &section[schema.Weather]{value: schema.DefaultWeather()}
	home := &section[schema.Home]{value: schema.Home{Enabled: true}}
	bus := states.New()
	w := weatherapi.New(weatherapi.Options{Settings: cfg, Home: home, States: bus, Redraw: func() {}})
	w.SetEntity("weather.example")
	w.SetForecast("weather.forecast")
	w.SetAlerts(false)
	if w.ForecastEntity() != "weather.forecast" || cfg.value.Alerts {
		t.Fatal("config")
	}
	if _, ok := w.Now(); ok {
		t.Fatal("reading before subscription")
	}
	send := func(key, value string) {
		t.Helper()
		if err := bus.Handle(context.Background(), nil, &api.HomeAssistantStateResponse{EntityId: "weather.example", Attribute: key, State: value}); err != nil {
			t.Fatal(err)
		}
	}
	send("", "snowy")
	send("temperature", "-2")
	send("temperature_unit", "°C")
	r, ok := w.Now()
	high := 1.0
	days := []weatherapi.Day{{Date: time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC), Condition: "snowy", High: &high}}
	c := conditions(r, days)
	if !ok || c.Temperature != "-2 C" || c.Days[0].High != "1" || c.Days[0].Low != "" {
		t.Fatal("reading or invented low")
	}
	send("", "sunny")
	send("temperature", "64")
	send("temperature_unit", "°F")
	r, _ = w.Now()
	high = 69
	if got := conditions(r, days); got.Temperature != "64 F" || got.Title != "sunny" || got.Days[0].High != "69" {
		t.Fatal("units or update")
	}
}

type timersProbe struct {
	card    timerapi.Card
	last    string
	seconds int
	err     error
}

func (p *timersProbe) Now() timerapi.Card { return p.card }
func (p *timersProbe) Start(_ context.Context, _ string, d time.Duration) error {
	p.seconds = int(d / time.Second)
	return p.err
}
func (p *timersProbe) Pause(id string)  { p.last = "pause/" + id }
func (p *timersProbe) Resume(id string) { p.last = "resume/" + id }
func (p *timersProbe) Cancel(id string) { p.last = "cancel/" + id }
func (p *timersProbe) Stop() bool       { p.last = "stop"; return true }
func TestDailyTimerActions(t *testing.T) {
	p := &timersProbe{card: timerapi.Card{All: []timerapi.Entry{{ID: "a", Left: time.Millisecond}, {ID: "b", Paused: true, Left: time.Minute}}}}
	d := glass.Daily{Connected: true}
	times(&d, p.Now())
	if d.Count != 2 || d.Times[0].Seconds != 1 || !d.Times[1].Paused {
		t.Fatal("rounding")
	}
	m := glass.Model{Day: &d}
	m.Tools.Duration = 95
	do := func(a string) bool { return timerAction(context.Background(), p, m, a) }
	if !do("Start timer") || p.seconds != 95 {
		t.Fatal("duration")
	}
	p.err = errors.New("offline")
	if do("Start timer") {
		t.Fatal("false success")
	}
	m.Tools.Timer = d.Times[1]
	if do("Pause") || !do("Resume") || p.last != "resume/b" {
		t.Fatal("resume")
	}
	m.Tools.Timer = d.Times[0]
	if !do("Pause") || !do("Cancel timer") || p.last != "cancel/a" {
		t.Fatal("control")
	}
	p.card.All[0].Done = true
	p.card.Ringing = true
	if do("Cancel timer") || do("Stop timers") {
		t.Fatal("stale ID")
	}
	d = glass.Daily{}
	times(&d, p.Now())
	if !do("Stop timers") || p.last != "stop" {
		t.Fatal("completion")
	}
}
func TestDailyNativeAlarmPersistence(t *testing.T) {
	file := filepath.Join(t.TempDir(), "alarms.json")
	open := func() *alarmapi.Alarms {
		store, err := remember.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		return alarmapi.New(alarmapi.Options{Saved: remember.NewSlot[[]alarmapi.Alarm](store, "alarms"), Snoozes: remember.NewSlot[map[string]time.Time](store, "snooze"), Now: func() time.Time { return time.Date(2026, 12, 12, 1, 0, 0, 0, time.UTC) }})
	}
	a := open()
	m := glass.Model{Day: &glass.Daily{}, Page: "alarms"}
	m.Apply("New alarm")
	m.Apply("Repeat")
	m.Apply("day/1")
	m.Apply("Back")
	if !alarmAction(a, m, "Save alarm") {
		t.Fatal("save")
	}
	a = open()
	list := a.List()
	if len(list) != 1 || list[0].Days[0] != time.Monday || list[0].Snooze != 9*time.Minute {
		t.Fatal("persistence")
	}
	m.Tools.Original = asWake(list[0])
	m.Tools.Draft = m.Tools.Original
	m.Tools.Draft.Hour = 10
	if !alarmAction(a, m, "Save alarm") || alarmAction(a, m, "Delete alarm") {
		t.Fatal("edit or stale delete")
	}
	m.Tools.Original = asWake(a.List()[0])
	if !alarmAction(a, m, "Toggle alarm") || a.List()[0].On {
		t.Fatal("disable")
	}
	m.Tools.Original = asWake(a.List()[0])
	if !alarmAction(a, m, "Delete alarm") || len(open().List()) != 0 {
		t.Fatal("delete")
	}
}
func TestDailyConnectivity(t *testing.T) {
	if readingState(false, false, "", 0, 2) != "Disconnected" || readingState(false, true, "rainy", 1, 2) != "Stale" || readingState(true, true, "rainy", 1, 2) != "Stale" || readingState(true, true, "sunny", 3, 2) != "" || readingState(true, true, "unavailable", 4, 2) != "Unavailable" {
		t.Fatal("stale data after reconnection")
	}
}

func TestTimepieceSnapshot(t *testing.T) {
	var d glass.Daily
	times(&d, timerapi.Card{All: []timerapi.Entry{{ID: "t", Of: 10 * time.Second, Left: 1100 * time.Millisecond}}})
	if d.Times[0].Total != 10 || d.Times[0].Seconds != 2 {
		t.Fatal("duration")
	}
	e := d
	e.Times[0].Seconds--
	a, b := glass.Model{Page: "alarms", Day: &d}, glass.Model{Page: "alarms", Day: &e}
	if !samePresentation(a, b) {
		t.Fatal("invisible update")
	}
	a.Page, b.Page = "clock", "clock"
	if samePresentation(a, b) {
		t.Fatal("missing progress")
	}
}
func TestTimepieceLocalNext(t *testing.T) {
	loc, err := time.LoadLocation("America/Chicago")
	if err != nil {
		t.Fatal(err)
	}
	a := alarmapi.Alarm{Hour: 7, Days: []time.Weekday{time.Sunday}}
	for _, tc := range []struct {
		month      time.Month
		day, hours int
	}{{time.March, 7, 23}, {time.October, 31, 25}} {
		start := time.Date(2026, tc.month, tc.day, 7, 0, 0, 0, loc)
		next := a.Next(start)
		if next.Hour() != 7 || next.Sub(start) != time.Duration(tc.hours)*time.Hour {
			t.Fatal(next)
		}
	}
	a.Hour = 0
	a.Days = nil
	if next := a.Next(time.Date(2026, 12, 31, 23, 59, 0, 0, loc)); next.Year() != 2027 || next.Hour() != 0 {
		t.Fatal(next)
	}
}
