package main

import (
	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/interaction"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"os"
	"time"
)

// Fixed offline fixtures. No microphone, household readings or transcript.
func primaryPreview() {
	now := time.Date(2026, 12, 13, 9, 41, 0, 0, time.UTC)
	base := glass.Model{Known: true, Voice: true, FPS: 15, Day: &glass.Daily{ClockValid: true}}
	base.Management.Config.Indicator = "pulse"
	base.Prefs.Enabled = true
	base.Media.Enabled = true
	base.Line.Enabled = true
	base.Admin.Enabled = true
	var v glass.View
	for _, p := range []bool{false, true} {
		m := base
		m.Portrait = p
		suffix := "-landscape"
		if p {
			suffix = "-portrait"
		}
		for _, page := range []struct{ name, route string }{{"home", ""}, {"launcher", "Apps"}, {"conversation", "Conversation"}} {
			m.Page = page.route
			save(page.name+suffix, v.Draw(m, now).RGBA)
		}
	}
	for _, example := range []struct {
		name string
		hour int
	}{{"day", 14}, {"evening", 19}, {"night", 23}} {
		save("home-"+example.name, v.Draw(base, now.Add(time.Duration(example.hour-9)*time.Hour)).RGBA)
	}
	save("home-fallback", v.Draw(base, time.Time{}).RGBA)
	m := base
	m.Page = "Apps"
	m.Launcher = 1
	save("launcher-unavailable", v.Draw(m, now).RGBA)
	m = base
	m.Page = "Conversation"
	for _, name := range []string{"muted", "offline", "unavailable"} {
		m.Connect(name != "offline", name == "muted", name != "unavailable")
		save(name, v.Draw(m, now).RGBA)
	}
	pal := color.Palette{}
	for i := range 256 {
		pal = append(pal, color.RGBA{uint8(i>>5)*25 + 80, uint8(i>>2&7)*25 + 80, uint8(i&3)*35 + 150, 255})
	}
	anim := gif.GIF{}
	m = base
	m.Page = "Conversation"
	machine, ok := interaction.NewSimulation(10 * time.Second)
	if !ok {
		panic("invalid fixture")
	}
	var id uint64
	for _, step := range []struct {
		name  string
		event interaction.Event
	}{
		{"idle", interaction.Activation}, {"starting", interaction.Activation}, {"listening", interaction.Capture}, {"thinking", interaction.Intent}, {"replying", interaction.TTS}, {"", interaction.Audio}, {"speaking", interaction.Playback}, {"follow-up", interaction.Drained}, {"", interaction.Stop},
		{"", interaction.Activation}, {"", interaction.Capture}, {"", interaction.Intent}, {"confirmation", interaction.RequestConfirmation}, {"success", interaction.Confirmed},
		{"", interaction.Activation}, {"error", interaction.Failure},
	} {
		if step.name != "idle" {
			if step.event == interaction.Activation {
				id, _ = machine.Begin(interaction.Manual, true, true)
			} else if !machine.Apply(id, step.event) {
				panic(step.name + " fixture rejected")
			}
		}
		if step.name == "" {
			continue
		}
		state := machine.Snapshot()
		m.Phase = state.Phase.Label()
		m.Generation = state.ID
		save("orb-"+step.name, v.Draw(m, now).RGBA)
		if step.name == "listening" || step.name == "speaking" {
			a := m
			a.Reduced = true
			a.Portrait = true
			save("reduced-"+step.name, v.Draw(a, now).RGBA)
		}
		for i := range 6 {
			v.Draw(m, now.Add(time.Duration(i)*150*time.Millisecond))
			frame := image.NewPaletted(image.Rect(0, 0, 196, 196), pal)
			small := image.NewRGBA(frame.Rect)
			for y := range 196 {
				for x := range 196 {
					small.SetRGBA(x, y, v.RGBAAt(460+x*2, 77+y*2))
				}
			}
			draw.Draw(frame, frame.Rect, small, image.Point{}, draw.Src)
			anim.Image = append(anim.Image, frame)
			anim.Delay = append(anim.Delay, 15)
		}
	}
	f, e := os.Create("transitions.gif")
	must(e)
	must(gif.EncodeAll(f, &anim))
	must(f.Close())
}
