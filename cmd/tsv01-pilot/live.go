//go:build linux && tsv01_pilot && payload && eve_native && !eve_glass_primary

package main

import (
	"context"
	"image"
	"io"
	"time"

	"github.com/ygelfand/LANovo/internal/cameralive"
	"github.com/ygelfand/LANovo/internal/hardware/display"
	"github.com/ygelfand/LANovo/internal/kitchen"
	"github.com/ygelfand/LANovo/internal/terminal"
)

// Camera switches wait for the preceding surface to close.
var cameraDecoder = make(chan struct{}, 1)

func playCamera(ctx context.Context, row cameraRow, ready func(), area func() image.Rectangle) error {
	select {
	case cameraDecoder <- struct{}{}:
		defer func() { <-cameraDecoder }()
	case <-ctx.Done():
		return ctx.Err()
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	d := display.Get()
	helper := d.Helper()
	if helper == nil {
		return terminal.Offline
	}
	return cameralive.Play(ctx, d, helper, func(ctx context.Context) (io.ReadCloser, error) {
		c, err := terminal.OpenHousehold(kitchen.Root, "0.0.13")
		if err != nil {
			return nil, err
		}
		return c.LiveCamera(ctx, row.ID, row.Revision)
	}, ready, area)
}

// A token owns exactly one decoder and its snapshot fallback. No UI work
// runs per frame. Only decoder state transitions invalidate the camera page.
func (s *snapshots) liveLoop(ctx context.Context, token uint64, row cameraRow) {
	delay := 2 * time.Second
	state := func(label string) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if token == s.token && ctx.Err() == nil {
			if s.stream == "Live" && label != "Live" {
				select {
				case s.refresh <- "frame":
				default:
				}
			}
			s.stream, s.dirty = label, true
		}
	}
	for ctx.Err() == nil {
		started := false
		_ = s.play(ctx, row, func() { started = true; state("Live") }, func() image.Rectangle {
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.token != token || !s.showLive() {
				return image.Rectangle{}
			}
			return s.viewport
		})
		if ctx.Err() != nil {
			return
		}
		if started {
			delay = 2 * time.Second
			state("Reconnecting")
		} else {
			state("Live unavailable")
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		delay = min(30*time.Second, delay*2)
		state("Reconnecting")
	}
}

// Called with s.mu held. A requested still temporarily covers the live layer.
func (s *snapshots) showLive() bool { return s.stream == "Live" && s.preview.IsZero() }
func (s *snapshots) position(token uint64, r image.Rectangle) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if token == s.token {
		s.viewport = r
	}
}
