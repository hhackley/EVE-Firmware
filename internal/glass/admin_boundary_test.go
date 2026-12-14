package glass

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/ygelfand/LANovo/internal/house"
	"github.com/ygelfand/LANovo/internal/terminal"
)

func TestAdministrationAdmission(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		t.Run(choose(portrait, "portrait", "landscape"), func(t *testing.T) {
			m := Model{Portrait: portrait}
			m.Admin.Enabled = true
			m.Prefs.Enabled = true
			m.Prefs.Locked = true
			m.Apply("Apps")
			apps := Render(m, time.Time{})
			if !findTap(apps, "admin") {
				t.Fatal("missing Administration launcher")
			}
			m.Apply("admin")
			locked := Render(m, time.Time{})
			if m.Page != "admin" || len(locked.targets) != 3 || !findTap(locked, "Back") || !findTap(locked, "Apps") {
				t.Fatal("expected the public unavailable notice with exit controls")
			}
			for _, action := range []string{"admin", "Device information", "Connection", "Enrollment", "Updates", "Maintenance", "About LANovo", "Recovery", "Original LANovo", "Confirm simulation", "Device settings"} {
				if effect := m.Apply(action); effect != "" || m.Page != "admin" || m.Nav != (Navigation{}) {
					t.Fatalf("action %q escaped the unavailable notice: %q", action, effect)
				}
			}
			m.Nav = Navigation{Stack: [8]string{"Maintenance"}, Depth: 1, Sheet: "Confirm simulation", Selected: "Reboot terminal"}
			m.UI.Pending = "network"
			retained := Render(m, time.Time{})
			if !bytes.Equal(retained.Pix, locked.Pix) || !slices.Equal(retained.targets, locked.targets) {
				t.Fatal("retained administrative route or modal changed presentation")
			}
			m.Portrait = !portrait
			m.Apply("Back")
			if m.Page != "Apps" || m.Nav != (Navigation{}) || m.UI != (SettingsUI{}) {
				t.Fatal("back restored a protected selection")
			}
			m.Apply("admin")
			m.Apply("Home")
			m.Apply("Device information")
			if m.Page != "" {
				t.Fatal("stale action restored a protected route")
			}
			m.Apply("Apps")
			m.Apply("Settings")
			m.Apply("pref/General")
			m.AuthorizedSetting()
			if m.Page != "Settings" || m.Nav.route() != "General" {
				t.Fatal("ordinary settings unavailable")
			}
			m.Apply("Home")
			m.Apply("Enrollment")
			recovery := Render(m, time.Time{})
			if !findTap(recovery, "Recovery") {
				t.Fatal("missing recovery guide")
			}
			m.Apply("Recovery")
			if m.Page != "Recovery" || findTap(Render(m, time.Time{}), "Device settings") {
				t.Fatal("recovery guide unexpectedly issued a native operation")
			}
			for _, route := range []string{"Administration", "Device information", "Connection", "Updates", "Release simulation", "Maintenance", "About LANovo"} {
				direct := m
				direct.Page = route
				direct.Nav = Navigation{Sheet: "Confirm simulation"}
				clean := direct
				clean.Page, clean.Nav = "Apps", Navigation{}
				want, got := Render(clean, time.Time{}), Render(direct, time.Time{})
				if !bytes.Equal(want.Pix, got.Pix) || !slices.Equal(want.targets, got.targets) {
					t.Fatalf("direct route %q did not fall back to Apps", route)
				}
			}
		})
	}
}

func TestAdministrationMetadataEquivalence(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 54, 0, 0, time.UTC)
	fixtures := []terminal.Config{
		{},
		{Name: "Fixture A", Room: "Sample room A", Revision: 31, Brightness: 70, Idle: 120, Interval: 60},
		{Name: "Fixture B", Room: "Sample room B", Revision: 73, Brightness: 45, Idle: 240, Interval: 90},
	}
	for _, portrait := range []bool{false, true} {
		t.Run(choose(portrait, "portrait", "landscape"), func(t *testing.T) {
			base := Model{Portrait: portrait, Firmware: "0.0.13"}
			base.Admin.Enabled, base.Prefs.Enabled, base.Prefs.Locked = true, true, true
			for _, route := range []struct{ page, detail string }{
				{"admin", ""}, {"Device information", ""}, {"", ""}, {"Apps", ""},
				{"System", ""}, {"Settings", "General"}, {"Settings", "Connectivity"},
				{"diagnostics", "Services"}, {"house", ""}, {"house", "This room"},
				{"Enrollment", ""}, {"Recovery", ""},
			} {
				m := base
				m.Page = route.page
				if route.detail != "" {
					m.Nav.push(route.detail)
				}
				if route.page == "house" {
					m.ObserveHouse(house.Fixture().Discover(), false)
				}
				m.Management = terminal.Snapshot{State: terminal.Connected}
				want := Render(m, now)
				for _, config := range fixtures[1:] {
					m.Management.Config = config
					got := Render(m, now)
					if !bytes.Equal(want.Pix, got.Pix) || !slices.Equal(want.targets, got.targets) {
						t.Fatalf("%+v: raw management fixture changed pixels or touch geometry", route)
					}
					if got.previous.Management != ManagementPresentation(m.Management) && got.previous != (Model{}) {
						t.Fatalf("%+v: retained rendering inputs include protected data", route)
					}
				}
				if route.page == "admin" {
					h := sha256.New()
					for _, target := range want.targets {
						fmt.Fprintf(h, "%d,%d,%d,%d,%s\n", target.Min.X, target.Min.Y, target.Max.X, target.Max.Y, target.action)
					}
					t.Logf("admin width=%d height=%d pixels=%x touch=%x targets=%v", want.Rect.Dx(), want.Rect.Dy(), sha256.Sum256(want.Pix), h.Sum(nil), want.targets)
				}
			}
		})
	}
}

func BenchmarkAdministrationBoundary(b *testing.B) {
	for _, portrait := range []bool{false, true} {
		for _, route := range []string{"Apps", "admin"} {
			b.Run(choose(portrait, "portrait", "landscape")+"/"+route, func(b *testing.B) {
				m := Model{Page: route, Portrait: portrait}
				m.Admin.Enabled = true
				m.Management.State = terminal.Connected
				var v View
				v.Draw(m, time.Time{})
				b.ReportAllocs()
				b.ResetTimer()
				for range b.N {
					v.Draw(m, time.Time{})
				}
			})
		}
	}
}
