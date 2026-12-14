package glass

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/ygelfand/LANovo/internal/announcement"
	"github.com/ygelfand/LANovo/internal/terminal"
)

func TestSettingsCheckpointCapabilities(t *testing.T) {
	m := settingsModel()
	m.Prefs.Locked = true
	for _, c := range []struct{ route, option string }{
		{"Display", "brightness"}, {"Display", "after"}, {"Display", "hours"}, {"Display", "size"},
		{"Audio", "level0"}, {"Audio", "level1"}, {"Audio", "level2"}, {"Audio", "level3"}, {"Audio", "level4"},
		{"Accessibility", "motion"},
	} {
		d := m
		d.Prefs.Size = "medium"
		if d.Apply("category/"+c.route) != "" || d.Apply("pref/"+c.option) != "" || d.UI.Editing.Key != c.option {
			t.Fatal("could not stage", c)
		}
		if !d.UI.Editing.Toggle {
			d.Apply("More")
		}
		if d.Apply("Apply") != "protected-setting" || d.Apply("Apply") != "" {
			t.Fatal("apply should request one protected call", c)
		}
		if request, ok := d.SettingRequest(); !ok || request.Key != c.option {
			t.Fatal("wrong request", c, request)
		}
		d.Apply("Home")
		if _, ok := d.SettingRequest(); ok {
			t.Fatal("request survived departure", c)
		}
	}
	m.Apply("category/Display")
	m.Prefs.Board = false
	if m.Apply("pref/brightness") != "" || m.UI.Editing.Key != "" {
		t.Fatal("unavailable brightness editor")
	}
	m.Prefs.Timeout = "unrecognized"
	if m.Apply("pref/after") != "" || m.UI.Editing.Key != "" {
		t.Fatal("unavailable timeout editor")
	}
	m.Apply("category/Audio")
	m.Media.Enabled = false
	if m.Apply("pref/level1") != "" || m.UI.Editing.Key != "" {
		t.Fatal("unavailable mixer write")
	}
	m.Apply("category/Appearance")
	for _, profile := range settingsProfiles {
		if got := m.Apply(profile.action); got != "" || m.FPS != profile.fps || m.UI.Pending != "" {
			t.Fatal("quality escaped session", profile, got)
		}
	}
	m.Apply("category/Assistant")
	if m.Apply("quality/high") != "" || m.FPS != 4 {
		t.Fatal("quality action escaped its page")
	}
	for _, o := range m.options() {
		if o.Key != "" {
			t.Fatal("assistant availability has an action", o)
		}
	}
	m.Apply("category/Privacy")
	m.Prefs.CameraPresent = true
	for _, c := range []struct {
		known, covered bool
		status         string
	}{{false, true, "Position unknown"}, {true, true, "Cover closed"}, {true, false, "Cover open"}} {
		m.Prefs.CameraKnown, m.Prefs.CameraCovered = c.known, c.covered
		if cameraPrivacy(m.Prefs) != c.status || m.Apply("pref/camera") != "" {
			t.Fatal(c)
		}
	}
	m.Known, m.Muted, m.Voice = true, true, true
	if assistantAvailability(m) != "Blocked by microphone privacy" || m.Apply("Talk") != "" {
		t.Fatal("privacy did not inhibit voice")
	}
	m.Apply("category/Terminal")
	if m.Apply("pref/recovery-guide") != "" || m.Page != "Recovery" || m.Apply("Back") != "" || m.Nav.route() != "Terminal" {
		t.Fatal("public recovery guide should round trip without native admission")
	}
}

func TestSettingsCheckpointGeometry(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		t.Run(choose(portrait, "portrait", "landscape"), func(t *testing.T) {
			m := settingsModel()
			m.Admin.Enabled, m.Portrait = true, portrait
			for _, scene := range []string{"", "Display", "Audio", "Privacy", "Accessibility", "Appearance", "Assistant", "Terminal", "Connectivity", "More preferences", "admin", "Recovery"} {
				model := m
				if scene == "Recovery" {
					model.Apply("category/Terminal")
					model.Apply("pref/recovery-guide")
				} else if scene != "" {
					model.Apply("category/" + scene)
				}
				v := Render(model, time.Time{})
				for i, hit := range v.targets {
					center := hit.Min.Add(hit.Size().Div(2))
					if !hit.In(v.Rect) || hit.Dx() < 48 || hit.Dy() < 48 || v.Tap(center.X, center.Y) != hit.action {
						t.Fatalf("%s: invalid target %+v", scene, hit)
					}
					for _, other := range v.targets[:i] {
						if hit.Overlaps(other.Rectangle) {
							t.Fatalf("%s: %q overlaps %q", scene, hit.action, other.action)
						}
					}
				}
				if scene == "admin" || scene == "Recovery" {
					if len(v.targets) != 3 {
						t.Fatal(scene, v.targets)
					}
					for _, action := range []string{"Back", "Apps", "Home"} {
						if !findTap(v, action) {
							t.Fatal(scene, action)
						}
					}
					if v.Tap(v.Rect.Dx()/2, 290) != "" || v.Tap(v.Rect.Dx()/2, v.Rect.Dy()-112) != "" {
						t.Fatal("guide unexpectedly registered a touch target")
					}
				}
			}
			m.Page = "Apps"
			for _, tile := range m.tiles() {
				if tile.id == "admin" && tile.enabled && tile.status == "LANovo only" {
					v := Render(m, time.Time{})
					if !findTap(v, "admin") || m.Apply("admin") != "" || m.Page != "admin" {
						t.Fatal("launcher did not open the public notice")
					}
					return
				}
			}
			t.Fatal("missing native-only launcher status")
		})
	}
}

func TestSettingsCheckpointMetadata(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 54, 0, 0, time.UTC)
	for _, portrait := range []bool{false, true} {
		t.Run(choose(portrait, "portrait", "landscape"), func(t *testing.T) {
			for _, route := range []string{"", "Terminal", "Privacy", "Connectivity", "admin", "Recovery", "Announcements", "Device information"} {
				m := settingsModel()
				m.Admin.Enabled, m.Portrait = true, portrait
				m.Management.State = terminal.Connected
				m.Management.Config = terminal.Config{Locale: "en-US", Zone: "America/Chicago", Indicator: "pulse"}
				switch route {
				case "Recovery", "Device information":
					m.Page = route
				case "Announcements":
					m.Apply("Announcements")
					m.ObserveBulletins(Bulletin{Policy: announcement.Policy{Room: "Private sample room"}}, now)
					if m.Bulletins.Policy.Room != "" {
						t.Fatal("native room policy entered the Glass projection")
					}
				case "":
				default:
					m.Apply("category/" + route)
				}
				want := Render(m, now)
				m.Management.Config.Name, m.Management.Config.Room = "Private fixture", "Fixture space"
				m.Management.Config.Revision, m.Management.Config.Interval = 73, 90
				got := Render(m, now)
				if !slices.Equal(want.targets, got.targets) || !bytes.Equal(want.Pix, got.Pix) {
					t.Fatal("metadata appeared in shared presentation", route)
				}
				if route == "admin" || route == "Recovery" {
					h := sha256.New()
					for _, target := range want.targets {
						fmt.Fprintf(h, "%d,%d,%d,%d,%s\n", target.Min.X, target.Min.Y, target.Max.X, target.Max.Y, target.action)
					}
					t.Logf("guide=%s portrait=%t touch=%x", route, portrait, h.Sum(nil))
				}
			}
		})
	}
}
