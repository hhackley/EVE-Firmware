package main

import (
	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/house"
	"github.com/ygelfand/LANovo/internal/terminal"
	"image"
	"time"
)

func adminPreview() {
	now := time.Date(2026, 12, 13, 10, 24, 0, 0, time.UTC)
	manifest := collection{Fixture: "Glass host renderer. Synthetic administration, health, protected prompts and release states. No household connections or hardware.", Animations: map[string][]string{}}
	thumbs := map[string]*image.RGBA{}
	var files []string
	type group struct {
		name        string
		first, last int
	}
	var groups []group
	start := 0
	finish := func(name string) { groups = append(groups, group{name, start, len(files)}); start = len(files) }
	snap := func(id, label string, m glass.Model) {
		img := glass.Render(m, now).RGBA
		save(id, img)
		files = append(files, id+".png")
		manifest.Screens = append(manifest.Screens, capture{id + ".png", label, m.Page, "internal/glass/{admin,diagnostics,maintenance,release,utilities,household,view}.go", img.Rect.Dx(), img.Rect.Dy()})
		thumbs[id] = scale(img, img.Rect.Dx()/2, img.Rect.Dy()/2)
	}
	l := house.Fixture()
	s := house.VideoFixture()
	base := glass.Model{Voice: true, Known: true, Demo: glass.Fixtures(now, 3), Media: glass.Playback{Enabled: true}, Line: glass.Line{Enabled: true}, Prefs: glass.Preferences{Enabled: true}}
	base.Management.Config.Name = "Display 01"
	base.Management.Config.Room = "Studio"
	base.Management.State = "Connected"
	base.ObserveDay(&glass.Daily{ClockValid: true, Connected: true, Weather: glass.Conditions{Temperature: "68 F", Title: "Clear"}}, now)
	base.House.Catalog = l.Discover()
	base.House.Layout = glass.Layout{Version: 1, Widgets: [6]string{"This room", "Favorites", "Availability"}, Favorites: [8]string{"light.desk", "sensor.air"}}
	base.SyncVideo(s, true)
	route := func(m glass.Model, actions ...string) glass.Model {
		for _, a := range actions {
			m.Apply(a)
		}
		return m
	}
	base.Admin = glass.Administration{Enabled: true, Hardware: "Lenovo ThinkSmart View", ShortID: "00000001", Channel: "stable", LastSync: now.Add(-time.Minute), Now: now, Everyday: glass.EverydayFixture()}
	base.Management.Config.Revision = 12
	base.Firmware = "0.0.13"
	launch := route(base, "Apps")
	admin := route(launch, "admin")
	snap("Administration", "Local administration", admin)
	snap("Device", "Device information", route(admin, "Device information"))
	snap("Connection", "Connection and fleet scope", route(admin, "Connection"))
	enrollment := route(admin, "Enrollment")
	snap("Enrollment", "Enrollment overview", enrollment)
	lab := glass.EnrollmentLab{Sequence: [10]glass.Enrollment{glass.NeedsGrant, glass.InProgress, glass.Enrolled, glass.ExpiredGrant, glass.NoConnection, glass.BadCertificate, glass.WrongProtocol, glass.Removed, glass.Inactive, glass.Intervention}}
	for i, name := range []string{"Required", "Enrolling", "Success", "Expired", "Offline", "Certificate", "Protocol", "Revoked", "Disabled", "Intervention"} {
		m := enrollment
		m.Admin.Demo = lab.Sequence[i]
		m.Management = lab.Next()
		snap(name, name+" / enrollment", m)
	}
	finish("Administration")
	diag := route(launch, "diagnostics")
	d := &diag.Admin.Diagnostics
	d.Metrics = glass.Metrics{At: now, CPU: "24%", Memory: "58%", Storage: "1480 MiB", Temperature: "44 C", Signal: "-56 dBm", Uptime: "6h 42m", HA: glass.Healthy, Wifi: glass.Healthy, Audio: glass.Healthy, Wake: glass.Degraded}
	diag.Line.Camera = true
	d.Timing = [6]int{180, 205, 650, 850, 0, 2450}
	d.Stages = [7]glass.Health{glass.Healthy, glass.Healthy, glass.Healthy, glass.Healthy, glass.Healthy, glass.Healthy, glass.UnknownHealth}
	for i, c := range []glass.EventCode{glass.LinkLost, glass.VoiceTimeout, glass.SyncOK, glass.VoiceCancelled, glass.DeliveryFailed} {
		d.Record(now.Add(time.Duration(i-5)*time.Minute), c)
	}
	snap("Diagnostics", "Diagnostic overview", diag)
	for _, p := range [][2]string{{"Metrics", "System metrics"}, {"Network", "Network"}, {"Audio", "Audio and display"}, {"Services", "Services"}, {"Voice", "Voice stages"}, {"Events", "Event history"}} {
		snap(p[0], p[1], route(diag, p[1]))
	}
	snap("Timings", "Voice milestones", route(diag, "Voice stages", "Voice timing"))
	snap("Filter", "Recent voice failures", route(diag, "Event history", "filter0", "filter1", "filter1", "filter2"))
	m := diag
	m.Admin.Metrics = glass.Metrics{}
	snap("Unavailable", "Unavailable metrics", route(m, "System metrics"))
	m = diag
	m.Admin.Stale = true
	snap("Stale", "Stale metrics", route(m, "System metrics"))
	m = diag
	m.Management.State = terminal.Offline
	m.Admin.HA = glass.Disconnected
	snap("Disconnected", "Disconnected services", route(m, "Services"))
	finish("Diagnostics")
	updates := route(admin, "Updates")
	snap("Updates", "Installed version and channel", updates)
	release := route(updates, "Release simulation")
	m = release
	for _, id := range []string{"Available", "Progress", "Downloaded", "Verifying", "Checksum", "Publisher", "Compatible", "Authorized", "Installed", "RestartRequired"} {
		label, _ := m.Admin.Release.Status()
		snap(id, label, m)
		m.Apply("Advance simulation")
	}
	for _, id := range []string{"Mismatch", "Unverified", "Incompatible", "Approval", "Interrupted", "Failed", "RecoveryRequired", "Invalid"} {
		m = release
		r := &m.Admin.Release
		switch id {
		case "Mismatch":
			r.Mismatch = true
		case "Unverified":
			r.Unsigned = true
		case "Incompatible":
			r.Incompatible = true
		case "Approval":
			r.Denied = true
		case "Interrupted":
			r.Step()
			r.Interrupted = true
		case "Failed":
			r.Failed = true
		case "RecoveryRequired":
			r.Recovery = true
		case "Invalid":
			r.Invalid = true
		}
		for range 10 {
			r.Step()
		}
		label, _ := r.Status()
		snap(id, label, m)
	}
	finish("Updates")
	maint := route(admin, "Maintenance")
	snap("Maintenance", "Protected simulations", maint)
	request := route(maint, "Restart application")
	snap("Protected", "Waiting for local authorization", request)
	authorized := func(action string) glass.Model {
		v := route(maint, action)
		v.ResolveTask(v.Admin.Serial, true, v.Admin.Deadline.Add(-time.Second))
		return v
	}
	m = authorized("Restart application")
	snap("Restart", "Restart consequence", m)
	snap("Cancelled", "Cancelled request", route(m, "Cancel request"))
	snap("Reset", "Dashboard reset consequence", authorized("Reset dashboard"))
	snap("Original", "Original interface handoff simulation", route(authorized("Original LANovo"), "Confirm simulation"))
	snap("Recovery", "Recovery guidance", route(authorized("Recovery guide"), "Confirm simulation"))
	m = authorized("Reboot terminal")
	m.Admin.SimulateFailure = true
	snap("RecoveryFailure", "Simulated failure", route(m, "Confirm simulation"))
	m = request
	m.ResolveTask(m.Admin.Serial, false, m.Admin.Deadline.Add(-time.Second))
	snap("Denied", "Authorization denied", m)
	m = request
	m.CheckTask(m.Admin.Deadline)
	snap("ExpiredAccess", "Authorization expired", m)
	finish("Maintenance")
	snap("Launcher", "Application launcher", launch)
	apps := route(launch, "everyday")
	snap("Everyday", "Everyday apps", apps)
	snap("Shopping", "Synthetic checklist", route(apps, "Shopping"))
	snap("Checked", "Local simulated completion", route(apps, "Shopping", "check0"))
	review := glass.WithEverydayReview(launch, now, false)
	snap("Calendar", "Synthetic agenda", route(review, "calendar"))
	snap("Recipes", "Sample recipes", route(review, "recipes"))
	snap("Steps", "Recipe steps", route(review, "recipes", "recipe/0", "Cooking"))
	snap("Layouts", "Dashboard access requirements", route(apps, "Native layouts"))
	snap("Privacy", "Restricted capabilities", route(apps, "Privacy"))
	snap("Missing", "Missing integration", route(launch, "recipes"))
	m = admin
	m.Apply("About LANovo")
	id := m.Admin.Serial
	t := m.Admin.Deadline.Add(-time.Second)
	m.ResolveTask(id, true, t)
	m.OpenAbout(id, t, func() bool { return false })
	snap("Handoff", "Native page unavailable", m)
	finish("Applications")
	for _, p := range []struct {
		name string
		m    glass.Model
	}{{"Launcher", launch}, {"Admin", admin}, {"Device", route(admin, "Device information")}, {"Health", diag}, {"History", route(diag, "Event history")}, {"Update", release}, {"Maintenance", maint}, {"Confirm", authorized("Reboot terminal")}, {"Apps", apps}} {
		p.m.Portrait = true
		snap("Portrait"+p.name, p.name, p.m)
	}
	finish("Portrait")
	bundle("EVE-P2.6.zip", files, manifest, thumbs, func(sheet sheetWriter, animate gifWriter) {
		for _, g := range groups {
			if g.name == "Portrait" {
				sheet("Contact"+g.name, g.first, g.last, 3, 424, 700)
			} else {
				sheet("Contact"+g.name, g.first, g.last, 3, 664, 460)
			}
		}
		animate("AdministrationTour", "Launcher", "Administration", "Device", "Connection", "Enrollment", "Required", "Enrolling", "Success")
		animate("DiagnosticsTour", "Diagnostics", "Metrics", "Network", "Services", "Voice", "Timings", "Events", "Filter")
		animate("UpdateTour", "Updates", "Available", "Progress", "Downloaded", "Verifying", "Checksum", "Publisher", "Compatible", "Authorized", "Installed", "RestartRequired")
		animate("RecoveryTour", "Administration", "Maintenance", "Protected", "Restart", "Cancelled", "Maintenance", "Recovery")
		animate("EverydayTour", "Launcher", "Everyday", "Shopping", "Checked", "Everyday", "Calendar", "Everyday", "Recipes", "Steps")
	})
}
