//go:build linux && tsv01_pilot && payload && (eve_synthetic || eve_native) && !eve_glass_primary

package main

import (
	"image"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
)

const coastStep = time.Second / 30

type scrollGesture struct {
	motion   uint64
	lastY    int
	lastMove time.Time
	velocity int
	dragging bool
}

func (s *scrollGesture) begin(y int, now time.Time) {
	*s = scrollGesture{motion: s.motion + 1, lastY: y, lastMove: now}
}

func (s *scrollGesture) move(y int, now time.Time) int {
	delta := s.lastY - y
	if delta != 0 {
		elapsed := max(8, now.Sub(s.lastMove).Milliseconds())
		s.velocity = min(80, max(-80, delta*33/int(elapsed)))
		s.lastY, s.lastMove = y, now
	}
	return delta
}

func (s *scrollGesture) coast(now time.Time, reduced bool) int {
	if reduced || now.Sub(s.lastMove) >= 100*time.Millisecond {
		return 0
	}
	return s.velocity
}

func verticalDrag(start, end image.Point) bool {
	d := end.Sub(start)
	return d.Y*d.Y >= 64 && d.Y*d.Y >= d.X*d.X
}

func (p *page) clearScrollPress() {
	p.action, p.flash, p.pressed = "", false, image.Rectangle{}
}

func (p *page) resetScroll() {
	p.scrollFromViewport = false
	p.scrollGesture.begin(0, time.Time{})
}

func (p *page) hitAt(f *screen, pt image.Point) (string, image.Rectangle) {
	if f == p.current {
		if a, r := p.viewport.hit(pt); a != "" {
			return a, r
		}
	}
	return f.view.Tap(pt.X, pt.Y), f.view.ButtonBounds(pt)
}

func (p *page) updateViewport(f *screen) {
	if f == nil || f.view.Viewport() == nil {
		p.viewport.setSource(nil)
		p.viewportScreen, p.viewportList = nil, nil
		return
	}
	list := p.model.HouseApps.MusicList
	if p.model.LayeredMusic() && p.model.MusicLoad() == f.model.MusicLoad() && list.Heading == f.musicHeading {
		if p.viewportScreen != f || p.viewportList != list {
			projection := f.model
			projection.HouseApps.MusicList = list
			p.viewport.setSource(projection.MusicViewportContent(f.view.Viewport()))
			p.viewportScreen, p.viewportList = f, list
		}
		p.viewport.offset = min(p.viewport.source.MaxOffset, p.model.MusicPosition())
	} else if p.viewportScreen != f {
		// Keep a stale screen internally consistent until its successor arrives.
		p.viewport.setSource(f.view.Viewport())
		p.viewport.offset = 0
		p.viewportScreen, p.viewportList = f, nil
	}
}

func (p *page) canScrollMusic() bool {
	return !p.returning.Load() && p.current != nil && p.viewport.source != nil &&
		p.model.LayeredMusic() && p.model.Portrait == p.current.model.Portrait &&
		p.model.MusicLoad() == p.current.model.MusicLoad()
}

func (p *page) moveMusic(w *gg.Window, delta int, touch time.Time) bool {
	if !p.canScrollMusic() || delta == 0 {
		return false
	}
	p.model.ScrollMusic(delta)
	// A continuation can arrive before its stationary projection. Keep
	// displaying the old page's valid range until that projection arrives.
	if p.viewport.move(min(p.viewport.source.MaxOffset, p.model.MusicPosition()), touch) {
		w.InvalidateRender()
		return true
	}
	return false
}

func (p *page) coastMusic(w *gg.Window) {
	motion := p.scrollGesture.motion
	route := p.model.MusicLoad()
	var tick func(int)
	tick = func(speed int) {
		if speed == 0 {
			return
		}
		time.AfterFunc(coastStep, func() {
			w.QueueCommand(func(w *gg.Window) {
				if p.scrollGesture.motion == motion && !p.model.Reduced && p.model.MusicLoad() == route &&
					p.moveMusic(w, speed, time.Time{}) {
					tick(speed * 4 / 5)
				}
			})
		})
	}
	tick(p.scrollGesture.coast(time.Now(), p.model.Reduced))
}
