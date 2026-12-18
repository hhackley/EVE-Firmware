//go:build linux && tsv01_pilot && payload && eve_native && !eve_glass_primary

package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/kitchen"
	"github.com/ygelfand/LANovo/internal/terminal"
)

type localCommand struct {
	ctx context.Context
	cmd terminal.VoiceAction
	ack chan bool
}

type countdown struct {
	alarm glass.Wake
	item  glass.Countdown
	end   time.Time
	last  time.Time
}

func (n *nativePanel) addTimer(now time.Time, seconds int, label string) bool {
	if len(n.clocks) >= 24 || seconds < 1 || seconds > 86400 {
		return false
	}
	item := glass.Countdown{ID: fmt.Sprint(now.UnixNano()), Name: label, Total: seconds, Seconds: seconds}
	n.clocks = append(n.clocks, countdown{item: item, end: now.Add(time.Duration(seconds) * time.Second)})
	return true
}

func (n *nativePanel) timerAction(m *glass.Model, action string) {
	now := time.Now()
	before := slices.Clone(n.clocks)
	defer func() {
		if !n.persist() {
			n.clocks = before
			m.Tools.Hint = "Timer changed or unavailable"
		}
	}()
	switch action {
	case "Save alarm", "Delete alarm", "Toggle alarm", "Snooze", "Dismiss alarm":
		n.alarmAction(m, action, now)
		return
	}
	if action == "Start timer" {
		m.Tools.Pending = false
		if n.addTimer(now, m.Tools.Duration, m.Tools.TimerLabel) {
			m.Apply("Back")
		} else {
			m.Tools.Hint = "Timer unavailable"
		}
		return
	}
	for i := len(n.clocks) - 1; i >= 0; i-- {
		t := &n.clocks[i]
		if action == "Stop timers" {
			if t.alarm.ID == "" && !t.item.Paused && !now.Before(t.end) {
				n.clocks = append(n.clocks[:i], n.clocks[i+1:]...)
			}
			continue
		}
		if t.item.ID != m.Tools.Timer.ID {
			continue
		}
		switch action {
		case "Cancel timer":
			n.clocks = append(n.clocks[:i], n.clocks[i+1:]...)
			m.Apply("Back")
		case "Pause":
			t.item.Paused = true
		case "Resume":
			if t.item.Paused {
				t.item.Paused = false
				t.end = now.Add(time.Duration(t.item.Seconds) * time.Second)
			}
		}
		return
	}
}

func (n *nativePanel) tickClocks(now time.Time, d *glass.Daily, m *glass.Model) {
	select {
	case q := <-n.commands:
		accepted := false
		if q.ctx.Err() == nil && m.Voice && !m.Muted {
			if q.cmd.Clock != nil {
				accepted = n.change(*q.cmd.Clock, now)
			} else if q.cmd.Timer > 0 {
				accepted = n.addTimer(now, q.cmd.Timer, "Kitchen timer")
				if accepted && !n.persist() {
					n.clocks = n.clocks[:len(n.clocks)-1]
					accepted = false
				}
			} else if n.home.video != nil && (m.Page == "" || m.Page == "Conversation") {
				for i, c := range n.home.video.rows {
					if c.ID == q.cmd.Camera && !c.Offline {
						m.Cancel()
						m.Apply("Apps")
						m.Apply("cameras")
						m.Apply(fmt.Sprintf("camera/%d", i+1))
						m.Apply("watch")
						accepted = m.Viewer.State == "Opening"
						break
					}
				}
			}
		}
		q.ack <- accepted
	default:
	}
	d.Connected = true
	var next time.Time
	audible := false
	for i := range n.clocks {
		t := &n.clocks[i]
		alarm := t.alarm.ID != ""
		if alarm {
			d.Alarms[d.AlarmCount] = t.alarm
			d.AlarmCount++
			if !t.alarm.Enabled {
				continue
			}
			if now.Before(t.end) && (next.IsZero() || t.end.Before(next)) {
				next = t.end
				d.NextID, d.NextName, d.Upcoming = t.item.ID, t.item.Name, next.In(n.location).Format("Mon 3:04 PM")
			}
		}
		if !t.item.Paused {
			t.item.Seconds = max(0, int((t.end.Sub(now)+time.Second-1)/time.Second))
		}
		if t.item.Seconds == 0 {
			if !audible && !n.chat.running.Load() && now.Sub(t.last) > 3*time.Second && now.Sub(t.end) < time.Minute && t.alarm.Volume != "silent" {
				t.last = now
				audible = true
				n.tone()
			}
			if !d.TimerRinging && !d.AlarmRinging {
				if alarm {
					d.AlarmRinging = true
					d.Ring = t.alarm
				} else {
					d.TimerRinging, d.TimerName, d.TimerKey = true, t.item.Name, t.item.ID
				}
				n.hotword.stop()
				n.asleep.Store(false)
			}
			continue
		}
		if alarm {
			continue
		}
		d.Times[d.Count] = t.item
		d.Count++
		if t.item.ID == m.Tools.Timer.ID {
			m.Tools.Timer = t.item
		}
	}
}

type storedClock struct {
	Item  glass.Countdown
	End   time.Time
	Alarm glass.Wake
}
type schedule struct {
	Items []storedClock
	Seen  []string
}

func (n *nativePanel) restore() {
	var s schedule
	if kitchen.Read(n.clockFile, &s) && len(s.Items) <= 24 && len(s.Seen) <= 64 {
		n.seen = s.Seen
		for _, v := range s.Items {
			n.clocks = append(n.clocks, countdown{item: v.Item, end: v.End, alarm: v.Alarm})
		}
	}
	n.snapshot()
}

func (n *nativePanel) persist() bool {
	s := schedule{Seen: n.seen}
	for _, t := range n.clocks {
		s.Items = append(s.Items, storedClock{t.item, t.end, t.alarm})
	}
	if n.clockFile != "" && kitchen.Save(n.clockFile, s) != nil {
		return false
	}
	n.snapshot()
	return true
}

func (n *nativePanel) snapshot() {
	items := []terminal.ClockAction{}
	for _, t := range n.clocks {
		a := terminal.ClockAction{ID: t.item.ID, Kind: "timer", Name: t.item.Name, End: t.end.Unix()}
		if t.alarm.ID != "" {
			if !t.alarm.Enabled {
				continue
			}
			a.Kind = "alarm"
		}
		if t.item.Paused {
			a.Paused = t.item.Seconds
		}
		items = append(items, a)
	}
	raw, _ := json.Marshal(items)
	h := base64.StdEncoding.EncodeToString(raw)
	n.saved.Store(&h)
}
func (n *nativePanel) clockHeader() string {
	if v := n.saved.Load(); v != nil {
		return *v
	}
	return "W10="
}

func (n *nativePanel) change(a terminal.ClockAction, now time.Time) bool {
	if a.ID == "" || len(a.ID) > 40 || len([]rune(a.Name)) > 48 || a.Kind != "alarm" && a.Kind != "timer" {
		return false
	}
	before, seen := slices.Clone(n.clocks), slices.Clone(n.seen)
	end := time.Unix(a.End, 0)
	index := slices.IndexFunc(n.clocks, func(t countdown) bool { return t.item.ID == a.ID })
	if a.Op == "create" {
		for _, existing := range n.clocks {
			sameKind := (existing.alarm.ID != "") == (a.Kind == "alarm")
			if sameKind && existing.item.Name == a.Name && !existing.item.Paused && existing.end.Sub(end).Abs() <= 3*time.Second {
				return false
			}
		}
		if index >= 0 || slices.Contains(n.seen, a.ID) || len(n.clocks) >= 24 || !end.After(now) || end.Sub(now) > 366*24*time.Hour {
			return false
		}
		sec := int((end.Sub(now) + time.Second - 1) / time.Second)
		t := countdown{item: glass.Countdown{ID: a.ID, Name: a.Name, Total: sec, Seconds: sec}, end: end}
		if a.Kind == "alarm" {
			wall := end.In(n.location)
			t.alarm = glass.Wake{ID: a.ID, Name: a.Name, Enabled: true, Hour: wall.Hour(), Minute: wall.Minute(), Snooze: 9, Volume: "gentle", Sound: "timer"}
		} else if sec > 86400 {
			return false
		}
		n.clocks = append(n.clocks, t)
		n.seen = append(n.seen, a.ID)
		if len(n.seen) > 64 {
			n.seen = n.seen[1:]
		}
	} else {
		if index < 0 {
			return false
		}
		t := &n.clocks[index]
		if (t.alarm.ID != "") != (a.Kind == "alarm") {
			return false
		}
		switch a.Op {
		case "snooze":
			if a.Kind != "alarm" || now.Before(t.end) || !end.After(now) || end.Sub(now) > time.Hour {
				return false
			}
			t.end = end
			t.alarm.Snoozed = end.In(n.location).Format("3:04 PM")
		case "dismiss", "cancel":
			if a.Op == "dismiss" && (now.Before(t.end) || t.item.Paused) {
				return false
			}
			if a.Op == "dismiss" && t.alarm.Days != 0 {
				t.end = nextAlarm(now, n.location, t.alarm)
				t.alarm.Snoozed = ""
			} else {
				n.clocks = slices.Delete(n.clocks, index, index+1)
			}
		default:
			return false
		}
	}
	if !n.persist() {
		n.clocks, n.seen = before, seen
		return false
	}
	return true
}

func nextAlarm(now time.Time, loc *time.Location, a glass.Wake) time.Time {
	for i := 0; i <= 14; i++ {
		d := now.In(loc).AddDate(0, 0, i)
		t := time.Date(d.Year(), d.Month(), d.Day(), a.Hour, a.Minute, 0, 0, loc)
		if t.After(now) && t.Hour() == a.Hour && (a.Days == 0 || a.Days&(1<<t.Weekday()) != 0) {
			return t
		}
	}
	return time.Time{}
}

func (n *nativePanel) alarmAction(m *glass.Model, action string, now time.Time) {
	a := m.Tools.Draft
	if action == "Dismiss alarm" || action == "Snooze" {
		a = m.Day.Ring
	}
	if action == "Toggle alarm" {
		a.Enabled = !a.Enabled
	}
	if a.ID == "" && action == "Save alarm" && len(n.clocks) < 24 {
		a.ID = fmt.Sprint(now.UnixNano())
		n.clocks = append(n.clocks, countdown{item: glass.Countdown{ID: a.ID}})
	}
	for i := range n.clocks {
		t := &n.clocks[i]
		if t.item.ID != a.ID {
			continue
		}
		switch action {
		case "Snooze":
			t.end = now.Add(time.Duration(a.Snooze) * time.Minute)
			t.alarm.Snoozed = t.end.In(n.location).Format("3:04 PM")
		case "Delete alarm", "Dismiss alarm":
			if action == "Dismiss alarm" && a.Days != 0 {
				t.end = nextAlarm(now, n.location, a)
				t.alarm.Snoozed = ""
			} else {
				n.clocks = slices.Delete(n.clocks, i, i+1)
			}
		default:
			a.Snoozed = ""
			t.alarm = a
			t.item.Name = a.Name
			t.end = nextAlarm(now, n.location, a)
		}
		if action == "Save alarm" || action == "Delete alarm" {
			m.Apply("Back")
		}
		return
	}
	m.Tools.Hint = "Alarm changed or could not be saved"
}
