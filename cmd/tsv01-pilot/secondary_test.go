//go:build linux && tsv01_pilot && payload && eve_native && !eve_glass_primary

package main

import (
	"image"
	"testing"
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
)

func TestSoftformRemindersControls(t *testing.T) {
	now := time.Now()
	for _, portrait := range []bool{false, true} {
		p := &page{model: glass.Model{Page: "Apps", Portrait: portrait, Prefs: glass.Preferences{Native: true, Enabled: true}, Day: &glass.Daily{}}}
		m := &p.model
		m.Apply("reminders")
		m.Apply("Tasks")
		m.HouseApps.Lists = &glass.AppReply{Lists: []glass.AppSource{{ID: "fixture", Name: "Kitchen reminders"}}}
		f := testSoftPane(t, p, now)
		v := f.view.Viewport()
		band := glass.PilotViewportBand(v, 0)
		if a, _ := band.Hit(v.Bounds.Min.Add(image.Pt(37, 25)), v.Bounds, 0); a != "list/fixture" {
			t.Fatalf("wrong list target: %q", a)
		}
		if m.Apply("list/fixture") != "app/tasks/fixture" {
			t.Fatal("list selection bypassed existing request")
		}
		m.HouseApps.Detail = &glass.AppReply{List: glass.AppSource{ID: "fixture", Name: "Kitchen reminders"},
			Controls: []string{"task-add", "task-done", "task-remove"},
			Items:    []glass.TaskItem{{UID: "open", Name: "Clear counter"}, {UID: "done", Name: "Fill water bottle", Done: true}}}
		testSoftPane(t, p, now)
		if testPaneAction(&p.viewport, "New item").Empty() {
			t.Fatal("add missing")
		}
		m.Apply("New item")
		f = testSoftPane(t, p, now)
		if testPaneAction(&p.viewport, "key/.").Empty() || !testPaneAction(&p.viewport, "Send").Empty() {
			t.Fatal("wrong initial keyboard targets")
		}
		for _, a := range []string{"key/t", "key/e", "key/a", "key/."} {
			if !p.accept(f, a) {
				t.Fatal("typing lost during draft repaint")
			}
			m.Apply(a)
		}
		if m.HouseApps.Draft != "tea." || m.Apply("Send") != "app/task-add/fixture" {
			t.Fatal("incorrect draft or dispatch")
		}
		m.HouseApps.Busy = true
		if p.accept(f, "Send") || !p.accept(f, "Back") {
			t.Fatal("pending request did not fence submit while retaining Back")
		}
		m.HouseApps.Busy = false
		m.Apply("Back")
		m.Apply("task/0")
		testSoftPane(t, p, now)
		if testPaneAction(&p.viewport, "app/task-done/fixture/open").Empty() || testPaneAction(&p.viewport, "app/task-remove/fixture/open").Empty() {
			t.Fatal("capability controls missing")
		}
		m.Apply("Back")
		m.Apply("task/1")
		testSoftPane(t, p, now)
		if !testPaneAction(&p.viewport, "app/task-done/fixture/done").Empty() || testPaneAction(&p.viewport, "app/task-remove/fixture/done").Empty() {
			t.Fatal("wrong controls for completed item")
		}
	}
}

func TestSoftformSupportAndNotifications(t *testing.T) {
	now := time.Now()
	for _, portrait := range []bool{false, true} {
		p := &page{model: glass.Model{Portrait: portrait, Prefs: glass.Preferences{Native: true, Enabled: true}, Day: &glass.Daily{ClockValid: true, Connected: true}}}
		m := &p.model
		m.Admin.Enabled = true
		m.Apply("Settings")
		m.Apply("category/Device status")
		m.Apply("pref/admin")
		testSoftPane(t, p, now)
		if m.Page != "admin" || testPaneAction(&p.viewport, "Back").Empty() {
			t.Fatal("administration guidance missing")
		}
		m.Apply("Administration")
		if m.Page != "admin" || m.HouseAppRoute() != "" {
			t.Fatal("protected route became accessible")
		}
		m.Apply("Back")
		m.Apply("category/Device status")
		m.Apply("pref/Terminal")
		m.Apply("pref/recovery-guide")
		testSoftPane(t, p, now)
		m.Apply("Back")
		if m.Page != "Settings" || m.HouseAppRoute() != "Terminal" {
			t.Fatal("Recovery lost its Settings return path")
		}
		m.ObserveAppNotice(now, glass.AppContent{ID: "notice", Name: "Entry", Status: "Device notification", Description: "Device state changed."})
		m.Apply("Notifications")
		testSoftPane(t, p, now)
		if testPaneAction(&p.viewport, "Unread").Empty() || testPaneAction(&p.viewport, "Ack/1.1").Empty() {
			t.Fatal("notification inbox targets missing")
		}
		m.Apply("View/1.1")
		testSoftPane(t, p, now)
		if testPaneAction(&p.viewport, "Dismiss/1.1").Empty() {
			t.Fatal("notification details lost Dismiss")
		}
		m.Apply("Ack/1.1")
		testSoftPane(t, p, now)
		if !testPaneAction(&p.viewport, "Ack/1.1").Empty() {
			t.Fatal("acknowledged item still exposes Acknowledge")
		}
	}
}
