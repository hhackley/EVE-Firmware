package main

import (
	a "github.com/ygelfand/LANovo/internal/announcement"
	"github.com/ygelfand/LANovo/internal/glass"
	"image"
	"image/color"
	"time"
)

func mediaPreview() {
	now := time.Date(2026, 12, 12, 14, 36, 0, 0, time.UTC)
	d := glass.Daily{ClockValid: true, Connected: true, Zone: "America/Chicago"}
	d.Weather = glass.Conditions{Title: "Clear", Temperature: "68 F"}
	manifest := collection{Fixture: "Synthetic renderer states only. No official warnings, audio, device or network activity. Source buttons hand off to native browsing, pairing, video and settings outside Glass. Audio lifecycle fixtures are not device evidence.", Animations: map[string][]string{}}
	thumbs := map[string]*image.RGBA{}
	var files []string
	type group struct {
		name        string
		first, last int
	}
	var groups []group
	start := 0
	finish := func(name string) { groups = append(groups, group{name, start, len(files)}); start = len(files) }
	cover := image.NewRGBA(image.Rect(0, 0, 164, 164))
	for y := range 164 {
		for x := range 164 {
			p := color.RGBA{uint8(115 + y/2), uint8(112 + y/2), 234, 255}
			if (x-105)*(x-105)+(y-54)*(y-54) < 27*27 {
				p = color.RGBA{255, 225, 159, 255}
			}
			if y > 79+(x-54)*(x-54)/140 {
				p = color.RGBA{91, 79, 179, 255}
			}
			if y > 96+(x-143)*(x-143)/240 {
				p = color.RGBA{40, 57, 115, 255}
			}
			cover.SetRGBA(x, y, p)
		}
	}
	b := glass.Playback{Enabled: true, Active: true, Board: true, Helper: true, Air: "Enabled", Blue: "No source connected", Cast: "Listening", Sync: true, Radio: true, Music: true, Seek: true, CanShuffle: true, CanRepeat: true, Repeat: "off", Source: "Music Assistant", Title: "Evening Tide", Album: "Western Skies", Artist: "River Ensemble", Length: 234, Elapsed: 70, Volume: 42, Count: 3, Pause: true, Previous: true, Next: true, Stop: true, Cover: cover, Levels: [5]int{68, 42, 36, 55, 25}, Providers: [5]bool{true, true, true, true, true}, Online: true}
	copy(b.Queue[:], []string{"Silver Lake    /    River Ensemble", "Amber Sky    /    June West", "Alpine    /    Low Fields"})
	b.Selectable = [64]bool{true, true, true}
	copy(b.Stations[:], []string{"Garden Radio", "City Jazz", "The Classical Hour"})
	b.StationIDs = [4]string{"one", "two", "three"}
	base := glass.Model{Voice: true, Known: true, Line: glass.Line{Enabled: true}, Media: b}
	base.Management.Config.Name = "Display 01"
	base.Management.Config.Room = "Studio"
	base.Management.State = "Connected"
	base.ObserveDay(&d, now)
	policy := a.Defaults()
	policy.Room = "Studio"
	policy.Spoken = true
	bulletin := glass.Bulletin{Policy: policy, View: a.View{Health: "Current", Last: now}}
	base.ObserveBulletins(bulletin, now)
	snap := func(id, label string, m glass.Model, actions ...string) {
		for _, action := range actions {
			m.Apply(action)
		}
		img := glass.Render(m, now).RGBA
		save(id, img)
		files = append(files, id+".png")
		manifest.Screens = append(manifest.Screens, capture{id + ".png", label, m.Page, "internal/glass/{view,widgets,media,dayview,bulletin}.go", img.Rect.Dx(), img.Rect.Dy()})
		thumbs[id] = scale(img, img.Rect.Dx()/2, img.Rect.Dy()/2)
	}
	snap("Home", "Now playing widget", base)
	snap("Apps", "Launcher and native streaming apps", base, "Apps")
	player := base
	player.Apply("media")
	snap("Playing", "Music Assistant playback", player)
	m := player
	m.Media.Paused = true
	snap("Paused", "Paused", m)
	snap("Queue", "Queue selection", player, "Queue")
	snap("Sources", "Browse radio or Music Assistant", player, "Sources")
	m = player
	m.Media.Active = false
	m.Media.Title = ""
	m.Media.Artist = ""
	m.Media.Album = ""
	m.Media.Cover = nil
	m.Media.Length = 0
	m.Media.Source = ""
	snap("Empty", "No playback", m)
	m.Media.Count = 0
	snap("EmptyQueue", "Queue unavailable", m, "Queue")
	finish("Media")
	snap("Radio", "Station favorites", player, "Presets")
	m = player
	m.Media.Tuning = "Tuning..."
	m.Media.Pending = true
	snap("Tuning", "Request pending", m, "Presets")
	m.Media.Pending = false
	m.Media.Tuning = "Unable to tune. Select a station to retry."
	snap("Retry", "Station request failed", m, "Presets")
	m.Media.Online = false
	snap("Offline", "Home Assistant unavailable", m, "Presets")
	m = player
	m.Media = glass.Playback{Enabled: true, Active: true, Stop: true, Source: "Radio", Title: "City Jazz", Volume: 42}
	snap("RadioPlaying", "Radio playback", m)
	finish("Radio")
	for _, r := range []struct{ id, air, blue, cast string }{{"Ready", "Enabled", "No source connected", "Listening"}, {"AirPlay", "Media session", "No source connected", "Listening"}, {"Bluetooth", "Enabled", "Connected", "Listening"}, {"Input", "Enabled", "Active input", "Listening"}, {"Cast", "Enabled", "No source connected", "Media session"}, {"Failed", "Helper unavailable", "Off", "Startup failed"}, {"Disconnected", "Off", "No source connected", "Not listening"}} {
		m = player
		m.Media.Air = r.air
		m.Media.Blue = r.blue
		m.Media.Cast = r.cast
		m.Media.Helper = r.id != "Failed"
		snap(r.id, r.id+" / native receiver state", m, "Sources")
	}
	for _, source := range []string{"AirPlay", "Bluetooth", "Cast"} {
		m = player
		m.Media.Source = source
		m.Media.CanShuffle = false
		m.Media.CanRepeat = false
		m.Media.Seek = false
		snap(source+"Audio", source+" media session", m)
	}
	finish("Receivers")
	snap("Volume", "Stream levels and output handoff", player, "Volume")
	m = player
	m.Media.Muted = true
	snap("Muted", "Muted media", m, "Volume")
	m.Media.Board = false
	m.Media.Radio = false
	m.Media.Music = false
	snap("Unavailable", "Unavailable sources", m, "Sources")
	finish("Settings")
	prefs := func(id, label string, b glass.Bulletin, actions ...string) {
		m := base
		m.ObserveBulletins(b, now)
		m.Apply("Announcements")
		snap(id, label, m, actions...)
	}
	prefs("Preferences", "Announcement preferences", bulletin)
	z := bulletin
	z.Policy.Threshold = 4
	prefs("Severity", "Tornado warnings only", z)
	prefs("Room", "Room and volume", bulletin, "Delivery")
	z.Policy.Whole = true
	prefs("HomeTarget", "Whole home", z, "Delivery")
	z.Policy.Quiet = true
	prefs("Quiet", "Quiet hours", z, "Quiet hours")
	z.Policy.Override = true
	prefs("Override", "Explicit quiet hours override", z, "Quiet hours")
	z.Health = "Feed unavailable"
	prefs("Health", "Weather feed unavailable", z)
	z = bulletin
	z.History[0] = a.Record{ID: "local-test", Title: "Test announcement", State: "Visual test only"}
	prefs("Test", "Isolated visual test", z, "History")
	finish("Preferences")
	for i, r := range []struct{ id, name, state string }{{"Thunderstorm", "Severe Thunderstorm Warning", "Alert"}, {"Tornado", "Tornado Warning", "Alert"}, {"Speaking", "Tornado Warning", "Speaking"}, {"Update", "Tornado Warning", "Update"}, {"Stale", "Tornado Warning", "Stale"}, {"Fallback", "Tornado Warning", "Tone only"}, {"Expired", "Tornado Warning", "Expired"}} {
		m = player
		z.Active = ""
		z.Health = "Current"
		if r.id == "Speaking" {
			z.Active = "TEST  " + r.name
		}
		if r.id == "Stale" {
			z.Health = "Stale feed"
		}
		copy(z.History[1:], z.History[:7])
		for j := 1; j < len(z.History); j++ {
			z.History[j].Resolved = true
		}
		z.History[0] = a.Record{ID: r.id, Title: "TEST  " + r.name, State: r.state, Priority: 4, Body: "Test area / synthetic exercise only"}
		m.ObserveBulletins(z, now)
		if i >= 5 {
			m.Apply("Notifications")
		}
		snap(r.id, "Exercise / "+r.state, m)
	}
	z.Active = ""
	z.Health = "Current"
	z.History[0] = a.Record{ID: "cancel", Title: "TEST Tornado Warning", State: "Cancel", Resolved: true}
	m = base
	m.ObserveBulletins(z, now)
	snap("Cancelled", "Explicit cancellation", m, "Notifications")
	snap("Restored", "Playback after release", player)
	prefs("History", "Delivery history", z, "History")
	finish("Weather")
	m = player
	m.Portrait = true
	snap("PortraitMedia", "Media", m)
	snap("PortraitSources", "Sources", m, "Sources")
	snap("PortraitMixer", "Volume", m, "Volume")
	snap("PortraitPreferences", "Announcements", m, "Announcements")
	snap("PortraitQuiet", "Quiet hours", m, "Announcements", "Quiet hours")
	snap("PortraitApps", "Apps", m, "Apps")
	finish("Portrait")
	bundle("EVE-P2.3.zip", files, manifest, thumbs, func(sheet sheetWriter, animate gifWriter) {
		for _, g := range groups {
			if g.name == "Portrait" {
				sheet("Contact"+g.name, g.first, g.last, 3, 424, 700)
			} else {
				sheet("Contact"+g.name, g.first, g.last, 3, 664, 460)
			}
		}
		animate("Playback", "Home", "Apps", "Playing", "Paused", "Queue", "Sources", "Radio", "Tuning", "RadioPlaying")
		animate("AirPlayTour", "Ready", "AirPlay", "AirPlayAudio", "Disconnected")
		animate("BluetoothTour", "Ready", "Bluetooth", "Input", "BluetoothAudio", "Disconnected")
		animate("CastTour", "Ready", "Cast", "CastAudio", "Failed", "Disconnected")
		animate("Announcement", "Playing", "Thunderstorm", "Tornado", "Speaking", "Update", "Restored", "Expired")
		animate("Policy", "Preferences", "Severity", "Room", "HomeTarget", "Quiet", "Override", "Test", "History")
	})
}
