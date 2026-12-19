//go:build linux && tsv01_pilot && payload && (eve_synthetic || eve_native) && !eve_glass_primary

package main

import (
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

const (
	scrollProfileMarker = "/data/misc/eve/music-scroll.profile"
	scrollProfileFile   = "/data/misc/eve/music-scroll.csv"
	scrollProfileLimit  = 1200
)

var scrollCapture *scrollProfile

type scrollContact struct {
	x, y int
	up   bool
	at   time.Time
}

type scrollSample struct {
	interval, touch, call, upload time.Duration
	bytes, prepared, reused       int
	full                          uint32
	helperSubmit, helperFinish    uint32
}

type scrollProfile struct {
	// The hardware contact callback and window thread share only this ring.
	mu       sync.Mutex
	contacts [64]scrollContact
	cursor   uint
	enabled  atomic.Bool

	samples      chan scrollSample
	done         chan struct{}
	count        int
	lastSubmit   time.Time
	uploadTime   time.Duration
	uploadBytes  int
	prepared     int
	reused       int
	fullPrepares atomic.Uint32
}

func openScrollProfile() *scrollProfile {
	if info, err := os.Stat(scrollProfileMarker); err != nil || !info.Mode().IsRegular() {
		return nil
	}
	file, err := os.OpenFile(scrollProfileFile, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return nil
	}
	p := &scrollProfile{samples: make(chan scrollSample, 128), done: make(chan struct{})}
	p.enabled.Store(true)
	go func() {
		defer close(p.done)
		defer file.Close()
		fmt.Fprintln(file, "interval_us,touch_to_submit_us,frame_call_us,texture_bytes,texture_ipc_us,full_prepares,bands_prepared,bands_reused,helper_submit_us,helper_finish_us")
		for s := range p.samples {
			fmt.Fprintf(file, "%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n", s.interval.Microseconds(), s.touch.Microseconds(),
				s.call.Microseconds(), s.bytes, s.upload.Microseconds(), s.full, s.prepared, s.reused, s.helperSubmit, s.helperFinish)
		}
	}()
	return p
}

func (p *scrollProfile) close() {
	p.enabled.Store(false)
	close(p.samples)
	<-p.done
}

func (p *scrollProfile) input(x, y int, up bool, at time.Time) {
	if !p.enabled.Load() {
		return
	}
	if at.IsZero() {
		at = time.Now()
	}
	p.mu.Lock()
	p.contacts[p.cursor%uint(len(p.contacts))] = scrollContact{x, y, up, at}
	p.cursor++
	p.mu.Unlock()
}

func scrollTime(mouseX, mouseY float32, up bool) time.Time {
	s := scrollCapture
	if s == nil || !s.enabled.Load() {
		return time.Time{}
	}
	x, y := int(mouseX), int(mouseY)
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := uint(0); i < min(s.cursor, uint(len(s.contacts))); i++ {
		j := (s.cursor - 1 - i) % uint(len(s.contacts))
		c := &s.contacts[j]
		if c.x == x && c.y == y && c.up == up && time.Since(c.at) < time.Second {
			at := c.at
			c.at = time.Time{}
			return at
		}
	}
	return time.Time{}
}

func (s *scrollProfile) frame(p *page, layered bool, submit, end time.Time, helperSubmit, helperFinish uint32, err error) {
	full := s.fullPrepares.Swap(0)
	defer func() {
		s.uploadBytes, s.uploadTime, s.prepared, s.reused = 0, 0, 0, 0
	}()
	if !s.enabled.Load() || err != nil || !layered || !(p.viewport.movement || p.scrollGesture.dragging) {
		s.lastSubmit = time.Time{}
		return
	}
	sample := scrollSample{interval: -time.Microsecond, touch: -time.Microsecond, call: end.Sub(submit),
		bytes: s.uploadBytes, upload: s.uploadTime, full: full, prepared: s.prepared, reused: s.reused,
		helperSubmit: helperSubmit, helperFinish: helperFinish}
	if !s.lastSubmit.IsZero() && submit.Sub(s.lastSubmit) < 250*time.Millisecond {
		sample.interval = submit.Sub(s.lastSubmit)
	}
	if !p.viewport.touch.IsZero() {
		sample.touch = submit.Sub(p.viewport.touch)
	}
	select {
	case s.samples <- sample:
		s.lastSubmit = submit
		s.count++
		if s.count == scrollProfileLimit {
			s.enabled.Store(false)
		}
	default:
		// A slow local writer must never delay the renderer.
	}
}
