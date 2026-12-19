package glass

import (
	"fmt"
	"testing"
	"time"
)

func TestDailyTouchPaths(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		d := Daily{ClockValid: true, Connected: true}
		d.Weather.DayCount = 1
		d.Weather.Days[0] = ForecastDay{Date: "Fri 18", High: "43 F", Low: "29 F"}
		d.Weather.WarningID = "one"
		d.Weather.Warning = "Test hazard"
		m := Model{Portrait: portrait}
		m.ObserveDay(&d, instant)
		var v View
		tap := func(a string) string {
			t.Helper()
			v.Draw(m, instant)
			if !findTap(&v, a) {
				t.Fatalf("portrait=%v %s/%s missing %q", portrait, m.Page, m.Nav.route(), a)
			}
			return m.Apply(a)
		}
		for _, a := range []string{"Apps", "weather", "Daily forecast", "Back", "Radar", "Back", "Warning", "Dismiss warning", "Back", "Back", "Weather settings", "Weather entity", "Forecast entity", "Back", "Home", "Apps", "clock", "Clock settings", "Time format", "Time zone", "Idle display", "Home", "Apps", "timers", "New timer", "Minute +", "Second +"} {
			tap(a)
		}
		if m.Tools.Duration != 361 || tap("Start timer") != "Start timer" || m.Apply("Start timer") != "" {
			t.Fatal("start or duplicate")
		}
		tap("Home")
		tap("Apps")
		tap("alarms")
		tap("New alarm")
		tap("Hour -")
		tap("Repeat")
		tap("day/1")
		tap("day/5")
		tap("Back")
		if m.Tools.Draft.Repeat() != "Mon Fri" || m.Tools.Draft.Hour != 6 || tap("Save alarm") != "Save alarm" {
			t.Fatal("draft")
		}
	}
}
func TestDailyNotificationsAndPriority(t *testing.T) {
	d := Daily{Weather: Conditions{WarningID: "w", Warning: "Wind"}, SyntheticMessage: true, MessageID: "m", MessageTitle: "Update"}
	m := Model{Page: "weather", Phase: "Listening", Voice: true, Known: true}
	m.ObserveDay(&d, instant)
	m.ObserveDay(&d, instant)
	if m.Tools.Inbox.count != 2 || m.alerting() || findTap(Render(m, instant), "Snooze") {
		t.Fatal("duplicate or interruption")
	}
	m.Apply("Notifications")
	for _, step := range []struct{ a, s string }{{"View/2.1", "Viewed"}, {"Back", "Viewed"}, {"Ack/2.1", "Acknowledged"}, {"Dismiss/2.1", "Dismissed"}} {
		m.Apply(step.a)
		m.ObserveDay(&d, instant)
		if got := m.Tools.Inbox.items[0].state(); got != step.s {
			t.Fatalf("%s %s", step.a, got)
		}
	}
	if m.Day.Weather.WarningID != "w" {
		t.Fatal("cleared underlying warning")
	}
	d.Weather = Conditions{}
	m.ObserveDay(&d, instant)
	if !m.Tools.Inbox.items[0].resolved {
		t.Fatal("unresolved")
	}
	d.TimerRinging = true
	d.TimerKey = "a"
	d.AlarmRinging = true
	d.Ring = Wake{ID: "w", Snooze: 9}
	m.ObserveDay(&d, instant)
	if !findTap(Render(m, instant), "Snooze") || m.Apply("Snooze") != "Snooze" {
		t.Fatal("alarm priority")
	}
	m.Observe(Line{ID: "c", State: "talking"})
	if m.Apply("Snooze") != "" || m.Apply("End") != "End" {
		t.Fatal("call priority")
	}
	m.Observe(Line{})
	m.Apply("Done")
	d.AlarmRinging = false
	m.ObserveDay(&d, instant)
	if m.Apply("Stop timers") != "Stop timers" {
		t.Fatal("completion hidden")
	}
	d.TimerRinging = false
	m.ObserveDay(&d, instant)
	if m.Page != "Notifications" || m.Phase != "Listening" {
		t.Fatal("route or voice lost")
	}
	for i := range 30 {
		d.MessageID = fmt.Sprint(i)
		m.ObserveDay(&d, instant)
	}
	if m.Tools.Inbox.count != 24 {
		t.Fatal("unbounded")
	}
}
func TestDailyLocalClockAndRollover(t *testing.T) {
	d := Daily{ClockValid: true}
	m := Model{Day: &d}
	now := time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC)
	if s, date := m.localTime(now); s != "11:59 PM" || date != "Thursday, December 31" {
		t.Fatal(s, date)
	}
	d.Hours24 = true
	now = now.Add(time.Second)
	if s, date := m.localTime(now); s != "00:00" || date != "Friday, January 1" {
		t.Fatal(s, date)
	}
	if s, _ := m.localTime(now.In(time.FixedZone("West", -6*3600))); s != "18:00" {
		t.Fatal(s)
	}
	d.ClockValid = false
	if s, _ := m.localTime(now); s != "--:--" {
		t.Fatal("invalid time")
	}
}
func TestDailyCancellationAndRestoration(t *testing.T) {
	d := Daily{Connected: true, Count: 1, Weather: Conditions{DayCount: 1}}
	d.Weather.Days[0] = ForecastDay{Date: "Fri 18", High: "43 F", Low: "29 F"}
	d.Times[0] = Countdown{ID: "t", Name: "Pasta", Seconds: 61}
	m := Model{Page: "timers", Day: &d}
	m.Apply("timer/0")
	m.Apply("Cancel timer")
	if m.Apply("Back") != "" || m.Nav.route() != "Timer" {
		t.Fatal("escape")
	}
	m.Apply("Cancel timer")
	if m.Apply("Confirm") != "Cancel timer" {
		t.Fatal("did not dispatch")
	}
	m.Apply("Home")
	m.Apply("weather")
	d.TimerRinging = true
	m.ObserveDay(&d, instant)
	if !findTap(Render(m, instant), "Stop timers") {
		t.Fatal("completion")
	}
	d.TimerRinging = false
	m.ObserveDay(&d, instant)
	if m.Page != "weather" || !findTap(Render(m, instant), "Daily forecast") {
		t.Fatal("return")
	}
}
func TestDailyDrawerReturnsToDraft(t *testing.T) {
	m := Model{Day: &Daily{}, Page: "alarms"}
	for _, a := range []string{"New alarm", "Minute +", "Notifications", "Back"} {
		m.Apply(a)
	}
	if m.Page != "alarms" || m.Nav.route() != "New alarm" || m.Tools.Draft.Minute != 1 {
		t.Fatal("draft lost")
	}
}
