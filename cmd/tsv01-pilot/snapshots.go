//go:build linux && tsv01_pilot && payload && eve_native && !eve_glass_primary

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"sync"
	"time"

	"github.com/ygelfand/LANovo/internal/house"
	"github.com/ygelfand/LANovo/internal/kitchen"
	"github.com/ygelfand/LANovo/internal/terminal"
	"golang.org/x/image/draw"
)

type snapshots struct {
	ctx           context.Context
	fetch         func(context.Context, cameraRow, string) (snapshot, error)
	eventMissing  bool
	rows          []cameraRow
	list          house.Cameras
	mu            sync.Mutex
	token         uint64
	cancel        context.CancelFunc
	frame         image.Image
	until         time.Time
	dirty, failed bool
	refresh       chan bool
	source        string
	captured      int64
}

func newSnapshots(ctx context.Context, rows []cameraRow) *snapshots {
	s := &snapshots{ctx: ctx, rows: rows, fetch: fetchFrame}
	for i, c := range rows[:min(len(rows), len(s.list))] {
		s.list[i] = house.Camera{
			ID: uint16(i + 1), Name: c.Name, Location: c.Area, Available: !c.Offline, Event: c.Event,
			Directions: c.Directions, Presets: c.Presets, Motion: c.Motion, Person: c.Person,
			Allowed: true, Metadata: true, View: true, Receive: true, Display: true,
		}
	}
	return s
}
func (s *snapshots) matches(rows []cameraRow) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(rows) != len(s.rows) {
		return false
	}
	for i, r := range rows {
		r.Motion, r.Person = s.rows[i].Motion, s.rows[i].Person
		if r != s.rows[i] {
			return false
		}
	}
	for i, r := range rows[:min(len(rows), len(s.list))] {
		s.list[i].Motion, s.list[i].Person = r.Motion, r.Person
	}
	return true
}

func (s *snapshots) DiscoverCameras() house.Cameras {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.list
}

func (s *snapshots) Open(id uint16) uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx == nil || !s.list.Get(id).CanView() {
		return 0
	}
	if s.cancel != nil {
		s.cancel()
	}
	s.token++
	token := s.token
	ctx, cancel := context.WithCancel(s.ctx)
	refresh := make(chan bool, 1)
	s.refresh, s.cancel = refresh, cancel
	s.frame, s.failed, s.dirty = nil, false, false
	go s.run(ctx, token, s.rows[id-1], refresh)
	return token
}

func (s *snapshots) request(token uint64, event bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if token == s.token {
		select {
		case s.refresh <- event:
		default:
		}
	}
}

func (s *snapshots) run(ctx context.Context, token uint64, row cameraRow, refresh <-chan bool) {
	// Opening and explicit refresh may request a screenshot. The periodic
	// poll only reads HA and never presses a capture button.
	action := "frame"
	if row.Capture {
		action = "capture"
	}
	for ctx.Err() == nil {
		data, err := s.fetch(ctx, row, action)
		missing := action == "last-event" && err != nil
		if missing && ctx.Err() == nil {
			// Reauthorize a normal frame. Never label a fallback as the requested event.
			data, err = s.fetch(ctx, row, "frame")
		}
		s.mu.Lock()
		if s.token != token || ctx.Err() != nil {
			s.mu.Unlock()
			return
		}
		s.dirty = true
		if err != nil {
			s.frame = nil
			s.failed = true
			s.mu.Unlock()
			return
		}
		s.eventMissing = missing
		s.frame, s.captured, s.source = data.img, data.At, data.Source
		s.until = time.Now().Add(15 * time.Second)
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
			action = "frame"
		case event := <-refresh:
			action = "frame"
			if event && row.Event {
				action = "last-event"
			} else if row.Capture {
				action = "capture"
			}
		}
	}
}

type snapshot struct {
	Image  []byte
	Source string
	At     int64
	img    image.Image
}

func fetchFrame(ctx context.Context, row cameraRow, action string) (snapshot, error) {
	c, err := terminal.OpenHousehold(kitchen.Root, "0.0.13")
	if err != nil {
		return snapshot{}, err
	}
	b, err := c.House(ctx, action, row.ID, "", row.Revision, 0)
	if err != nil {
		return snapshot{}, err
	}
	return decodeSnapshot(b)
}
func decodeSnapshot(b []byte) (snapshot, error) {
	var f snapshot
	if json.Unmarshal(b, &f) != nil || (f.Source != "camera" && f.Source != "event" && f.Source != "screen") {
		return snapshot{}, terminal.Invalid
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(f.Image))
	if err != nil || cfg.Width > 960 || cfg.Height > 960 {
		return snapshot{}, terminal.Invalid
	}
	f.img, err = jpeg.Decode(bytes.NewReader(f.Image))
	f.Image = nil
	return f, err
}

func (s *snapshots) status(now time.Time) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	label := map[string]string{"screen": "Screenshot", "event": "Event image"}[s.source]
	if label == "" {
		label = "Snapshot"
	}
	if s.eventMissing {
		label = "Event unavailable · " + label
	}
	if s.captured <= 0 {
		return label + " · age unknown"
	}
	age := now.Unix() - s.captured
	if age < -2 {
		return label + " · check clock"
	}
	if age > 30 {
		return label + " · stale · " + time.Unix(s.captured, 0).In(now.Location()).Format("Jan 2 15:04")
	}
	return fmt.Sprintf("%s · %s", label, time.Unix(s.captured, 0).In(now.Location()).Format("15:04:05"))
}

func (s *snapshots) Close(token uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.token == token && s.cancel != nil {
		s.cancel()
		s.frame = nil
		s.token++
	}
}
func (s *snapshots) expired() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dirty || s.frame != nil && time.Now().After(s.until)
}
func (s *snapshots) Poll(token uint64) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dirty = false
	if token != s.token || s.failed {
		return "Failed"
	}
	if s.frame == nil {
		return "Loading"
	}
	if time.Now().After(s.until) {
		return "Interrupted"
	}
	return "Viewing"
}
func (s *snapshots) Present(token uint64, dst *image.RGBA, r image.Rectangle) bool {
	s.mu.Lock()
	frame := s.frame
	ok := frame != nil && s.token == token && time.Now().Before(s.until)
	s.mu.Unlock()
	if !ok {
		return false
	}
	b := frame.Bounds()
	factor := min(float64(r.Dx())/float64(b.Dx()), float64(r.Dy())/float64(b.Dy()))
	size := image.Pt(int(float64(b.Dx())*factor), int(float64(b.Dy())*factor))
	at := r.Min.Add(r.Size().Sub(size).Div(2))
	draw.ApproxBiLinear.Scale(dst, image.Rectangle{Min: at, Max: at.Add(size)}, frame, b, draw.Src, nil)
	return true
}
