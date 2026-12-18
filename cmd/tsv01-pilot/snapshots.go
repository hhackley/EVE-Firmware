//go:build linux && tsv01_pilot && payload && eve_native && !eve_glass_primary

package main

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"slices"
	"sync"
	"time"

	"github.com/ygelfand/LANovo/internal/house"
	"github.com/ygelfand/LANovo/internal/kitchen"
	"github.com/ygelfand/LANovo/internal/terminal"
	"golang.org/x/image/draw"
)

type snapshots struct {
	ctx    context.Context
	rows   []cameraRow
	list   house.Cameras
	mu     sync.Mutex
	token  uint64
	cancel context.CancelFunc
	frame  image.Image
	until  time.Time
	failed bool
}

func newSnapshots(ctx context.Context, rows []cameraRow) *snapshots {
	s := &snapshots{ctx: ctx, rows: rows}
	for i, c := range rows[:min(len(rows), len(s.list))] {
		s.list[i] = house.Camera{ID: uint16(i + 1), Name: c.Name, Location: c.Area, Allowed: true, Metadata: true, Available: !c.Offline, View: true, Receive: true, Display: true}
	}
	return s
}
func (s *snapshots) matches(rows []cameraRow) bool  { return slices.Equal(rows, s.rows) }
func (s *snapshots) DiscoverCameras() house.Cameras { return s.list }
func (s *snapshots) Open(id uint16) uint64 {
	if s.ctx == nil || !s.list.Get(id).CanView() {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.token++
	token := s.token
	ctx, cancel := context.WithCancel(s.ctx)
	s.cancel = cancel
	s.failed = false
	go func() {
		frame := fetchFrame(ctx, s.rows[id-1].ID)
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.token == token && ctx.Err() == nil {
			s.frame = frame
			s.failed = frame == nil
			s.until = time.Now().Add(30 * time.Second)
		}
	}()
	return token
}
func fetchFrame(ctx context.Context, id string) image.Image {
	c, err := terminal.OpenHousehold(kitchen.Root, "0.0.13")
	if err != nil {
		return nil
	}
	b, err := c.House(ctx, "snapshot", id, "", 0, 0)
	if err != nil {
		return nil
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width > 2560 || cfg.Height > 1920 {
		return nil
	}
	img, err := jpeg.Decode(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	return img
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
	return s.frame != nil && time.Now().After(s.until)
}
func (s *snapshots) Poll(token uint64) string {
	s.mu.Lock()
	defer s.mu.Unlock()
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
	defer s.mu.Unlock()
	if s.frame == nil || s.token != token || time.Now().After(s.until) {
		return false
	}
	b := s.frame.Bounds()
	factor := min(float64(r.Dx())/float64(b.Dx()), float64(r.Dy())/float64(b.Dy()))
	size := image.Pt(int(float64(b.Dx())*factor), int(float64(b.Dy())*factor))
	at := r.Min.Add(r.Size().Sub(size).Div(2))
	draw.ApproxBiLinear.Scale(dst, image.Rectangle{Min: at, Max: at.Add(size)}, s.frame, b, draw.Src, nil)
	return true
}
