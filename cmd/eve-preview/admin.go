package main

import (
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/terminal"
)

func adminPreview() {
	now := time.Date(2026, 12, 12, 10, 54, 0, 0, time.UTC)
	for _, orientation := range []string{"landscape", "portrait"} {
		m := glass.Model{Portrait: orientation == "portrait", Firmware: "0.0.13"}
		m.Admin.Enabled = true
		m.Prefs.Enabled = true
		m.Prefs.Locked = true
		show := func(name string, model glass.Model) {
			save("admin-"+orientation+"-"+name, glass.Render(model, now).RGBA)
		}
		m.Apply("Apps")
		m.Apply("admin")
		show("locked", m)
		direct := m
		direct.Page = "Device information"
		show("direct-rejected", direct)
		for i, config := range []terminal.Config{
			{},
			{Name: "Fixture A", Room: "Sample room A", Revision: 31, Brightness: 70, Idle: 120, Interval: 60},
			{Name: "Fixture B", Room: "Sample room B", Revision: 73, Brightness: 45, Idle: 240, Interval: 90},
		} {
			fixture := m
			fixture.Management = glass.ManagementPresentation(terminal.Snapshot{State: terminal.Connected, Config: config})
			show([]string{"metadata-absent", "metadata-populated", "metadata-changed"}[i], fixture)
		}
		m.Nav = glass.Navigation{Stack: [8]string{"Maintenance"}, Depth: 1, Sheet: "Confirm simulation", Selected: "Reboot terminal"}
		m.Management = glass.ManagementPresentation(terminal.Snapshot{State: terminal.Revoked})
		m.EnforceAdministrationBoundary()
		show("withdrawal", m)
		m.Apply("Home")
		m.Apply("Enrollment")
		m.Apply("Recovery")
		show("recovery-guide", m)
	}
}
