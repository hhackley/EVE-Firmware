package main

import (
	a "github.com/ygelfand/LANovo/internal/announcement"
	"github.com/ygelfand/LANovo/internal/glass"
	"image"

	"time"
)

func settingsPreview() {
	now := time.Date(2026, 12, 12, 14, 36, 0, 0, time.UTC)
	d := glass.Daily{ClockValid: true, Connected: true, Zone: "America/Chicago"}
	d.Weather = glass.Conditions{Title: "Clear", Temperature: "68 F"}
	manifest := collection{Fixture: "Settings renderer · synthetic values only. Device gate outcomes are simulated. The native PIN keypad, native subpages, physical brightness, real speech and service access are outside these captures.", Animations: map[string][]string{}}
	thumbs := map[string]*image.RGBA{}
	var files []string
	type group struct {
		name        string
		first, last int
	}
	var groups []group
	start := 0
	finish := func(name string) { groups = append(groups, group{name, start, len(files)}); start = len(files) }
	b := glass.Playback{Enabled: true, Active: true, Board: true, Helper: true, Air: "Enabled", Blue: "No source connected", Cast: "Listening", Sync: true, Radio: true, Music: true, Seek: true, CanShuffle: true, CanRepeat: true, Repeat: "off", Source: "Music Assistant", Title: "Evening Tide", Album: "Western Skies", Artist: "River Ensemble", Length: 234, Elapsed: 70, Volume: 42, Count: 3, Pause: true, Previous: true, Next: true, Stop: true, Levels: [5]int{68, 42, 36, 55, 25}, Providers: [5]bool{true, true, true, true, true}, Online: true}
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
	policy.Spoken = false
	bulletin := glass.Bulletin{Policy: policy, View: a.View{Health: "Not configured"}}
	base.ObserveBulletins(bulletin, now)
	snap := func(id, label string, m glass.Model, actions ...string) {
		for _, action := range actions {
			m.Apply(action)
		}
		img := glass.Render(m, now).RGBA
		save(id, img)
		files = append(files, id+".png")
		manifest.Screens = append(manifest.Screens, capture{id + ".png", label, m.Page, "internal/glass/{preferences,view,widgets,dayview,bulletin}.go", img.Rect.Dx(), img.Rect.Dy()})
		thumbs[id] = scale(img, img.Rect.Dx()/2, img.Rect.Dy()/2)
	}
	base.Line.Incoming = true
	base.Line.PauseWake = true
	base.Line.Broadcasts = true
	base.Firmware = "Lab build"
	base.Prefs = glass.Preferences{Enabled: true, Board: true, Motion: true, Sensor: true, Brightness: 68, Language: "English", Zone: "America/Chicago", Timeout: "2m", Saver: "Clock", Wake: "Tap", Night: "Dim", Adopted: true, Gain: 5, GainMax: 32, SpeechHelper: true, Commands: true, Face: "Digital", Size: "medium", Keyboard: "Compact", HA: true, Allowed: true, Wireless: true, Verified: true, Weather: "Selected", Forecast: "Selected", Leveling: true, Denoise: true, Input: 8, Voices: [2]glass.VoiceOptions{{Word: "Computer", Sensitivity: 64, Screen: true, Listen: 15, Think: 90, Buffer: 650}, {Word: "Off", Sensitivity: 60, Listen: 20, Think: 100, Buffer: 750}}}
	route := func(path ...string) glass.Model {
		m := base
		m.Apply("Settings")
		for _, key := range path {
			m.Apply("pref/" + key)
			if _, ok := m.SettingRequest(); !ok {
				panic(key)
			}
			if _, external := m.AuthorizedSetting(); external {
				panic("native handoff: " + key)
			}
		}
		return m
	}
	snap("Launcher", "Launcher", base, "Apps")
	snap("Settings", "Settings overview", route())
	m := route()
	m.Prefs.Locked = true
	m.Apply("pref/Privacy")
	snap("Protected", "Device PIN required", m)
	m.Prefs.Waiting = true
	snap("Backoff", "Native PIN retry delay", m)
	m.Prefs.Waiting = false
	m.AuthorizedSetting()
	snap("Privacy", "Privacy after successful gate", m)
	snap("Device", "Device information", route("Device"))
	snap("General", "Core ownership, language and units", route("General"))
	snap("Time", "Clock, zone and weather", route("Clock and weather"))
	finish("Overview")
	display := route("Display")
	snap("Display", "Display controls", display)
	m = display
	m.Apply("pref/brightness")
	m.Apply("value/50")
	snap("Brightness", "Brightness confirmation", m)
	m.Apply("Apply")
	m.FinishSetting("Saved")
	m.Prefs.Brightness = 50
	snap("Saved", "Saved brightness", m)
	m = display
	m.Prefs.Automatic = true
	snap("Automatic", "Ambient brightness", m)
	snap("ConfirmAuto", "Switch to manual brightness", m, "pref/auto")
	snap("Timeout", "Idle timeout selection", display, "pref/after", "More")
	snap("Sleep", "Screensaver, night and wake", route("Display", "Sleep"))
	m = display
	m.Prefs.Board = false
	m.Prefs.Sensor = false
	m.Prefs.Motion = false
	snap("Unsupported", "Unavailable display controls", m)
	finish("Display")
	access := route("Accessibility")
	snap("Accessibility", "Accessibility", access)
	snap("Size", "Native interface size", access, "pref/size", "More")
	snap("Reduce", "Reduced motion confirmation", access, "pref/motion")
	m = access
	m.Reduced = true
	snap("Reduced", "Reduced motion on", m)
	m = display
	m.Apply("pref/brightness")
	m.Apply("value/0")
	snap("Invalid", "Rejected brightness", m)
	m = access
	m.FinishSetting("Could not save or apply. Check the current value.")
	snap("Failed", "Save failure", m)
	m = display
	m.FinishSetting("Setting changed. Open it again.")
	snap("Changed", "Concurrent change", m)
	finish("Access")
	voice := route("Voice")
	snap("Voice", "Voice and assistant", voice)
	m = voice
	m.Muted = true
	snap("Muted", "Hardware or privacy mute", m)
	snap("Input", "Microphone tuning", route("Voice", "Input"))
	slot := route("Voice", "Slot 1")
	snap("Slot", "Wake word and pipeline", slot)
	snap("Sensitivity", "Wake sensitivity", slot, "pref/threshold", "More")
	m = slot
	m.UI.Editing = glass.Option{Key: "word", Title: "Wake word", Value: "Computer", Level: 1, Max: 2, Step: 1, Choices: "Off|Computer|EVE"}
	m.UI.Draft = 2
	snap("Word", "HA wake word selection", m)
	m = slot
	m.UI.Editing = glass.Option{Key: "pipeline", Title: "Assist pipeline", Value: "Preferred", Max: 1, Step: 1, Choices: "Preferred|Local Assist"}
	m.UI.Draft = 1
	snap("Pipeline", "HA Assist pipeline selection", m)
	reply := route("Voice", "Slot 1", "Reply")
	snap("Reply", "Download first and timeouts", reply)
	snap("Streaming", "Switch to streaming", reply, "pref/delivery", "More")
	snap("Buffer", "Reply buffer", reply, "pref/buffer", "More")
	snap("Listen", "Listening timeout", reply, "pref/max_listen", "More")
	snap("Think", "Thinking timeout", reply, "pref/max_think", "More")
	finish("Voice")
	audio := route("Audio")
	snap("Audio", "Native volume levels", audio)
	snap("Master", "Master volume", audio, "pref/level0", "Less")
	snap("AssistantVolume", "Assistant and call volume", audio, "pref/level2", "More")
	snap("Output", "Output and mixer handoffs", route("Audio", "Outputs"))
	snap("Receivers", "Receiver configuration", route("Audio", "Outputs", "Receivers"))
	snap("Intercom", "Call and broadcast preferences", route("Intercom"))
	finish("Sound")
	snap("HA", "Home Assistant", route("Home Assistant"))
	m = route("Home Assistant")
	m.Prefs.HA = false
	m.Prefs.Allowed = false
	snap("Offline", "HA disconnected", m)
	snap("Network", "Wi-Fi and network policy", route("Connectivity"))
	m = route("Connectivity")
	m.Prefs.Wireless = false
	snap("WifiLost", "Wi-Fi disconnected", m)
	snap("Weather", "Visual weather alerts", route("Clock and weather"), "pref/warnings")
	snap("Alerts", "Alarm and notification preferences", route("Alerts"))
	finish("Connectivity")
	prefs := route("Alerts", "announce")
	snap("Announcements", "Unprovisioned alert feed", prefs)
	m = prefs
	m.Bulletins.Policy.Threshold = 4
	snap("Severity", "Tornado threshold", m)
	snap("Room", "Local target and level", prefs, "Delivery")
	m.Bulletins.Policy.Whole = true
	snap("WholeHome", "Whole-home preference", m, "Delivery")
	m.Bulletins.Policy.Quiet = true
	snap("Quiet", "Quiet hours", m, "Quiet hours")
	m.Bulletins.Policy.Override = true
	snap("Override", "Explicit quiet hours override", m, "Quiet hours")
	m = prefs
	m.Bulletins.Health = "Feed unavailable"
	snap("Feed", "Unavailable feed", m)
	m = prefs
	m.Bulletins.History[0] = a.Record{ID: "local-test", Title: "Test announcement", State: "Visual test only"}
	snap("Test", "Visual test only", m, "History")
	finish("Notifications")
	for _, p := range []struct {
		id string
		m  glass.Model
	}{{"Launcher", base}, {"Settings", route()}, {"Display", display}, {"Voice", slot}, {"Access", access}, {"Audio", audio}, {"Network", route("Connectivity")}, {"Privacy", route("Privacy")}, {"Policy", prefs}} {
		m = p.m
		m.Portrait = true
		if p.id == "Launcher" {
			m.Apply("Apps")
		}
		snap("Portrait"+p.id, p.id+" / portrait", m)
	}
	finish("Portrait")
	bundle("EVE-P2.4.zip", files, manifest, thumbs, func(sheet sheetWriter, animate gifWriter) {
		for _, g := range groups {
			if g.name == "Portrait" {
				sheet("Contact"+g.name, g.first, g.last, 3, 424, 700)
			} else {
				sheet("Contact"+g.name, g.first, g.last, 3, 664, 460)
			}
		}
		animate("Navigation", "Launcher", "Settings", "General", "Settings", "Audio", "Output", "Receivers", "Settings", "Alerts", "Announcements")
		animate("DisplayTour", "Settings", "Display", "Brightness", "Saved", "Display", "Timeout", "Sleep")
		animate("VoiceTour", "Settings", "Voice", "Slot", "Word", "Slot", "Pipeline", "Reply", "Streaming", "Buffer")
		animate("ProtectedTour", "Settings", "Protected", "Backoff", "Protected", "Privacy")
	})
}
