package main

import (
	"github.com/ygelfand/LANovo/internal/glass"
	"image"
	"image/gif"
	"os"
	"time"
)

func communicationPreview() {
	for _, prefix := range []string{"landscape-", "portrait-"} {
		m := glass.Model{Page: "intercom", Portrait: prefix == "portrait-", Known: true, Reduced: true, Line: glass.Line{Enabled: true}}
		var v glass.View
		show := func(name string) { save(prefix+name, v.Draw(m, time.Time{}).RGBA) }
		show("empty")
		for i, name := range []string{"Living Room", "Kitchen", "Bedroom", "Office"} {
			m.Line.Rooms[i] = glass.Room{Name: name, ID: "fixture-" + name, Available: i != 2, Broadcast: i != 2}
			m.Line.Count++
		}
		show("rooms")
		m.Apply("Broadcast")
		show("announcements")
		m.Apply("Multiple")
		m.Apply("room0")
		m.Apply("room1")
		show("selection")
		m.Apply("Review")
		show("confirm")
		m.Apply("Confirm")
		m.Line.Name = "2 selected displays"
		m.Line.State = "recording"
		m.Line.Seconds = 5
		show("recording")
		m.Line.State = "sending"
		show("submission")
		m.Nav = glass.Navigation{}
		m.Line = glass.Line{ID: "fixture", Name: "Living Room", State: "calling", Enabled: true}
		show("outgoing")
		m.Line.State = "talking"
		m.Line.Timed = true
		m.Line.Seconds = 12
		m.Line.Volume = 42
		show("active")
		m.Line.Muted = true
		show("muted")
		if !m.Portrait {
			callSequence(m)
		}
		m.Line = glass.Line{ID: "second", Name: "Kitchen", State: "ringing", Enabled: true}
		show("incoming")
		m.Line.Restricted = true
		m.Line.Name = "Intercom"
		show("restricted")
		m.Line = glass.Line{Enabled: true}
		m.Nav.Result = "Call did not connect"
		show("failure")
	}
}

// One frame per synthetic second, sampled from the regular Glass surface.
func callSequence(m glass.Model) {
	var v glass.View
	var anim gif.GIF
	for i := range 6 {
		m.Line.Muted = i >= 3
		m.Line.Seconds = max(0, i-1)
		if i == 0 {
			m.Line.State = "calling"
			m.Line.Timed = false
		}
		if i == 1 {
			m.Line.State = "talking"
			m.Line.Timed = true
		}
		if i == 5 {
			m.Observe(glass.Line{Enabled: true})
		}
		src := v.Draw(m, time.Time{}).RGBA
		var samples [][3]int
		for y := 0; y < 800; y += 5 {
			for x := 0; x < 1280; x += 5 {
				c := src.RGBAAt(x, y)
				samples = append(samples, [3]int{int(c.R), int(c.G), int(c.B)})
			}
		}
		dst := image.NewPaletted(image.Rect(0, 0, 640, 400), palette(samples, 8))
		for y := range 400 {
			for x := range 640 {
				dst.Set(x, y, src.RGBAAt(2*x, 2*y))
			}
		}
		anim.Image = append(anim.Image, dst)
		anim.Delay = append(anim.Delay, 100)
	}
	f, err := os.Create("call.gif")
	must(err)
	must(gif.EncodeAll(f, &anim))
	must(f.Close())
}
