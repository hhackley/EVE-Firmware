package main

import (
	"github.com/ygelfand/LANovo/internal/glass"
	"image"
	"image/color"
	"image/gif"
	"os"
	"time"
)

func clockPreview() {
	now := time.Date(2026, 12, 9, 6, 24, 0, 0, time.FixedZone("Fixture", -6*3600))
	for _, prefix := range []string{"landscape-", "portrait-"} {
		portrait := prefix == "portrait-"
		d := glass.Daily{ClockValid: true, Connected: true, Hours24: portrait}
		var v glass.View
		show := func(name, page string, actions ...string) glass.Model {
			m := glass.Model{Page: page, Day: &d, Portrait: portrait, Reduced: true}
			for _, a := range actions {
				m.Apply(a)
			}
			save(prefix+name, v.Draw(m, now).RGBA)
			return m
		}
		show("clock", "clock")
		show("empty", "timers")
		d.Alarms[0] = glass.Wake{ID: "a", Name: "Wake up", Enabled: true, Hour: 7, Snooze: 9, Days: 62, Volume: "gentle"}
		d.Alarms[1] = glass.Wake{ID: "b", Name: "Personal", Hour: 10, Days: 65}
		d.AlarmCount = 2
		d.NextID, d.NextName, d.Upcoming = "a", "Wake up", now.Add(36*time.Minute).Format("Mon 3:04 PM")
		if portrait {
			d.Upcoming = "Wed 07:00"
		}
		show("alarms", "alarms")
		show("edit", "alarms", "alarm/0")
		d.Ring = d.Alarms[0]
		d.AlarmRinging = true
		show("ring", "alarms")
		d.AlarmRinging = false
		show("create", "timers", "New timer", "preset/600", "Timer label")
		d.Count = 1
		d.Times[0] = glass.Countdown{ID: "1", Name: "Workout", Seconds: 1574, Total: 2100}
		m := show("active", "timers", "timer/0")
		d.Times[1] = glass.Countdown{ID: "2", Name: "Break", Seconds: 60, Total: 300, Paused: true}
		d.Times[2] = glass.Countdown{ID: "3", Name: "Dinner", Seconds: 630, Total: 900}
		d.Count = 3
		show("multi", "timers")
		show("summary", "clock")
		show("paused", "timers", "timer/1")
		d.Connected = false
		show("offline", "timers", "timer/0")
		d.Connected = true
		d.Count = 0
		d.TimerName = "Workout"
		d.TimerRinging = true
		show("complete", "timers")
		if portrait {
			continue
		}
		var anim gif.GIF
		var pal color.Palette
		for i := 0; i <= 5; i++ {
			d.TimerRinging = i == 5
			if i < 5 {
				d.Count = 1
			} else {
				d.Count = 0
			}
			d.Times[0].Seconds = 5 - i
			d.Times[0].Total = 5
			src := v.Draw(m, now.Add(time.Duration(i)*time.Second)).RGBA
			if i == 0 {
				var samples [][3]int
				for y := 0; y < 800; y += 5 {
					for x := 0; x < 1280; x += 5 {
						c := src.RGBAAt(x, y)
						samples = append(samples, [3]int{int(c.R), int(c.G), int(c.B)})
					}
				}
				pal = palette(samples, 8)
			}
			dst := image.NewPaletted(image.Rect(0, 0, 640, 400), pal)
			for y := range 400 {
				for x := range 640 {
					dst.Set(x, y, src.RGBAAt(2*x, 2*y))
				}
			}
			anim.Image = append(anim.Image, dst)
			anim.Delay = append(anim.Delay, 100)
		}
		f, err := os.Create("countdown.gif")
		must(err)
		must(gif.EncodeAll(f, &anim))
		must(f.Close())
	}
}
