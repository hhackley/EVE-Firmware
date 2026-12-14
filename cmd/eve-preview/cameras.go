package main

import (
	"image"
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/house"
)

type interruptedPattern struct {
	*house.Pattern
	interrupted bool
}

func (s *interruptedPattern) Poll(token uint64) string {
	if s.interrupted {
		return "Interrupted"
	}
	return s.Pattern.Poll(token)
}

func cameraPreview() {
	now := time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)
	var animation []*image.RGBA
	for _, portrait := range []bool{false, true} {
		orientation := "landscape"
		if portrait {
			orientation = "portrait"
		}
		var view glass.View
		render := func(m glass.Model) *image.RGBA { return view.Draw(m, now).RGBA }
		snap := func(name string, m glass.Model) { save(orientation+"-"+name, render(m)) }
		reel := func(m glass.Model) {
			if portrait {
				return
			}
			animation = append(animation, scale(render(m), glass.W/2, glass.H/2))
		}
		board := func(src house.Video) glass.Model {
			m := glass.Model{Portrait: portrait, Reduced: true}
			m.SyncVideo(src, true)
			m.Apply("Apps")
			m.Apply("cameras")
			return m
		}
		src := house.VideoFixture()
		m := board(src)
		snap("overview", m)
		reel(m)
		m.Apply("camera/1")
		snap("ready", m)
		reel(m)
		m.Apply("watch")
		m.SyncVideo(src, true)
		if m.Viewer.Token == 0 || m.Viewer.State != "Loading" {
			panic("camera preview did not enter connecting")
		}
		snap("connecting", m)
		reel(m)
		m.SyncVideo(src, true)
		if m.Viewer.State != "Viewing" {
			panic("camera preview has no synthetic frame")
		}
		snap("viewing", m)
		reel(m)
		for range 2 {
			m.SyncVideo(src, true)
			reel(m)
		}
		src.Revoke(1)
		m.SyncVideo(src, true)
		snap("revoked", m)
		reel(m)

		src = house.VideoFixture()
		m = board(src)
		m.Apply("camera/1")
		m.Apply("watch")
		m.SyncVideo(src, true)
		m.SyncVideo(src, true)
		m.Apply("Stop")
		snap("stopped", m)
		m.Apply("watch")
		m.SyncVideo(src, true)
		src.Close(m.Viewer.Token)
		m.SyncVideo(src, true)
		snap("failed", m)

		delay := &interruptedPattern{Pattern: house.VideoFixture()}
		m = board(delay)
		m.Apply("camera/1")
		m.Apply("watch")
		m.SyncVideo(delay, true)
		m.SyncVideo(delay, true)
		delay.interrupted = true
		m.SyncVideo(delay, true)
		snap("interrupted", m)
		snap("empty", board(house.NewVideoFixture(house.Cameras{})))
		snap("backend-unavailable", board(nil))

		src = house.VideoFixture()
		m = board(src)
		m.Doorbell(glass.DoorbellEvent{Camera: 1, Occurrence: 1, Active: true}, now)
		snap("doorbell", m)
		catalog := src.DiscoverCameras()
		catalog[0].View = false
		src = house.NewVideoFixture(catalog)
		m = board(src)
		m.Doorbell(glass.DoorbellEvent{Camera: 1, Occurrence: 1, Active: true}, now)
		snap("doorbell-restricted", m)
	}
	writeRenderGIF("synthetic-camera-lifecycle", animation)
}
