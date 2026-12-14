package main

import (
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/terminal"
)

func p3e1SettingsPreview() {
	now := time.Date(2026, 12, 12, 10, 54, 0, 0, time.UTC)
	for _, orientation := range []string{"landscape", "portrait"} {
		base := glass.Model{
			Portrait: orientation == "portrait", Firmware: "0.0.13",
			Known: true, Voice: true, Reduced: true, FPS: 15,
			Prefs: glass.Preferences{
				Enabled: true, Locked: true, Board: true, Brightness: 65,
				Timeout: "5m", Saver: "Native clock", Hours24: true, Size: "medium", Model: "ThinkSmart View",
				HA: true, Wireless: true, CameraPresent: true, CameraKnown: true, CameraCovered: true,
				Zone: "America/Chicago",
			},
			Media: glass.Playback{Enabled: true, Board: true, Levels: [5]int{55, 70, 65, 75, 40}},
			Management: terminal.Snapshot{State: terminal.Connected, Config: terminal.Config{
				Locale: "en-US", Zone: "America/Chicago", Indicator: "pulse",
			}},
		}
		base.Admin.Enabled = true
		show := func(id string, model glass.Model) {
			save("settings-"+orientation+"-"+id, glass.Render(model, now).RGBA)
		}
		base.Apply("Apps")
		base.Apply("Settings")
		show("overview", base)
		for _, scene := range []struct{ id, route string }{
			{"display", "Display"}, {"sound", "Audio"}, {"privacy", "Privacy"},
			{"accessibility", "Accessibility"}, {"quality", "Appearance"},
			{"assistant", "Assistant"}, {"terminal", "Terminal"}, {"connectivity", "Connectivity"},
		} {
			m := base
			m.Apply("category/" + scene.route)
			show(scene.id, m)
		}
		display := base
		display.Apply("category/Display")
		unsupported := display
		unsupported.Prefs.Board = false
		show("unavailable", unsupported)
		display.Apply("pref/brightness")
		display.Apply("value/37")
		show("brightness-draft", display)

		admin := base
		admin.Apply("Apps")
		admin.Apply("admin")
		show("administration", admin)
		protected := admin
		protected.Management.Config.Name = "Private fixture"
		protected.Management.Config.Room = "Fixture space"
		protected.Management.Config.Revision = 73
		protected.Management.Config.Interval = 90
		show("metadata-equivalence", protected)
		protected.Page = "Device information"
		show("direct-rejected", protected)
		recovery := base
		recovery.Apply("category/Terminal")
		recovery.Apply("pref/recovery-guide")
		show("recovery", recovery)
	}
}
