//go:build linux && tsv01_pilot && payload && eve_native && !eve_glass_primary

package main

import (
	"context"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/terminal"
)

func TestSoftformDeviceReadouts(t *testing.T) {
	now := time.Now()
	for _, portrait := range []bool{false, true} {
		n, p := projection(), new(page)
		n.refresh(p, now)
		n.path = t.TempDir() + "/preferences.json"
		m := &p.model
		m.Portrait = portrait
		n.apply(p, "Microphone")
		for _, switches := range []struct{ known, physical, software bool }{{true, false, true}, {true, true, true}, {true, false, false}, {true, true, false}, {false, false, true}} {
			n.slider.Store(&micSwitch{muted: switches.physical, known: switches.known})
			n.settings.AllowMic = switches.software
			n.refresh(p, now)
			if m.Muted != (!switches.known || switches.physical || !switches.software) {
				t.Fatalf("incorrect effective privacy: %+v", switches)
			}
			f := testSoftPane(t, p, now)
			if !f.view.Soft || f.view.SoftOrbBounds.Empty() || testPaneAction(&p.viewport, "Microphone settings").Empty() || !testPaneAction(&p.viewport, "Talk").Empty() {
				t.Fatal("incorrect microphone surface or active capture control")
			}
		}
		n.apply(p, "Microphone settings")
		if m.Page != "Settings" || m.HouseAppRoute() != "Privacy" {
			t.Fatal("privacy settings link")
		}
		for _, action := range []string{"pref/wakeSensitivity", "value/2", "Apply"} {
			n.apply(p, action)
		}
		if n.settings.WakeSensitivity != 2 {
			t.Fatal("wake setting was not saved")
		}
		n.apply(p, "System")
		n.apply(p, "Diagnostics summary")
		f := testSoftPane(t, p, now)
		m.Hardware.WiFi = glass.WiFiDisconnected
		m.Management.State = terminal.Offline
		m.Hardware.Camera = glass.CameraUnavailable
		if keyFor(*m, f.width, f.height, now) == f.frameKey || !p.accept(f, "Back") || !p.accept(f, "Home") {
			t.Fatal("diagnostic status failed to refresh or gated navigation")
		}
		n.apply(p, "Back")
		if m.Page != "System" {
			t.Fatal("diagnostic return route")
		}
	}
}

func TestSoftformCameraDelayedRequestAndRotation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	rows := []cameraRow{{Name: "Front Porch", Area: "Entry", Directions: [4]string{"left"}, Live: true}, {Name: "Garden", Area: "Back Yard"}}
	src := newSnapshots(ctx, rows)
	fetchStarted, fetchCancelled := make(chan struct{}, 2), make(chan struct{}, 2)
	src.fetch = func(ctx context.Context, _ cameraRow, _ string) (snapshot, error) {
		fetchStarted <- struct{}{}
		<-ctx.Done()
		fetchCancelled <- struct{}{}
		return snapshot{}, ctx.Err()
	}
	streamReady := make(chan struct{})
	src.play = func(ctx context.Context, _ cameraRow, ready func(), _ func() image.Rectangle) error {
		ready()
		close(streamReady)
		<-ctx.Done()
		return ctx.Err()
	}
	wait := func(c <-chan struct{}) {
		t.Helper()
		select {
		case <-c:
		case <-ctx.Done():
			t.Fatal("camera lifecycle did not progress")
		}
	}
	p := &page{model: glass.Model{Page: "cameras", Prefs: glass.Preferences{Native: true}, Day: &glass.Daily{}}}
	m := &p.model
	m.UpdateVideo(src, true, false)
	m.Apply("camera/1")
	m.UpdateVideo(src, true, false)
	wait(fetchStarted)
	wait(streamReady)
	m.UpdateVideo(src, true, true)
	view := testSoftPane(t, p, time.Now())
	token, land := m.Viewer.Token, m.CameraViewport(true)
	if token == 0 || land.Empty() || testPaneAction(&p.viewport, "left").Empty() || !testPaneAction(&p.viewport, "down").Empty() {
		t.Fatal("camera preview or capability controls missing")
	}
	m.Portrait = true
	m.UpdateVideo(src, true, false)
	testSoftPane(t, p, time.Now())
	if m.Viewer.Token != token || m.CameraViewport(true) == land {
		t.Fatal("rotation replaced playback or failed to reflow")
	}
	if p.accept(view, "left") {
		t.Fatal("stale landscape PTZ target accepted after rotation")
	}
	m.Apply("Back")
	wait(fetchCancelled)
	m.Apply("camera/2")
	m.UpdateVideo(src, true, false)
	wait(fetchStarted)
	f := testSoftPane(t, p, time.Now())
	if !p.accept(f, "Home") || !testPaneAction(&p.viewport, "left").Empty() {
		t.Fatal("blocked navigation or unsupported PTZ during load")
	}
	m.Apply("Home")
	wait(fetchCancelled)
	if m.Viewer.Token != 0 {
		t.Fatal("video retained after Home")
	}
}

func TestSoftformAnnouncementKeyboardAndReceipts(t *testing.T) {
	now := time.Now()
	m := glass.Model{Prefs: glass.Preferences{Native: true}, Day: &glass.Daily{}}
	m.OpenHouseApp("intercom")
	m.HouseApps.Reply = &glass.AppReply{Terminals: []glass.AppSource{{ID: "fixture", Name: "Enrolled test room"}}}
	p := &page{model: m}
	m.Apply("room/fixture")
	m.Apply("Announcement")
	p.model = m
	f := testSoftPane(t, p, now)
	if testPaneAction(&p.viewport, "key/e").Empty() || !testPaneAction(&p.viewport, "Send").Empty() {
		t.Fatal("initial composer")
	}
	for _, action := range []string{"key/e", "key/v", "key/e"} {
		if !p.accept(f, action) {
			t.Fatal("keyboard rejected input during draft repaint")
		}
		p.model.Apply(action)
	}
	if p.model.HouseApps.Draft != "eve" || p.model.Apply("Send") != "app/announce/fixture" {
		t.Fatal("wrong draft or recipient")
	}
	p.model.HouseApps.Busy = true
	if !p.accept(f, "Home") || p.model.Apply("Send") != "" || strings.Contains(p.model.HouseApps.Status, "queued") {
		t.Fatal("pending request blocked navigation, could duplicate, or claimed confirmation")
	}
	a := new(kitchenApps)
	p.model.HouseApps.Busy = false
	a.apply(&p.model, appResult{request: "announce"})
	if p.model.HouseApps.Draft != "eve" || !strings.Contains(p.model.HouseApps.Status, "could not be confirmed") {
		t.Fatal("draft lost or failure misrepresented")
	}
	a.apply(&p.model, appResult{request: "announce", ok: true})
	if p.model.HouseAppRoute() != "room/fixture" || p.model.HouseApps.Status != "Announcement queued" {
		t.Fatal("confirmation did not report queuing")
	}
}

func TestSoftformReceivedAnnouncementActions(t *testing.T) {
	now := time.Now()
	for _, portrait := range []bool{false, true} {
		p := &page{model: glass.Model{Portrait: portrait, Day: &glass.Daily{ClockValid: true}, Prefs: glass.Preferences{Native: true}}}
		m := &p.model
		m.ObserveAppNotice(now, glass.AppContent{ID: "fixture", Name: "Kitchen", Status: "Announcement", Description: "Dinner is ready."})
		m.Apply("Notifications")
		m.Apply("View/1.1")
		testSoftPane(t, p, now)
		if !m.KitchenAnnouncementDetail() || testPaneAction(&p.viewport, "Ack/1.1").Empty() || testPaneAction(&p.viewport, "Dismiss/1.1").Empty() {
			t.Fatal("received announcement actions missing")
		}
		m.Apply("Ack/1.1")
		testSoftPane(t, p, now)
		if !testPaneAction(&p.viewport, "Ack/1.1").Empty() || testPaneAction(&p.viewport, "Dismiss/1.1").Empty() {
			t.Fatal("wrong acknowledged actions")
		}
		m.Apply("Dismiss/1.1")
		testSoftPane(t, p, now)
		if !testPaneAction(&p.viewport, "Dismiss/1.1").Empty() {
			t.Fatal("dismissed row could still be acted upon")
		}
	}
}
