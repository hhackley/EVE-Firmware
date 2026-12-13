//go:build eve_synthetic

package gui

import (
	"context"
	"crypto/sha256"
	"fmt"
	"github.com/ygelfand/LANovo/internal/feature/apps"
	shared "github.com/ygelfand/libcountertop/pkg/display/shell"
	"image"
	"math"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ygelfand/LANovo/internal/config"
	"github.com/ygelfand/LANovo/internal/feature/alarm"
	"github.com/ygelfand/LANovo/internal/feature/alerts"
	"github.com/ygelfand/LANovo/internal/feature/assistant"
	"github.com/ygelfand/LANovo/internal/feature/clock"
	"github.com/ygelfand/LANovo/internal/feature/dashboard"
	ha "github.com/ygelfand/LANovo/internal/feature/homeassistant"
	"github.com/ygelfand/LANovo/internal/feature/lock"
	"github.com/ygelfand/LANovo/internal/feature/message"
	"github.com/ygelfand/LANovo/internal/feature/nws"
	"github.com/ygelfand/LANovo/internal/feature/radar"
	"github.com/ygelfand/LANovo/internal/feature/settings"
	"github.com/ygelfand/LANovo/internal/feature/shell"
	"github.com/ygelfand/LANovo/internal/feature/states"
	"github.com/ygelfand/LANovo/internal/feature/timer"
	"github.com/ygelfand/LANovo/internal/feature/weather"
	"github.com/ygelfand/LANovo/internal/glass"
	alarmapi "github.com/ygelfand/libcountertop/pkg/assistant/alarm"
	timerapi "github.com/ygelfand/libcountertop/pkg/assistant/timer"
	"github.com/ygelfand/libcountertop/pkg/display/alarms"
	"github.com/ygelfand/libcountertop/pkg/homeassistant"
	weatherapi "github.com/ygelfand/libcountertop/pkg/homeassistant/weather"
	radarapi "github.com/ygelfand/libcountertop/pkg/radar"
	"github.com/ygelfand/libcountertop/pkg/say"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

func number(n *float64, unit string) string {
	if n == nil || math.IsNaN(*n) || math.IsInf(*n, 0) {
		return ""
	}
	return fmt.Sprintf("%.0f%s", *n, strings.ReplaceAll(unit, "°", " "))
}
func conditions(r weatherapi.Reading, days []weatherapi.Day) glass.Conditions {
	c := glass.Conditions{Title: strings.ReplaceAll(r.Condition, "-", " "), Temperature: number(r.Temperature, r.Unit), Humidity: number(r.Humidity, "%"), Feels: number(r.Feels, r.Unit), Wind: number(r.Wind, " "+r.WindUnit)}
	for _, f := range days {
		if c.DayCount == len(c.Days) {
			break
		}
		c.Days[c.DayCount] = glass.ForecastDay{Date: f.Date.Format("Mon 2"), Condition: strings.ReplaceAll(f.Condition, "-", " "), High: number(f.High, ""), Low: number(f.Low, "")}
		c.DayCount++
	}
	return c
}
func asWake(a alarmapi.Alarm) glass.Wake {
	w := glass.Wake{ID: a.ID, Name: a.Name, Hour: a.Hour, Minute: a.Minute, Enabled: a.On, Volume: string(a.Volume), Sound: string(a.Sound), Snooze: int(a.Snooze / time.Minute)}
	for _, day := range a.Days {
		w.Days |= 1 << day
	}
	return w
}
func applyDraft(a alarmapi.Alarm, d glass.Wake) alarmapi.Alarm {
	a.Name = d.Name
	a.Hour, a.Minute, a.On = d.Hour, d.Minute, d.Enabled
	a.Volume = alarmapi.Volume(d.Volume)
	if a.Volume == alarmapi.VolumeGentle && a.Ramp < alarmapi.MinRamp {
		a.Ramp = time.Minute
	}
	a.Snooze = time.Duration(d.Snooze) * time.Minute
	a.Days = nil
	for i := range 7 {
		if d.Days&(1<<i) != 0 {
			a.Days = append(a.Days, time.Weekday(i))
		}
	}
	return a
}
func times(d *glass.Daily, card timerapi.Card) {
	d.TimerRinging = card.Ringing
	for _, e := range card.All {
		if e.Done {
			d.TimerKey += "|" + e.ID
			if d.TimerName != "" {
				d.TimerName += ", "
			}
			d.TimerName += e.Name
			continue
		}
		if d.Count < len(d.Times) {
			d.Times[d.Count] = glass.Countdown{ID: e.ID, Total: max(0, int(math.Ceil(e.Of.Seconds()))), Name: e.Name, Seconds: max(0, int(math.Ceil(e.Left.Seconds()))), Paused: e.Paused, Failed: e.Failed}
			d.Count++
		}
	}
}

type dailySource struct {
	value        atomic.Pointer[glass.Daily]
	radar        atomic.Bool
	reported     atomic.Int64
	entity       string
	unsubscribe  func()
	offlineSince int64
}

func (s *dailySource) conditions(connected bool, cfg schema.Weather) glass.Conditions {
	w := weather.Get()
	if cfg.Entity != s.entity {
		if s.unsubscribe != nil {
			s.unsubscribe()
			s.unsubscribe = nil
		}
		s.entity = cfg.Entity
		s.reported.Store(0)
		if s.entity != "" {
			s.unsubscribe = states.Get().Follow(s.entity, "").Reported.Listen(func(string) { s.reported.Store(time.Now().UnixNano()) })
		}
	}
	var c glass.Conditions
	if config.Get().Home.Enabled {
		if !connected {
			s.offlineSince = time.Now().UnixNano()
		}
		r, known := w.Now()
		var days []weatherapi.Day
		if connected {
			days = w.Daily()
		}
		c = conditions(r, days)
		c.State = readingState(connected, known, r.Condition, s.reported.Load(), s.offlineSince)
		if c.State == "Unavailable" || c.State == "Disconnected" {
			c.Title, c.Temperature, c.Feels, c.Wind, c.Humidity = "", "", "", "", ""
		}
		if c.State == "Unavailable" && !known && connected {
			_, err, loaded := w.Offered()
			if !loaded && err == nil && cfg.Entity == "" {
				c.State = "Loading"
			}
		}
	} else {
		c.State = "Unavailable"
	}
	c.Entity = w.Title(cfg.Entity)
	c.Forecast = w.Title(w.ForecastEntity())
	c.Alerts = cfg.Alerts
	if a, ok := nws.Get().Current(); ok && (a.Expires.IsZero() || time.Now().Before(a.Expires)) {
		c.WarningID, c.Warning, c.Headline, c.Instruction, c.Area = a.ID, a.Event, a.Headline, a.Instruction, a.Area
		if c.Instruction == "" {
			c.Instruction = a.Description
		}
	}
	if s.radar.Load() {
		req := radarapi.Request{Size: image.Pt(640, 360), Miles: cfg.RadarRange.Miles()}
		data, err, ok := radar.Get().Get(req)
		c.RadarStatus = "Loading radar"
		if err != nil {
			c.RadarStatus = "Radar unavailable"
		}
		if ok && len(data.Frames) > 0 && data.View.Size == req.Size {
			i := 0
			for j, f := range data.Frames {
				if !f.At.After(data.Now) {
					i = j
				}
			}
			f := data.Frames[i]
			c.Radar = f.Image
			c.Credit = say.T("radar.credit." + data.Credit)
			c.RadarStatus = fmt.Sprintf("%d mi   /   %s", data.Miles, f.At.Format("15:04 MST"))
			if err != nil {
				c.RadarStatus = "Stale   /   " + c.RadarStatus
			}
		}
	}
	return c
}
func (s *dailySource) read() glass.Daily {
	cfg := config.Get()
	d := glass.Daily{Zone: clock.Get().Zone(), ClockValid: clock.Get().Valid(), Hours24: cfg.Screen.Hours == schema.TwentyFourHour, Face: string(cfg.Clock.Face), Connected: ha.Get().Connected()}
	d.Weather = s.conditions(d.Connected && ha.Get().Access() == homeassistant.Allowed, cfg.Weather)
	times(&d, timer.Get().Now())
	format := "Mon 3:04 PM"
	if d.Hours24 {
		format = "Mon 15:04"
	}
	a := alarm.Get()
	if next, at, ok := a.Upcoming(); ok && d.ClockValid {
		d.Upcoming = at.Format(format)
		d.NextID = next.ID
		d.NextName = next.Name
	}
	if current, ok := a.Current(); ok {
		d.AlarmRinging = true
		d.Ring = asWake(current)
	}
	for _, al := range a.List() {
		if d.AlarmCount >= len(d.Alarms) {
			break
		}
		w := asWake(al)
		if at, ok := a.Snoozed(al.ID); ok {
			w.Snoozed = at.Format(format)
		}
		d.Alarms[d.AlarmCount] = w
		d.AlarmCount++
	}
	if msg, ok := message.Get().Current(); ok {
		// Do not copy free-form messages, images or actionable keys into history.
		d.MessageID = fmt.Sprintf("%x", messageKey(msg.Title, msg.Body, string(msg.Tone)))
		d.MessageTitle = "Device message"
		d.MessageBody = "Original message on the display"
		d.MessageUrgent = msg.Tone == schema.ToneAlert || msg.Tone == schema.ToneWarning
		if d.MessageUrgent {
			d.MessageTitle = "Device alert"
		}
	}
	return d
}
func messageKey(parts ...string) [32]byte { return sha256.Sum256([]byte(strings.Join(parts, "\x00"))) }

// The sampler is the sole publisher. Keep unchanged snapshots pointer-stable
// so neither idle minutes nor voice animation re-upload a full surface.
func (s *dailySource) run(ctx context.Context) {
	defer func() {
		if s.unsubscribe != nil {
			s.unsubscribe()
		}
	}()
	signal := make(chan struct{}, 1)
	wake := func() {
		select {
		case signal <- struct{}{}:
		default:
		}
	}
	unmsg := message.Get().Changed.Listen(func(bool) { wake() })
	defer unmsg()
	unt := timer.Get().Changed.Listen(func(timerapi.Card) { wake() })
	defer unt()
	una := alarm.Get().Changed.Listen(func(struct{}) { wake() })
	defer una()
	unpage := shell.Get().Changed.Listen(func(shared.Change) { wake() })
	defer unpage()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	wake()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-signal:
		}
		if !assistant.GlassVisible.Load() {
			continue
		}
		d := s.read()
		if old := s.value.Load(); old == nil || *old != d {
			s.value.Store(&d)
			shell.Get().Redraw()
		}
	}
}

type timerActions interface {
	Start(context.Context, string, time.Duration) error
	Pause(string)
	Resume(string)
	Cancel(string)
	Now() timerapi.Card
	Stop() bool
}

func timerAction(ctx context.Context, t timerActions, m glass.Model, a string) bool {
	if a == "Start timer" {
		return m.Day.Connected && m.Tools.Duration > 0 && m.Tools.Duration <= 86399 && t.Start(ctx, m.Tools.TimerLabel, time.Duration(m.Tools.Duration)*time.Second) == nil
	}
	var current glass.Daily
	times(&current, t.Now())
	if a == "Stop timers" {
		return current.TimerRinging && m.Day.TimerKey == current.TimerKey && t.Stop()
	}
	if !m.Day.Connected || m.Tools.WaitID != "" {
		return false
	}
	for _, r := range current.Times[:current.Count] {
		if r.ID == "" || r.ID != m.Tools.Timer.ID {
			continue
		}
		switch a {
		case "Pause":
			if r.Paused {
				return false
			}
			t.Pause(r.ID)
		case "Resume":
			if !r.Paused {
				return false
			}
			t.Resume(r.ID)
		case "Cancel timer":
			t.Cancel(r.ID)
		default:
			return false
		}
		return true
	}
	return false
}
func alarmAction(store *alarmapi.Alarms, m glass.Model, action string) bool {
	if action == "Snooze" || action == "Dismiss alarm" {
		current, ok := store.Current()
		if !ok || current.ID != m.Day.Ring.ID {
			return false
		}
		if action == "Snooze" {
			return store.Snooze()
		}
		return store.Stop()
	}
	a := alarmapi.Default()
	if id := m.Tools.Original.ID; id != "" {
		found := false
		for _, item := range store.List() {
			if item.ID == id {
				a = item
				found = true
				break
			}
		}
		old := m.Tools.Original
		old.Snoozed = ""
		if !found || asWake(a) != old {
			return false
		}
		switch action {
		case "Delete alarm":
			return store.Delete(id) == nil
		case "Toggle alarm":
			return store.Enable(id, !a.On) == nil
		}
	}
	if action != "Save alarm" {
		return false
	}
	_, err := store.Set(applyDraft(a, m.Tools.Draft))
	return err == nil
}

func (p *glassPage) dailyEffect(a string) bool {
	m := &p.model
	if m.Day == nil {
		return false
	}
	switch a {
	case "Start timer":
		if p.request != nil {
			return true
		}
		done := make(chan bool, 1)
		p.request = done
		p.requestDraft = m.Tools.TimerDraft
		before := *m
		go func() {
			ctx, cancel := context.WithTimeout(p.ctx, 10*time.Second)
			defer cancel()
			done <- timerAction(ctx, timer.Get(), before, a)
			shell.Get().Redraw()
		}()
	case "Pause", "Resume", "Cancel timer", "Stop timers":
		if !timerAction(p.ctx, timer.Get(), *m, a) {
			m.Tools.Hint = "Timer changed or unavailable"
		} else if a != "Stop timers" {
			m.WaitTimer(a, time.Now())
		}
	case "Save alarm", "Delete alarm", "Toggle alarm", "Dismiss alarm", "Snooze":
		if !alarmAction(alarm.Get(), *m, a) {
			m.Tools.Hint = "Alarm changed or could not be saved"
		} else if a == "Save alarm" || a == "Delete alarm" {
			m.Nav = glass.Navigation{}
		}
	case "Dismiss warning":
		if w, ok := nws.Get().Current(); ok && w.ID == m.Day.Weather.WarningID && w.ID == m.Nav.Selected {
			nws.Get().Dismiss(w)
			m.Nav = glass.Navigation{}
		}
	case "Alarm options":
		nav, draft := m.Nav, m.Tools.Draft
		id := m.Tools.Original.ID
		lock.Get().Gate().Open(func() {
			if shell.Get().Top() != p || p.reset.Load() || m.Page != "alarms" || m.Nav != nav || m.Tools.Draft != draft || id == "" || id != m.Tools.Original.ID {
				return
			}
			for _, al := range alarm.Get().List() {
				if al.ID == m.Tools.Original.ID {
					view := alarms.New(alarms.Options{Shell: shell.Get(), Alarms: alarm.Get(), Tones: alerts.Get().Tones})
					shell.Get().Push(view.Edit(al))
					m.Nav = glass.Navigation{}
					break
				}
			}
		})
	case "Timer options":
		if apps.Get().OpenNamed(schema.AppTimers) != nil {
			m.Tools.Hint = "Native timers unavailable"
		}
	case "Radar options":
		_ = apps.Get().OpenNamed(schema.AppRadar)
	case "Time format", "Weather alerts", "Weather entity", "Forecast entity", "Weather display", "Saver weather", "Time zone", "Clock face", "Idle display", "Alert sounds", "Refresh weather":
		page, nav := m.Page, m.Nav
		snapshot := m.Day
		lock.Get().Gate().Open(func() {
			if shell.Get().Top() != p || p.reset.Load() || (page == "clock" || page == "timers") && (m.Page != page || m.Nav != nav) {
				return
			}
			switch a {
			case "Time format":
				if (config.Get().Screen.Hours == schema.TwentyFourHour) != snapshot.Hours24 {
					return
				}
				format := schema.TwentyFourHour
				if snapshot.Hours24 {
					format = schema.TwelveHour
				}
				dashboard.Get().SetHours(format)
			case "Weather alerts":
				weather.Get().SetAlerts(!snapshot.Weather.Alerts)
			case "Refresh weather":
				weather.Get().Fetch()
			default:
				settings.OpenDaily(a)
			}
		})
	default:
		return false
	}
	return true
}

func readingState(connected, known bool, condition string, report, loss int64) string {
	valid := known && condition != "" && condition != "unknown" && condition != "unavailable"
	switch {
	case !connected && !valid:
		return "Disconnected"
	case !valid:
		return "Unavailable"
	case !connected || report < loss:
		return "Stale"
	default:
		return ""
	}
}
