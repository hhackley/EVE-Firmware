//go:build linux && tsv01_pilot && payload && (eve_synthetic || eve_native) && !eve_glass_primary

package glass

import (
	"fmt"
	"image"
	"strconv"
	"sync"
	"time"
)

const TimeCharacters = "0123456789:APM- "
const TimeGlyphWidth, TimeGlyphHeight = 86, 100

var timeAtlas = sync.OnceValue(func() *image.RGBA {
	const size = 78
	img := image.NewRGBA(rect(0, 0, (len(TimeCharacters)+1)*TimeGlyphWidth, TimeGlyphHeight))
	v := View{canvas: canvas{img}}
	for i, ch := range TimeCharacters {
		label(&v, i*TimeGlyphWidth+TimeGlyphWidth/2, TimeGlyphHeight/2, size, TimeGlyphWidth, true, true, softInk, string(ch))
	}
	v.box(len(TimeCharacters)*TimeGlyphWidth, 0, 8, 8, 0, softInk, 1, false)
	v.box(len(TimeCharacters)*TimeGlyphWidth, 8, 8, 8, 0, violet, 1, false)
	return img
})

func TimeAtlas() *image.RGBA { return timeAtlas() }

func appRegions(portrait bool) (heading, primary, secondary image.Rectangle) {
	if portrait {
		return rect(28, 108, 744, 74), rect(28, 200, 744, 500), rect(28, 720, 744, 426)
	}
	return rect(32, 108, 1216, 74), rect(32, 200, 760, 480), rect(812, 200, 436, 480)
}

func (s *softScene) timepiece(v *View, now time.Time) {
	m := s.m
	d, t := m.Day, m.Tools
	heading, primary, side := appRegions(m.Portrait)
	route := m.Nav.route()
	if route == "" {
		s.layer(heading, m.Page, func(v *View) {
			label(v, heading.Min.X, heading.Min.Y+31, 45, heading.Dx()-398, true, false, softInk, appTimeTitle(m.Page))
			for i, tab := range []string{"clock", "timers", "alarms"} {
				softChip(v, rect(heading.Max.X-356+i*119, heading.Min.Y+9, 111, 53), appTimeTitle(tab), "show/"+tab, 21, m.Page == tab)
			}
		})
	} else {
		s.appHeading(heading, route, t.Hint, "", "")
	}
	switch {
	case m.Page == "clock" && route == "Clock settings":
		s.clockPreferences(primary, side)
	case m.Page == "clock":
		s.clockDisplay(v, primary, side, now)
	case route == "New timer" || route == "New alarm" || route == "Edit alarm":
		s.timeEditor(primary, side)
	case route == "Repeat":
		s.layer(primary, t.Draft.Days, func(v *View) {
			x, y, w := primary.Min.X+22, primary.Min.Y+25, primary.Dx()-49
			softSolidCard(v, primary, softLavender)
			label(v, x, y+23, 33, w, true, false, softInk, "Repeat on")
			label(v, x, y+62, 23, w, false, false, softNav, t.Draft.Repeat())
			step := (w + 10) / 4
			for i, name := range weekday {
				softChip(v, rect(x+i%4*step, y+106+i/4*81, step-10, 64), name, "day/"+strconv.Itoa(i), 25, t.Draft.Days&(1<<i) != 0)
			}
			softChip(v, rect(x, y+295, 141, 58), "Done", "Back", 23, true)
		})
	case route == "Timer":
		s.timerDetail(v, primary, side)
	default:
		timer := m.Page == "timers"
		action := choose(timer, "New timer", "New alarm")
		title := choose(timer, "Start a timer", "Next alarm")
		note := choose(m.Prefs.Speaker && m.Prefs.Volume > 0, "Chime volume follows Sound settings.", "Chime unavailable or muted.")
		if !timer {
			note = choose(d.ClockValid, fallback(d.Upcoming, "No upcoming alarm"), "Waiting for system time")
		}
		s.layer(side, [4]string{action, title, note, d.NextName + "\x00" + t.Hint}, func(v *View) {
			softStatusCard(v, side, m.Page, title, note, choose(timer, softSkyBlue, softPeach))
			if !timer && d.NextName != "" {
				label(v, side.Min.X+side.Dx()/2, side.Min.Y+65, 25, side.Dx()-46, true, true, softInk, d.NextName)
			}
			softChip(v, rect(side.Min.X+side.Dx()/2-103, side.Max.Y-91, 206, 56), action, action, 23, true)
			label(v, side.Min.X+side.Dx()/2, side.Max.Y-117, 19, side.Dx()-44, true, true, softNav, t.Hint)
		})
		s.timeList(v, primary, timer)
	}
}

func appTimeTitle(page string) string {
	return map[string]string{"clock": "Clock", "timers": "Timers", "alarms": "Alarms"}[page]
}

func (s *softScene) timeList(v *View, area image.Rectangle, timer bool) {
	m := s.m
	d := m.Day
	count := choose(timer, d.Count, d.AlarmCount)
	if count == 0 {
		title, detail := "No alarms set", "Set a time to create an alarm."
		if timer {
			title, detail = "No active timers", "Choose a preset or set a duration."
		}
		s.layer(area, title, func(v *View) { softStatusCard(v, area, m.Page, title, detail, softLavender) })
		return
	}
	start, end := everydayRows(count, m.Nav.Offset)
	for i := start; i < end; i++ {
		r := rect(area.Min.X, area.Min.Y+(i-start)*101, area.Dx(), 93)
		if timer {
			t := d.Times[i]
			digits := rect(r.Max.X-252, r.Min.Y+12, 221, 58)
			progress := rect(digits.Min.X, r.Max.Y-22, digits.Dx(), 5)
			v.timeWidgets = append(v.timeWidgets, TimeWidget{Digits: digits, Progress: progress, Timer: i, ID: t.ID})
			key := t
			key.Seconds = 0
			s.layer(r, struct {
				data   Countdown
				i      int
				status string
			}{key, i, t.status(d.Connected)}, func(v *View) {
				softSolidCard(v, r, choose(t.Paused, softLavender, softMint))
				softArt(v, "timers", r.Min.X+50, r.Min.Y+44, 72)
				label(v, r.Min.X+97, r.Min.Y+31, 27, r.Dx()-367, true, false, softInk, fallback(t.Name, "Timer"))
				label(v, r.Min.X+98, r.Min.Y+63, 21, r.Dx()-368, false, false, softNav, t.status(d.Connected))
				v.box(progress.Min.X, progress.Min.Y, progress.Dx(), progress.Dy(), 2, 0xc8bbd6, 1, false)
				v.hit(r.Min.X, r.Min.Y, r.Dx()-5, r.Dy()-6, "timer/"+strconv.Itoa(i))
			})
		} else {
			a := d.Alarms[i]
			s.layer(r, struct {
				data Wake
				i    int
				h24  bool
			}{a, i, d.Hours24}, func(v *View) {
				softSolidCard(v, r, choose(a.Enabled, softRose, 0xfff9f3))
				label(v, r.Min.X+20, r.Min.Y+43, 39, 217, true, false, softInk, a.Clock(d.Hours24))
				label(v, r.Min.X+245, r.Min.Y+29, 25, r.Dx()-412, true, false, softInk, fallback(a.Name, "Alarm"))
				detail := a.Repeat()
				if a.Snoozed != "" {
					detail = "Snoozed until " + a.Snoozed
				}
				label(v, r.Min.X+246, r.Min.Y+62, 19, r.Dx()-413, false, false, softNav, detail)
				softChip(v, rect(r.Max.X-145, r.Min.Y+17, 119, 54), choose(a.Enabled, "Enabled", "Disabled"), "enable/"+strconv.Itoa(i), 20, a.Enabled)
				v.hit(r.Min.X, r.Min.Y, r.Dx()-154, r.Dy()-6, "alarm/"+strconv.Itoa(i))
			})
		}
	}
	nav := rect(area.Min.X, area.Max.Y-64, area.Dx(), 61)
	s.layer(nav, [3]int{start, end, count}, func(v *View) {
		if start > 0 {
			softChip(v, rect(nav.Min.X, nav.Min.Y+6, 135, 51), "Previous", "Earlier", 21, false)
		}
		if end < count {
			softChip(v, rect(nav.Max.X-135, nav.Min.Y+6, 135, 51), "Next", "More", 21, false)
		}
	})
}

func (s *softScene) timeEditor(main, side image.Rectangle) {
	d, t := s.m.Day, s.m.Tools
	timer := s.m.Page == "timers"
	values := []int{t.Draft.Hour, t.Draft.Minute}
	if timer {
		values = []int{t.Duration / 3600, t.Duration / 60 % 60, t.Duration % 60}
	}
	s.layer(main, struct {
		t          Tools
		h24, timer bool
	}{Tools{Draft: t.Draft, Duration: t.Duration}, d.Hours24, timer}, func(v *View) {
		x, y, w := main.Min.X+22, main.Min.Y+22, main.Dx()-49
		softSolidCard(v, main, softSkyBlue)
		label(v, x, y+21, 31, w, true, false, softInk, choose(timer, "Set duration", "Set time"))
		if !timer {
			label(v, x, y+62, 21, w, false, false, softNav, "24-hour entry · "+t.Draft.Clock(d.Hours24))
		}
		step := w / len(values)
		buttonWidth, buttonHeight := 112, 52
		if !timer {
			buttonWidth, buttonHeight = 158, 64
		}
		for i, value := range values {
			name := []string{"Hour", "Minute", "Second"}[i]
			cx := x + i*step + step/2
			label(v, cx, y+108, 21, step-18, true, true, softNav, name+"s")
			softChip(v, rect(cx-buttonWidth/2, y+choose(timer, 132, 125), buttonWidth, buttonHeight), "+", name+" +", 31, false)
			label(v, cx, y+224, 69, step-12, true, true, softInk, fmt.Sprintf("%02d", value))
			softChip(v, rect(cx-buttonWidth/2, y+choose(timer, 267, 263), buttonWidth, buttonHeight), "−", name+" -", 31, false)
		}
		if timer {
			step = w / 4
			for i, n := range []int{1, 5, 10, 15} {
				softChip(v, rect(x+i*step, y+351, step-8, 52), fmt.Sprintf("%d min", n), fmt.Sprintf("preset/%d", n*60), 21, t.Duration == n*60)
			}
		}
	})
	s.layer(side, struct {
		a                  Wake
		label              string
		duration           int
		pending, connected bool
	}{t.Draft, t.TimerLabel, t.Duration, t.Pending, d.Connected}, func(v *View) {
		x, y, w := side.Min.X+19, side.Min.Y+18, side.Dx()-43
		softSolidCard(v, side, softPeach)
		label(v, x, y+20, 30, w, true, false, softInk, choose(timer, "Timer options", "Alarm options"))
		pitch, height, size := choose(timer, 55, 57), choose(timer, 49, 53), choose(timer, 20, 22)
		row := func(i int, title, action string, on bool) {
			softChip(v, rect(x, y+52+i*pitch, w, height), title, action, size, on)
		}
		if timer {
			row(0, "Label · "+fallback(t.TimerLabel, "None"), "Timer label", false)
			title, action := "Start timer", "Start timer"
			if t.Pending {
				title, action = "Starting timer…", ""
			} else if !d.Connected {
				title, action = "Timer unavailable", ""
			} else if t.Duration == 0 {
				action = ""
			}
			row(2, title, action, action != "")
			row(3, "Cancel", "Back", false)
			return
		}
		a := t.Draft
		row(0, "Label · "+fallback(a.Name, "None"), "Alarm label", false)
		row(1, "Repeat · "+a.Repeat(), "Repeat", false)
		row(2, choose(a.Enabled, "Enabled", "Disabled"), "Enabled", a.Enabled)
		row(3, "Volume · "+choose(a.Volume == "static", "louder", a.Volume), "Volume", false)
		row(4, fmt.Sprintf("Snooze · %d min", a.Snooze), "Snooze length", false)
		y0 := y + 52 + 5*pitch
		button := (w - 9) / 2
		softChip(v, rect(x, y0, button, height), choose(a.ID == "", "Cancel", "Delete"), choose(a.ID == "", "Back", "Delete alarm"), 20, false)
		softChip(v, rect(x+button+9, y0, button, height), "Save alarm", "Save alarm", 23, true)
	})
}

func (s *softScene) timerDetail(v *View, main, side image.Rectangle) {
	t, d := s.m.Tools, s.m.Day
	for i, item := range d.Times[:d.Count] {
		if item.ID != t.Timer.ID {
			continue
		}
		status := item.status(d.Connected)
		if t.WaitID != "" {
			status = "Request pending"
		}
		key := item
		key.Seconds = 0
		p := rect(main.Min.X+main.Dx()/2-151, main.Min.Y+main.Dy()/2+98, 302, 10)
		v.timeWidgets = append(v.timeWidgets, TimeWidget{Digits: rect(main.Min.X+25, main.Min.Y+main.Dy()/2-48, main.Dx()-50, 135), Progress: p, Timer: i, ID: item.ID})
		s.layer(main, key, func(v *View) {
			softSolidCard(v, main, softMint)
			cx, cy := main.Min.X+main.Dx()/2, main.Min.Y+main.Dy()/2
			softArt(v, "timers", cx, cy-144, 116)
			label(v, cx, cy-69, 34, main.Dx()-50, true, true, softInk, fallback(item.Name, "Timer"))
			v.box(p.Min.X, p.Min.Y, p.Dx(), p.Dy(), 5, 0xc8bbd6, 1, false)
		})
		s.layer(side, [2]string{status, t.Hint}, func(v *View) {
			softSolidCard(v, side, softLavender)
			x, y, w := side.Min.X+20, side.Min.Y+22, side.Dx()-45
			label(v, x, y+22, 34, w, true, false, softInk, status)
			if t.WaitID == "" && d.Connected {
				action := choose(item.Paused, "Resume", "Pause")
				softChip(v, rect(x, y+72, w, 56), action, action, 23, true)
				softChip(v, rect(x, y+143, w, 56), "Cancel timer", "Cancel timer", 22, false)
			}
			softParagraph(v, rect(x, y+224, w, 100), 21, softNav, false, t.Hint)
		})
		return
	}
	s.layer(main, nil, func(v *View) {
		softStatusCard(v, main, "timers", "Timer no longer active", "Go back to see your active timers.", softLavender)
	})
}

func (s *softScene) clockPreferences(main, side image.Rectangle) {
	m, d := s.m, s.m.Day
	s.layer(main, [3]string{d.Zone, m.Prefs.Timeout, strconv.FormatBool(d.Hours24)}, func(v *View) {
		x, y, w := main.Min.X+23, main.Min.Y+24, main.Dx()-51
		softSolidCard(v, main, softSkyBlue)
		label(v, x, y+23, 33, w, true, false, softInk, "Clock preferences")
		for i, row := range [][2]string{{"Time format", choose(d.Hours24, "24 hour", "12 hour")}, {"Time zone", fallback(d.Zone, "Waiting for sync")}, {"Clock face", "System default"}, {"Idle timeout", m.Prefs.Timeout + " · Settings / Display"}} {
			yy := y + 82 + i*76
			label(v, x, yy+25, 24, w/2, true, false, softInk, row[0])
			if i == 0 {
				softChip(v, rect(x+w/2, yy, w/2, 49), row[1], "Time format", 21, true)
			} else {
				label(v, x+w/2, yy+25, 21, w/2, false, false, softNav, row[1])
			}
		}
	})
	s.layer(side, struct {
		valid bool
		hint  string
	}{d.ClockValid, m.Tools.Hint}, func(v *View) {
		softStatusCard(v, side, "clock", choose(d.ClockValid, "System time available", "Waiting for time sync"), m.Tools.Hint, choose(d.ClockValid, softMint, softPeach))
	})
}

func (s *softScene) clockDisplay(v *View, main, side image.Rectangle, now time.Time) {
	m, d := s.m, s.m.Day
	_, date := m.localTime(now)
	cx := main.Min.X + main.Dx()/2
	dial := image.Pt(cx, main.Min.Y+313)
	digits := rect(main.Min.X+25, main.Min.Y+31, main.Dx()-50, 131)
	v.timeWidgets = append(v.timeWidgets, TimeWidget{Digits: digits, Timer: -1, Dial: dial})
	s.layer(main, struct {
		date  string
		valid bool
	}{date, d.ClockValid}, func(v *View) {
		softSolidCard(v, main, softSkyBlue)
		label(v, cx, main.Min.Y+174, 28, main.Dx()-40, true, true, softNav, date)
		v.box(dial.X-103, dial.Y-103, 206, 206, 103, softInk, 1, false)
		v.box(dial.X-100, dial.Y-100, 200, 200, 100, 0xfff9f3, 1, false)
		for i := range 60 {
			ax, ay := polar(dial.X, dial.Y, 90, float64(i)/60)
			bx, by := polar(dial.X, dial.Y, choose(i%5 == 0, 78, 85), float64(i)/60)
			v.line(ax, ay, bx, by, choose(i%5 == 0, 3, 1), softNav)
		}
		softChip(v, rect(main.Max.X-174, main.Max.Y-59, 152, 49), "Clock settings", "Clock settings", 18, false)
	})
	s.layer(side, struct {
		times      [3]Countdown
		next, name string
	}{clockSideTimers(d), d.Upcoming, d.NextName}, func(v *View) {
		x, y, w := side.Min.X+19, side.Min.Y+16, side.Dx()-43
		softSolidCard(v, side, softLavender)
		label(v, x, y+22, 29, w-150, true, false, softInk, "Timers")
		softChip(v, rect(x+w-140, y, 140, 47), "View timers", "show/timers", 18, false)
		if d.Count == 0 {
			label(v, x, y+89, 22, w, false, false, softNav, "No timers running")
		}
		for i, item := range d.Times[:min(3, d.Count)] {
			yy := y + 60 + i*56
			label(v, x+6, yy+16, 20, w-138, true, false, softInk, fallback(item.Name, "Timer"))
			label(v, x+6, yy+39, 17, w-138, false, false, softNav, item.status(d.Connected))
			v.hit(x, yy, w, 52, "timer/"+strconv.Itoa(i))
		}
		y += 254
		label(v, x, y+24, 28, w-150, true, false, softInk, "Alarms")
		softChip(v, rect(x+w-140, y, 140, 47), "View alarms", "show/alarms", 18, false)
		label(v, x, y+74, 24, w, true, false, softInk, fallback(d.Upcoming, "No upcoming alarm"))
		label(v, x, y+105, 20, w, false, false, softNav, d.NextName)
	})
	for i, item := range d.Times[:min(3, d.Count)] {
		v.timeWidgets = append(v.timeWidgets, TimeWidget{Digits: rect(side.Max.X-160, side.Min.Y+79+i*56, 132, 40), Timer: i, ID: item.ID})
	}
}

func clockSideTimers(d *Daily) (items [3]Countdown) {
	copy(items[:], d.Times[:min(3, d.Count)])
	for i := range items {
		items[i].Seconds = 0
	}
	return
}

func (s *softScene) timeAlert() {
	m, d := s.m, s.m.Day
	heading, main, actions := appRegions(m.Portrait)
	title, event, icon := "Timer complete", d.TimerName, "timers"
	if d.AlarmRinging {
		title, event, icon = d.Ring.Clock(d.Hours24), fallback(d.Ring.Name, "Alarm"), "alarms"
	}
	s.appHeading(heading, choose(d.AlarmRinging, "Alarm", "Timer"), "", "", "")
	s.layer(main, [3]string{title, event, icon}, func(v *View) {
		softSolidCard(v, main, choose(d.AlarmRinging, softRose, softSkyBlue))
		x, y := main.Min.X+main.Dx()/2, main.Min.Y+main.Dy()/2
		softArt(v, icon, x, y-99, 147)
		label(v, x, y+37, choose(d.AlarmRinging, 95, 60), main.Dx()-42, true, true, softInk, title)
		label(v, x, y+116, 31, main.Dx()-42, true, true, softNav, event)
	})
	s.layer(actions, struct {
		alarm, voice, active bool
		snooze               int
		hint                 string
	}{d.AlarmRinging, m.Voice && !m.Muted, m.Phase != "", d.Ring.Snooze, m.Tools.Hint}, func(v *View) {
		softSolidCard(v, actions, softLavender)
		x, y, w := actions.Min.X+22, actions.Min.Y+24, actions.Dx()-49
		label(v, x, y+21, 32, w, true, false, softInk, choose(d.AlarmRinging, "Alarm ringing", "Countdown ended"))
		y += 75
		if d.AlarmRinging && d.Ring.Snooze > 0 {
			softChip(v, rect(x, y, w, 62), fmt.Sprintf("Snooze %d min", d.Ring.Snooze), "Snooze", 25, false)
			y += 76
		}
		softChip(v, rect(x, y, w, 62), choose(d.AlarmRinging, "Dismiss", "Stop ringing"), choose(d.AlarmRinging, "Dismiss alarm", "Stop timers"), 25, true)
		y += 76
		if m.Voice && !m.Muted {
			softChip(v, rect(x, y, w, 62), choose(m.Phase == "", "Speak", "Stop voice"), "Ring voice", 23, false)
			y += 76
		}
		softParagraph(v, rect(x, y, w, 66), 20, softNav, false, m.Tools.Hint)
	})
}

func (s *softScene) timeConfirmation(w, h int) {
	if s.m.Nav.Sheet == "Delete alarm" {
		s.confirmation(w, h, "alarms", "Delete this alarm?", "The alarm will be removed from this terminal.", "Keep alarm", "Back", "Delete alarm", "Confirm", softRose)
	} else {
		s.confirmation(w, h, "timers", "Cancel this timer?", "The countdown will stop and be removed.", "Keep timer", "Back", "Cancel timer", "Confirm", softRose)
	}
}
