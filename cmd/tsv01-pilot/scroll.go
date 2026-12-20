//go:build linux && tsv01_pilot && payload && (eve_synthetic || eve_native) && !eve_glass_primary

package main

import (
	"image"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/ygelfand/LANovo/internal/glass"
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
	p.dragSlider = image.Rectangle{}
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

type contentOffset struct {
	pane glass.Navigation
	y    int
}

// Preserve the parent's scroll on return from a recipe, an ingredient,
// guided cooking or the removal sheet. Each new child starts at its top.
func (p *page) contentViewportOffset(f *screen) int {
	old := p.viewportScreen
	if old == nil || old.model.Page != f.model.Page {
		clear(p.contentOffsets[:])
		return 0
	}
	prior, next := old.model.Nav, f.model.Nav
	if prior.Sheet == "" {
		p.contentOffsets[prior.Depth] = contentOffset{prior, p.viewport.offset}
	}
	if next.Sheet != "" {
		return 0
	}
	prior.Sheet = ""
	if next.Depth > prior.Depth || next.Depth == prior.Depth && prior != next {
		clear(p.contentOffsets[next.Depth:])
		return 0
	}
	if saved := p.contentOffsets[next.Depth]; saved.pane == next {
		return saved.y
	}
	return 0
}

func (p *page) updateViewport(f *screen) {
	if f == nil || f.view.Viewport() == nil {
		p.viewport.setSource(nil)
		p.viewportScreen, p.viewportList = nil, nil
		return
	}
	if f.view.Soft && !f.layeredMusic {
		reset := p.viewportScreen == nil || p.viewportScreen.model.Page != f.model.Page || p.viewportScreen.model.AppCategory != f.model.AppCategory || p.viewportScreen.model.Portrait != f.model.Portrait
		if !reset && f.model.Page == "Settings" {
			reset = !sameSettingsPane(p.viewportScreen.model, f.model)
		}
		if !reset && f.model.Page == "media" {
			reset = p.viewportScreen.layeredMusic || p.viewportScreen.model.HouseAppRoute() != f.model.HouseAppRoute() ||
				p.viewportScreen.model.HouseApps.Player != f.model.HouseApps.Player
		}
		if !reset && f.model.KitchenHouse() {
			reset = p.viewportScreen.model.Nav != f.model.Nav
		}
		if !reset && f.model.KitchenContent() {
			reset = p.viewportScreen.model.Nav != f.model.Nav
		}
		if !reset && f.model.KitchenPetsWeather() {
			reset = !samePetsWeatherPane(p.viewportScreen.model, f.model)
		}
		if !reset && f.model.KitchenMemory() {
			reset = p.viewportScreen.model.Nav != f.model.Nav || p.viewportScreen.model.HouseApps.MemoryQuery != f.model.HouseApps.MemoryQuery
		}
		if !reset && f.model.KitchenReminders() {
			reset = p.viewportScreen.model.Nav != f.model.Nav
		}
		if !reset && f.model.KitchenCalendar() {
			reset = !sameCalendarPane(p.viewportScreen.model, f.model)
		}
		offset := p.viewport.offset
		if reset {
			offset = 0
			if f.model.KitchenContent() {
				offset = p.contentViewportOffset(f)
			}
			if f.model.KitchenCalendar() {
				if p.viewportScreen != nil && p.viewportScreen.model.HouseApps.CalendarDay != f.model.HouseApps.CalendarDay {
					clear(p.contentOffsets[:])
				} else {
					offset = p.contentViewportOffset(f)
				}
			}
			if f.model.Page == "weather" && f.model.HouseAppRoute() == "Hourly" {
				offset = f.model.Nav.Offset * glass.WeatherForecastRowHeight
			}
		}
		p.viewport.setSource(f.view.Viewport())
		p.viewport.offset = min(offset, p.viewport.source.MaxOffset)
		p.viewportScreen, p.viewportList = f, nil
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

func sameSettingsPane(a, b glass.Model) bool {
	return a.Nav == b.Nav && a.UI.Editing.Key == b.UI.Editing.Key &&
		a.UI.Loading == b.UI.Loading && a.UI.Pending == b.UI.Pending
}

func (p *page) canScrollViewport() bool {
	if p.current != nil && p.current.view.Soft && !p.current.layeredMusic {
		shown, live := p.current.model, p.model
		if p.returning.Load() || p.viewport.source == nil || p.viewport.source.MaxOffset == 0 ||
			shown.Portrait != live.Portrait || shown.Page != live.Page {
			return false
		}
		switch live.Page {
		case "Apps":
			return shown.AppCategory == live.AppCategory
		case "Settings":
			return sameSettingsPane(shown, live)
		case "media":
			return live.HouseAppRoute() == shown.HouseAppRoute() && live.HouseApps.Player == shown.HouseApps.Player
		case "house":
			return shown.Nav == live.Nav && !live.House.Restricted
		case "browser", "recipes":
			return shown.Nav == live.Nav && live.Nav.Sheet == ""
		case "litter", "weather":
			return samePetsWeatherPane(shown, live) && live.Nav.Sheet == ""
		case "calendar", "calendar-view":
			return sameCalendarPane(shown, live)
		}
		return false
	}

	return !p.returning.Load() && p.current != nil && p.viewport.source != nil &&
		p.model.LayeredMusic() && p.model.Portrait == p.current.model.Portrait &&
		p.model.MusicLoad() == p.current.model.MusicLoad()
}

func sameCalendarPane(a, b glass.Model) bool {
	return a.Nav == b.Nav && a.HouseApps.CalendarDay == b.HouseApps.CalendarDay
}

func samePetsWeatherPane(a, b glass.Model) bool {
	if a.Nav != b.Nav {
		return false
	}
	if b.Page == "weather" && b.HouseAppRoute() == "Warning" {
		return a.Day != nil && b.Day != nil && a.Day.Weather.WarningID == b.Day.Weather.WarningID
	}
	if b.Page == "litter" {
		return !b.House.Restricted && !(b.HouseAppRoute() == "Controls" && b.House.Message == "Confirm")
	}
	return true
}

func (p *page) moveViewport(w *gg.Window, delta int, touch time.Time) bool {
	if !p.canScrollViewport() || delta == 0 {
		return false
	}
	if p.current.view.Soft && !p.current.layeredMusic {
		if p.viewport.move(max(0, min(p.viewport.offset+delta, p.viewport.source.MaxOffset)), touch) {
			w.InvalidateRender()
			return true
		}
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

func (p *page) coastViewport(w *gg.Window) {
	motion := p.scrollGesture.motion
	route, contentPane := p.model.MusicLoad(), p.model.Nav
	calendarDay := p.model.HouseApps.CalendarDay
	page, category := p.model.Page, p.model.AppCategory
	var tick func(int)
	tick = func(speed int) {
		if speed == 0 {
			return
		}
		time.AfterFunc(coastStep, func() {
			w.QueueCommand(func(w *gg.Window) {
				if p.scrollGesture.motion == motion && !p.model.Reduced && p.model.Page == page && p.model.AppCategory == category && p.model.MusicLoad() == route &&
					(!(p.model.KitchenContent() || p.model.KitchenPetsWeather() || p.model.KitchenCalendar()) || p.model.Nav == contentPane) &&
					(!p.model.KitchenCalendar() || p.model.HouseApps.CalendarDay == calendarDay) &&
					p.moveViewport(w, speed, time.Time{}) {
					tick(speed * 4 / 5)
				}
			})
		})
	}
	tick(p.scrollGesture.coast(time.Now(), p.model.Reduced))
}
