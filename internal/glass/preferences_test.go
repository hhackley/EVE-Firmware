package glass

import (
	"slices"
	"testing"
	"time"
)

func settingsModel() Model {
	m := Model{Day: &Daily{}, Line: Line{Enabled: true}, Prefs: Preferences{Enabled: true, Board: true, Sensor: true, Brightness: 65, Timeout: "1m", HA: true, Allowed: true, Voices: [2]VoiceOptions{{Listen: 15, Think: 90, Buffer: 650, Sensitivity: 65}, {Listen: 20, Think: 100, Buffer: 850, Sensitivity: 60}}}, Media: Playback{Enabled: true, Board: true}}
	m.Apply("Settings")
	return m
}
func stage(t *testing.T, m *Model, key string) {
	t.Helper()
	if m.Apply("pref/"+key) != "protected-setting" {
		t.Fatal("missing gate", key)
	}
	if _, external := m.AuthorizedSetting(); external {
		t.Fatal("expected navigation", key)
	}
}
func TestSettingsNavigation(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		m := settingsModel()
		m.Portrait = portrait
		m.Admin.Enabled = true
		v := Render(m, time.Time{})
		if len(v.targets) != len(settingsCategories)+3 {
			t.Fatal(len(v.targets))
		}
		for _, hit := range v.targets {
			if hit.Dx() < 48 || hit.Dy() < 48 || !hit.In(v.Rect) {
				t.Fatal(hit)
			}
			pt := hit.Rectangle.Min.Add(hit.Rectangle.Size().Div(2))
			if v.Tap(pt.X, pt.Y) != hit.action {
				t.Fatal("overlap")
			}
			if !slices.ContainsFunc(settingsCategories[:], func(c settingsCategory) bool { return hit.action == "category/"+c.route }) {
				continue
			}
			n := m
			if n.Apply(hit.action) != "" || n.UI.Pending != "" {
				t.Fatal("category read requested device approval", hit)
			}
			if n.Page == "Settings" {
				if n.Nav.Depth != 1 {
					t.Fatal("missing category detail", hit)
				}
				n.Apply("Back")
				if n.Nav.Depth != 0 {
					t.Fatal(hit)
				}
			} else if n.Page != "admin" && n.Page != "diagnostics" {
				t.Fatal("wrong destination", hit)
			}
		}
		stage(t, &m, "Voice")
		stage(t, &m, "Slot 2")
		stage(t, &m, "Reply")
		if m.UI.Slot != 1 {
			t.Fatal("slot")
		}
		m.Apply("pref/buffer")
		m.Apply("More")
		if m.UI.Draft != 900 {
			t.Fatal("step")
		}
		m.Apply("Back")
		if m.Nav.route() != "Reply" || m.UI.Editing.Key != "" {
			t.Fatal("modal")
		}
		m.Apply("Notifications")
		m.Apply("Back")
		if m.Nav.route() != "Reply" || m.Page != "Settings" {
			t.Fatal("return")
		}
		m.Observe(Line{State: "ringing"})
		if m.Apply("pref/buffer") != "" {
			t.Fatal("ringing")
		}
		m.Observe(Line{})
		m.Apply("Done")
		if m.Nav.route() != "Reply" {
			t.Fatal("restoration")
		}
		m.Apply("Home")
		if m.Nav.Depth != 0 || m.Page != "" {
			t.Fatal("home")
		}
	}
}
func TestSettingsGuard(t *testing.T) {
	m := settingsModel()
	m.Prefs.Locked = true
	if m.Apply("pref/Display") != "" || m.Nav.Depth != 0 || m.Apply("Continue") != "protected-setting" {
		t.Fatal("guard")
	}
	m.Prefs.Waiting = true
	if m.Apply("Continue") != "" {
		t.Fatal("backoff")
	}
	m.Apply("Back")
	for _, k := range []string{"pref/brightness", "pref/known_voices", "pref/recordings", "pref/follow_up", "pref/pin", "Device settings", "Apply", "Continue", "pref/word", "pref/level1"} {
		if m.Apply(k) != "" || m.UI.Pending != "" || m.UI.Editing.Key != "" {
			t.Fatal(k)
		}
	}
	m.Prefs.Locked = false
	m.Prefs.Waiting = false
	stage(t, &m, "Display")
	m.Prefs.Board = false
	m.Apply("pref/brightness")
	if m.UI.Editing.Key != "" {
		t.Fatal("board")
	}
	m.Prefs.Board = true
	m.Apply("pref/brightness")
	m.Apply("value/0")
	if m.UI.Draft != 65 || m.UI.Hint == "" {
		t.Fatal("floor")
	}
	m.Apply("value/10")
	if m.Apply("Apply") != "protected-setting" {
		t.Fatal("apply")
	}
	m.Prefs.Brightness = 80
	if _, ok := m.SettingRequest(); ok {
		t.Fatal("stale write")
	}
	m.Apply("Home")
	if _, ok := m.SettingRequest(); ok {
		t.Fatal("back bypass")
	}
}
func TestSettingsPrivacyAndMotion(t *testing.T) {
	m := settingsModel()
	stage(t, &m, "Privacy")
	for _, o := range m.options() {
		if o.Key != "" && o.Key != "pin" {
			t.Fatal(o)
		}
	}
	m.Apply("Home")
	m.Management.Config.Indicator = "pulse"
	m.Known = true
	m.Voice = true
	m.Phase = "Listening"
	m.Reduced = true
	if m.FrameActive() || m.Status() != "Listening" {
		t.Fatal("motion")
	}
	m.Muted = true
	if m.Apply("Talk") != "" {
		t.Fatal("mute")
	}
}
func TestSettingsAnnouncementRoute(t *testing.T) {
	m := settingsModel()
	m.Bulletins.Health = "Not configured"
	stage(t, &m, "Alerts")
	stage(t, &m, "announce")
	if m.Page != "Notifications" || m.Nav.route() != "Announcements" {
		t.Fatal("wrong drawer")
	}
	m.Apply("Back")
	m.Apply("Back")
	if m.Page != "Settings" || m.Nav.route() != "Alerts" {
		t.Fatal("return path")
	}
}
func TestSettingsLinksAndReadOnly(t *testing.T) {
	for _, c := range []struct {
		path    []string
		key     string
		allowed bool
	}{
		{[]string{"General"}, "room", false},
		{[]string{"Voice", "Slot 1"}, "word", true},
		{[]string{"Voice", "Slot 2"}, "pipeline", true},
		{[]string{"Voice", "Slot 1", "Reply"}, "recordings", false},
		{[]string{"Voice", "Input"}, "commands", false},
		{[]string{"Audio", "Outputs", "Receivers"}, "AirPlay", false},
		{[]string{"Audio", "Outputs", "Receivers"}, "Output", true},
		{[]string{"Connectivity"}, "network", true},
		{[]string{"Intercom"}, "calls", true},
		{[]string{"Display", "Sleep"}, "night", true},
		{[]string{"Clock and weather"}, "entity", true},
		{[]string{"Alerts"}, "alarms", true},
	} {
		m := settingsModel()
		for _, name := range c.path {
			stage(t, &m, name)
		}
		if got := m.Apply("pref/" + c.key); (got == "protected-setting") != c.allowed {
			t.Fatal(c, got)
		}
		if c.allowed {
			if _, ok := m.SettingRequest(); !ok {
				t.Fatal(c)
			}
		}
	}
	m := settingsModel()
	stage(t, &m, "Device")
	stage(t, &m, "enroll")
	if m.Page != "Enrollment" {
		t.Fatal(m.Page)
	}
	m.Apply("Recovery")
	if m.Page != "Recovery" || m.Apply("Device settings") != "" {
		t.Fatal("recovery guide issued a native settings request")
	}
}
func TestSettingsDisplayTouches(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		m := settingsModel()
		m.Portrait = portrait
		stage(t, &m, "Display")
		m.Apply("pref/brightness")
		v := Render(m, time.Time{})
		if (v.Rect.Dy() > v.Rect.Dx()) != portrait {
			t.Fatal("orientation")
		}
		for _, h := range v.targets {
			if !h.In(v.Rect) || h.Dx() < 48 || h.Dy() < 48 {
				t.Fatal(h)
			}
		}
		slider := v.preferenceSlider
		if !slider.In(v.Rect) || slider.Dy() < 48 || v.Tap(slider.Max.X-1, slider.Min.Y) != "value/100" {
			t.Fatal("slider bounds or endpoint", slider)
		}
		m.Apply(v.Tap(slider.Min.X, slider.Min.Y))
		if m.UI.Draft != 10 {
			t.Fatal("brightness floor")
		}
		m.Apply("Cancel")
		m.Apply("pref/after")
		m.Apply("More")
		if m.UI.Editing.Display(m.UI.Draft) != "2m" {
			t.Fatal("idle timeout")
		}
		m.Apply("Cancel")
		m.Prefs.Automatic = true
		m.Prefs.Brightness = 0
		m.Apply("pref/auto")
		if m.UI.Editing.Key != "" {
			t.Fatal("black screen risk")
		}
	}
}
