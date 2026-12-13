package main

import (
	"github.com/ygelfand/LANovo/internal/glass"
	"image"
	"image/color"
	"math"
	"time"
)

// Synthetic reflectivity and grid. No geolocation, tile or forecast requests.
func radarFixture() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 640, 360))
	for y := range 360 {
		for x := range 640 {
			ink := color.NRGBA{206, 226, 213, 255}
			if x > 500+int(23*math.Sin(float64(y)/52)) {
				ink = color.NRGBA{155, 192, 236, 255}
			}
			if (x+2*y)%145 < 3 || (y-x/5+260)%91 < 3 {
				ink = color.NRGBA{249, 247, 232, 255}
			}
			u := float64(x+y/2) - 327 + 18*math.Sin(float64(y)/29)
			signal := math.Exp(-u*u/4800) * (.61 + .25*math.Sin(float64(y)/25) + .12*math.Cos(float64(x)/11) + .07*math.Sin(float64(x+y)/3))
			switch {
			case signal > .84:
				ink = color.NRGBA{237, 121, 80, 255}
			case signal > .68:
				ink = color.NRGBA{251, 208, 74, 255}
			case signal > .4:
				ink = color.NRGBA{74, 173, 130, 255}
			case signal > .21:
				ink = color.NRGBA{113, 202, 173, 255}
			}
			img.SetNRGBA(x, y, ink)
		}
	}
	return img
}
func sampleDay() (time.Time, glass.Daily) {
	now := time.Date(2026, 12, 12, 14, 36, 0, 0, time.FixedZone("CST", -21600))
	d := glass.Daily{ClockValid: true, Connected: true, Zone: "America/Chicago", Face: "Digital"}
	d.Weather = glass.Conditions{Title: "partly cloudy", Temperature: "68 F", Humidity: "54%", Feels: "67 F", Wind: "9 mph", Entity: "Garden station", Forecast: "Garden station", Alerts: true, DayCount: 5}
	copy(d.Weather.Days[:], []glass.ForecastDay{{Date: "Sat 12", Condition: "partly cloudy", High: "69", Low: "51"}, {Date: "Sun 13", Condition: "sunny", High: "71", Low: "55"}, {Date: "Mon 14", Condition: "rainy", High: "65", Low: "46"}, {Date: "Tue 15", Condition: "cloudy", High: "61", Low: "43"}, {Date: "Wed 16", Condition: "sunny", High: "61", Low: "40"}})
	return now, d
}

func weatherPreview() {
	now, d := sampleDay()
	for _, orientation := range []string{"landscape", "portrait"} {
		for _, state := range []string{"current", "daily", "warning", "stale", "unavailable"} {
			day := d
			a := &day.Weather
			switch state {
			case "warning":
				a.Title = "lightning rainy"
				a.WarningID = "fixture"
				a.Warning = "Test storm warning"
			case "stale":
				a.Title = "clear night"
				a.State = "Stale"
				a.DayCount = 0
				day.Connected = false
			case "unavailable":
				*a = glass.Conditions{State: "Unavailable"}
			}
			m := glass.Model{Portrait: orientation == "portrait", Reduced: true}
			m.ObserveDay(&day, now)
			m.Apply("Apps")
			m.Apply("weather")
			if state == "daily" {
				m.Apply("Daily forecast")
			}
			save(state+"-"+orientation, glass.Render(m, now).RGBA)
		}
	}
}

func daily() {
	now, d := sampleDay()
	manifest := collection{Fixture: "All times, rooms, settings, weather, events and radar pixels are synthetic. Renderer only. Native system overlays, native idle screens and hardware are outside these captures.", Animations: map[string][]string{}}
	thumbs := map[string]*image.RGBA{}
	var files []string
	type group struct {
		name        string
		first, last int
	}
	var groups []group
	start := 0
	finish := func(name string) { groups = append(groups, group{name, start, len(files)}); start = len(files) }
	route := func(d glass.Daily, actions ...string) glass.Model {
		m := glass.Model{Voice: true, Known: true, Line: glass.Line{Enabled: true}}
		m.Management.Config.Name = "Display 01"
		m.Management.Config.Room = "Studio"
		m.Management.State = "Connected"
		m.ObserveDay(&d, now)
		for _, a := range actions {
			m.Apply(a)
		}
		return m
	}
	snap := func(name, label string, m glass.Model) {
		img := glass.Render(m, now).RGBA
		save(name, img)
		files = append(files, name+".png")
		impl := "internal/glass/dayview.go"
		if m.Page == "" {
			impl += " + internal/glass/view.go"
		} else if m.Page == "Apps" {
			impl = "internal/glass/widgets.go"
		}
		if name == "Radar" {
			impl += " + cmd/eve-preview/daily.go radarFixture"
		}
		manifest.Screens = append(manifest.Screens, capture{name + ".png", label, m.Page, impl, img.Rect.Dx(), img.Rect.Dy()})
		thumbs[name] = scale(img, img.Rect.Dx()/2, img.Rect.Dy()/2)
	}
	timed := d
	timed.Count = 1
	timed.Times[0] = glass.Countdown{ID: "one", Name: "Pasta", Seconds: 294}
	wake := d
	wake.Upcoming = "Sun 7:00 AM"
	wake.AlarmCount = 2
	wake.Alarms[0] = glass.Wake{ID: "first", Name: "Morning", Hour: 7, Snooze: 9, Enabled: true, Volume: "gentle", Days: 127}
	wake.Alarms[1] = glass.Wake{ID: "second", Name: "Weekend", Hour: 8, Minute: 30, Days: 65, Volume: "static"}
	warn := d
	warn.Weather.WarningID = "w"
	warn.Weather.Warning = "Severe thunderstorm warning"
	warn.Weather.Headline = "Strong winds and hail possible until 3:20 PM"
	warn.Weather.Area = "Example County"
	warn.Weather.Instruction = "Synthetic weather bulletin for interface review. Strong winds and hail may move through the area this afternoon."
	snap("Home", "Weather widget", route(d))
	snap("HomeTimer", "Active timer", route(timed))
	snap("HomeAlarm", "Upcoming alarm", route(wake))
	snap("HomeWarning", "Warning indicator", route(warn))
	snap("Launcher", "Application launcher", route(d, "Apps"))
	snap("LauncherMore", "More applications", route(d, "Apps", "More apps"))
	finish("Home")
	snap("Weather", "Current conditions", route(d, "weather"))
	for _, s := range []struct{ name, condition, temp string }{{"Sunny", "sunny", "74 F"}, {"Cloudy", "cloudy", "61 F"}, {"Thunderstorms", "lightning rainy", "66 F"}, {"Snow", "snowy", "-4 C"}} {
		f := d
		f.Weather.Title = s.condition
		f.Weather.Temperature = s.temp
		f.Weather.Feels = ""
		if s.name == "Snow" {
			f.Weather.Wind = "10 km/h"
		}
		snap(s.name, s.name, route(f, "weather"))
	}
	snap("Forecast", "Daily forecast", route(d, "weather", "Daily forecast"))
	r := d
	r.Weather.Radar = radarFixture()
	r.Weather.Credit = "Synthetic radar fixture"
	r.Weather.RadarStatus = "200 mi   /   14:30 CST"
	snap("Radar", "Radar / synthetic", route(r, "weather", "Radar"))
	snap("Warning", "Warning detail", route(warn, "weather", "Warning"))
	snap("WeatherSettings", "Weather settings", route(d, "weather", "Weather settings"))
	for _, state := range []string{"Loading", "Unavailable", "Stale", "Disconnected"} {
		f := d
		if state != "Stale" {
			f.Weather = glass.Conditions{}
		}
		f.Weather.State = state
		snap("Weather"+state, state, route(f, "weather"))
	}
	finish("Weather")
	snap("Clock12", "Clock / 12 hour", route(d, "clock"))
	h24 := d
	h24.Hours24 = true
	snap("Clock24", "Clock / 24 hour", route(h24, "clock"))
	snap("ClockSettings", "Clock preferences", route(d, "clock", "Clock settings"))
	invalid := d
	invalid.ClockValid = false
	snap("ClockWaiting", "Waiting for system time", route(invalid, "clock"))
	finish("Clock")
	snap("Timers", "Timer landing", route(d, "timers"))
	snap("TimerCreate", "Timer creation", route(d, "timers", "New timer"))
	snap("TimerActive", "Active countdown", route(timed, "timers", "timer/0"))
	paused := timed
	paused.Times[0].Paused = true
	snap("TimerPaused", "Paused timer", route(paused, "timers", "timer/0"))
	many := timed
	many.Count = 2
	many.Times[1] = glass.Countdown{ID: "two", Name: "Tea", Seconds: 98, Paused: true}
	snap("TimerMultiple", "Multiple timers", route(many, "timers"))
	snap("TimerCancel", "Cancel confirmation", route(timed, "timers", "timer/0", "Cancel timer"))
	ring := d
	ring.TimerRinging = true
	ring.TimerKey = "one"
	ring.TimerName = "Pasta"
	complete := route(timed, "timers", "timer/0")
	complete.ObserveDay(&ring, now)
	snap("TimerComplete", "Timer complete", complete)
	offline := d
	offline.Connected = false
	snap("TimersOffline", "Timer service offline", route(offline, "timers"))
	finish("Timers")
	snap("Alarms", "Enabled and disabled", route(wake, "alarms"))
	snap("AlarmCreate", "Create alarm", route(d, "alarms", "New alarm"))
	snap("AlarmEdit", "Edit alarm", route(wake, "alarms", "alarm/0"))
	snap("AlarmRepeat", "Recurring weekdays", route(wake, "alarms", "alarm/0", "Repeat", "day/0", "day/6"))
	snap("AlarmDelete", "Delete confirmation", route(wake, "alarms", "alarm/0", "Delete alarm"))
	ringing := wake
	ringing.AlarmRinging = true
	ringing.Ring = wake.Alarms[0]
	al := route(wake, "alarms")
	al.ObserveDay(&ringing, now)
	snap("AlarmActive", "Snooze or dismiss", al)
	snoozed := wake
	snoozed.Alarms[0].Snoozed = "Sun 7:09 AM"
	snoozed.Upcoming = snoozed.Alarms[0].Snoozed
	al.ObserveDay(&snoozed, now)
	snap("Snoozed", "Snoozed", al)
	al.ObserveDay(&wake, now)
	snap("AlarmDismissed", "After dismissal", al)
	finish("Alarms")
	snap("DrawerEmpty", "Empty drawer", route(d, "Notifications"))
	inbox := route(warn, "Notifications")
	snap("NotificationWeather", "Weather warning", inbox)
	inbox.Apply("View/1.1")
	snap("Viewed", "Viewed warning", inbox)
	inbox.Apply("Back")
	inbox.Apply("Ack/1.1")
	snap("Acknowledged", "Local acknowledgment", inbox)
	inbox.Apply("Dismiss/1.1")
	snap("Dismissed", "Dismissed warning", inbox)
	inbox.ObserveDay(&d, now)
	snap("Resolved", "Resolved condition", inbox)
	complete.ObserveDay(&d, now)
	complete.Apply("Notifications")
	snap("NotificationTimer", "Timer completion record", complete)
	al.Apply("Notifications")
	snap("NotificationAlarm", "Alarm record", al)
	multi := route(warn, "Notifications")
	events := warn
	events.SyntheticMessage = true
	events.MessageID = "device"
	events.MessageTitle = "Device message"
	events.MessageBody = "Original message on the display"
	events.TimerRinging = true
	events.TimerName = "Tea"
	multi.ObserveDay(&events, now)
	events.TimerRinging = false
	multi.ObserveDay(&events, now)
	snap("Notifications", "Multiple events", multi)
	overlay := route(d, "weather")
	overlay.ObserveDay(&ring, now)
	snap("Overlay", "Timer over weather", overlay)
	finish("Notifications")
	for _, s := range []struct {
		name string
		m    glass.Model
	}{{"Launcher", route(d, "Apps")}, {"Weather", route(d, "weather")}, {"Forecast", route(d, "weather", "Daily forecast")}, {"Radar", route(r, "weather", "Radar")}, {"Clock", route(d, "clock")}, {"Timers", route(many, "timers")}, {"TimerCreate", route(d, "timers", "New timer")}, {"AlarmEdit", route(wake, "alarms", "alarm/0")}, {"Alarms", route(wake, "alarms")}, {"Notifications", multi}, {"Overlay", overlay}} {
		s.m.Portrait = true
		snap("Portrait"+s.name, s.name+" / portrait", s.m)
	}
	finish("Portrait")
	bundle("EVE-P2.2.zip", files, manifest, thumbs, func(sheet sheetWriter, animate gifWriter) {
		for _, g := range groups {
			if g.name == "Portrait" {
				sheet("Contact"+g.name, g.first, g.last, 4, 424, 700)
			} else {
				sheet("Contact"+g.name, g.first, g.last, 3, 664, 460)
			}
		}
		animate("WeatherTour", "Home", "Weather", "Forecast", "Weather", "Radar", "WeatherSettings")
		animate("TimerTour", "Timers", "TimerCreate", "TimerActive", "TimerPaused", "TimerActive", "TimerComplete", "NotificationTimer")
		animate("AlarmTour", "Alarms", "AlarmEdit", "AlarmRepeat", "AlarmActive", "Snoozed", "NotificationAlarm")
		animate("NotificationTour", "HomeWarning", "NotificationWeather", "Viewed", "Acknowledged", "Dismissed", "Resolved")
	})
}
