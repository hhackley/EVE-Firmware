// Host-only synthetic evidence. Run inside the chosen preview directory.
package main

import (
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/png"
	"os"
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/terminal"
)

func must(e error) {
	if e != nil {
		panic(e)
	}
}
func save(name string, img image.Image) {
	f, e := os.Create(name + ".png")
	must(e)
	must(png.Encode(f, img))
	must(f.Close())
}
func main() {
	if len(os.Args) == 2 && os.Args[1] == "p3e1-settings" {
		p3e1SettingsPreview()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "litter-robot" {
		litterPreview()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "cameras" {
		cameraPreview()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "smart-home" {
		smartHomePreview()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "everyday" {
		everydayPreview()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "communication" {
		communicationPreview()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "notifications" {
		notificationPreview()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "clock" {
		clockPreview()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "living" {
		livingPreview()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "music" {
		musicPreview()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "weather" {
		weatherPreview()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "primary" {
		primaryPreview()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "foundation" {
		var v glass.View
		for i, name := range []string{"components", "icons", "fields", "accessible", "dialog"} {
			for _, orientation := range []string{"landscape", "portrait"} {
				save(name+"-"+orientation, v.Showcase(glass.Sheet(i), orientation == "portrait").RGBA)
			}
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "admin" {
		adminPreview()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "house" {
		housePreview()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "settings" {
		settingsPreview()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "media" {
		mediaPreview()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "daily" {
		daily()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "intercom" {
		intercom()
		return
	}
	now := time.Date(2026, 12, 12, 10, 54, 0, 0, time.FixedZone("CST", -6*3600))
	sheet := image.NewRGBA(image.Rect(0, 0, 1230, 1230))
	var v glass.View
	base := glass.Model{FPS: 15, Voice: true, Known: true, Firmware: "0.0.13", Management: terminal.Snapshot{State: terminal.Connected, Config: terminal.Config{Name: "EVE-01", Room: "Living Room", Zone: "America/Chicago", Revision: 1, Indicator: "pulse"}}}
	for i, s := range []string{"Home", "Listening", "Thinking", "Speaking", "Confirmation", "Success", "Error", "Offline", "Muted", "Settings", "Enrollment", "System", "Ambient", "Multiple", "Notifications", "Empty", "Apps", "LitterRobot", "Resolved", "AppOffline", "Replying", "Conversation", "Recovery", "Microphone", "Banner", "Urgent", "ListeningArrival", "MutedArrival", "Acknowledged", "Dismissed", "CenterOffline"} {
		m := base
		m.Demo = glass.Fixtures(now, 0)
		switch s {
		case "Home":
		case "Banner", "Urgent", "ListeningArrival", "MutedArrival":
			m.Demo = glass.ArrivalFixture(now, s == "Urgent")
			if s == "ListeningArrival" {
				m.Event(0, "Listening")
			}
			if s == "MutedArrival" {
				m.Muted = true
			}
		case "Acknowledged", "Dismissed", "CenterOffline":
			m.Demo = glass.Fixtures(now, 3)
			m.Apply("Notifications")
			if s == "Acknowledged" {
				m.Apply("Ack/1.1")
			} else if s == "Dismissed" {
				m.Apply("Dismiss/1.1")
			} else {
				m.Demo.Stale = true
			}
		case "Muted":
			m.Muted = true
		case "Success":
			m.Event(0, "Listening")
			m.Confirmed(0, now.Add(-600*time.Millisecond))
		case "Confirmation":
			m.Phase = "Confirm on a private device"
		case "Offline":
			m.Management.State = terminal.Offline
			m.Voice = false
		case "Enrollment":
			m.Management = terminal.Snapshot{State: terminal.Unenrolled}
			m.Page = s
		case "Settings", "System", "Conversation", "Recovery", "Microphone":
			m.Page = s
		case "Empty":
			m.Page = "Notifications"
		case "Ambient":
			m.Demo = glass.Fixtures(now, 1)
		case "Multiple", "Notifications", "Apps", "LitterRobot", "Resolved", "AppOffline":
			m.Demo = glass.Fixtures(now, 3)
			if s == "Notifications" || s == "Apps" {
				m.Apply(s)
			} else if s != "Multiple" {
				m.Apply("Apps")
				m.Apply("litter")
				if s == "Resolved" {
					m.Apply("Resolve")
				}
				m.Demo.Stale = s == "AppOffline"
			}
		default:
			m.Phase = s
		}
		v.Draw(m, now)
		save(s, &v)
		if i < 9 {
			x, y := 410*(i%3), 410*(i/3)
			draw.Draw(sheet, image.Rect(x, y, x+410, y+410), &v, image.Pt(451, 93), draw.Src)
		}
	}
	save("OrbStates", sheet)
	// Deterministic palette and crop keep the demonstration small.
	pal := color.Palette{}
	for i := range 256 {
		pal = append(pal, color.RGBA{uint8(i>>5)*32 + 31, uint8(i>>2&7)*27 + 66, uint8(i&3)*17 + 204, 255})
	}
	anim := gif.GIF{}
	for _, state := range []string{"Listening", "Thinking", "Speaking"} {
		base.Phase = state
		for i := range 30 {
			v.Draw(base, now.Add(time.Duration(i)*100*time.Millisecond))
			frame := image.NewPaletted(image.Rect(0, 0, 410, 410), pal)
			draw.FloydSteinberg.Draw(frame, frame.Bounds(), &v, image.Pt(451, 93))
			anim.Image = append(anim.Image, frame)
			anim.Delay = append(anim.Delay, 10)
		}
	}
	f, e := os.Create("Voice.gif")
	must(e)
	must(gif.EncodeAll(f, &anim))
	must(f.Close())
}
