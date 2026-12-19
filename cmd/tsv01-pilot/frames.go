//go:build linux && tsv01_pilot && payload && (eve_synthetic || eve_native) && !eve_glass_primary

package main

import (
	"image"
	"log"
	"os"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/ygelfand/LANovo/internal/house"
	backend "github.com/ygelfand/libcountertop/pkg/display/gogui"
	"github.com/ygelfand/libcountertop/pkg/display/shell"
)

var profile = os.Getenv("EVE_PILOT_PROFILE") == "1"

func (p *page) advance() {
	if panel != nil {
		p.model.EnforceAdministrationBoundary()
		return
	}
	m := &p.model
	if m.House.Result == house.Accepted {
		p.lab.Observe(m.House.Request)
		m.ObserveHouse(p.lab.Discover(), false)
	}
	m.Advance(p.lab)
	m.EnforceAdministrationBoundary()
	p.pending.Store(m.House.Result == house.Pending || m.House.Result == house.Accepted)
}

const duration = 96 * time.Millisecond

func (p *page) cancelFade() {
	if p.timer != nil {
		p.timer.Stop()
		p.timer = nil
	}
	p.outgoing = nil
	p.step = 0
}

func (p *page) build(w *gg.Window) gg.View {
	width, height := w.WindowSize()
	p.model.Portrait = height > width
	start := time.Now()
	wall := p.wall()
	prev := p.current
	f, hit := p.resolve(w, width, height, wall)
	if f != prev && (prev == nil || f == nil || f.route() != prev.route() || f.field != prev.field || f.width != prev.width) {
		p.stopOrb()
	}
	if f == nil {
		return gg.Column(gg.ContainerCfg{Sizing: gg.FillFill, Color: gg.CurrentTheme().Cfg.ColorPanel})
	}
	p.navReady = f.frameKey == keyFor(p.model, width, height, wall)
	if p.navReady {
		p.cached = hit
	}
	now := time.Now()
	old := p.current
	if old != f {
		p.cancelFade()
		p.current = f
		p.warmed.Store(false)
		// A snapshot cannot be a cached navigation destination or fade layer.
		discard := old != nil && old.model.Viewer.Token != 0
		if discard || old != nil && old.route() == f.route() && old.priority() && f.priority() {
			for i, s := range p.frames {
				if s == old {
					p.drop(i, "refresh")
				}
			}
		}
		p.action = ""
		p.pressed = image.Rectangle{}
		if !discard && old != nil && old.width == width && old.height == height && old.model.Page != p.model.Page &&
			hit && p.transitionStep() != 0 && !(p.model.Prefs.Native && (old.route() == "Home" || old.route() == "Conversation" || f.route() == "Home" || f.route() == "Conversation")) {
			p.step = p.transitionStep()
			p.outgoing, p.fadeStart, p.lastFrame = old, now, now
		}
		if profile {
			log.Printf("render route=%q key=%d cached=%t lookup_us=%d transition=%t step_us=%d", f.route(), f.id, hit, now.Sub(start).Microseconds(), p.outgoing != nil, p.step.Microseconds())
		}
	}
	v := f.view
	sx, sy := float32(width)/float32(v.Rect.Dx()), float32(height)/float32(v.Rect.Dy())
	content := []gg.View{gg.Image(gg.ImageCfg{Src: f.src, Width: float32(width), Height: float32(height)})}
	if p.outgoing != nil {
		step := p.step
		elapsed := now.Sub(p.fadeStart)
		if p.model.Reduced || elapsed >= duration || now.Sub(p.lastFrame) > 2*step {
			p.cancelFade()
		} else {
			t := float32(elapsed) / float32(duration)
			alpha := 0.84 * (1 - t*t*(3-2*t))
			// Reveal the destination promptly so the two sets of labels spend
			// less time superimposed, especially at the lower frame cadence.
			if f.model.Page == "Apps" || p.outgoing.model.Page == "Apps" {
				alpha = .78 * (1 - t) * (1 - t)
			}
			content = append(content, gg.Column(gg.ContainerCfg{Float: true, FloatZIndex: 1, Padding: gg.NoPadding, Sizing: gg.FillFill,
				Content: []gg.View{gg.Image(gg.ImageCfg{Src: p.outgoing.src, Width: float32(width), Height: float32(height), Opacity: gg.SomeF(alpha)})}}))
			if p.timer == nil {
				p.lastFrame = now
				var timer *time.Timer
				timer = time.AfterFunc(min(step, duration-elapsed), func() {
					w.QueueCommand(func(w *gg.Window) {
						if p.timer == timer {
							p.timer = nil
							w.InvalidateLayout()
						}
					})
				})
				p.timer = timer
			}
		}
	}
	if p.lastInput.IsZero() {
		p.lastInput = now
	}
	p.window = w
	if p.navReady && !p.flash && !p.holding {
		p.pressed = image.Rectangle{}
	}
	if !cpuOrb && p.orbActive(now) && p.orb == nil {
		p.tickOrb(now)
	}
	p.scheduleOrb(w, now)
	if r := p.pressed; (p.action != "" || p.flash || !p.navReady) && !r.Empty() {
		radius := float32(18)
		if f.model.Page == "" || f.model.Page == "Apps" {
			radius = min(36, float32(min(r.Dx(), r.Dy()))/2) * min(sx, sy)
		}
		content = append(content, gg.Column(gg.ContainerCfg{Float: true, FloatZIndex: 2, FloatOffsetX: float32(r.Min.X) * sx, FloatOffsetY: float32(r.Min.Y) * sy,
			Sizing: gg.FixedFixed, Width: float32(r.Dx()) * sx, Height: float32(r.Dy()) * sy, Radius: gg.RadiusPx(radius), Color: gg.Color{R: 98, G: 70, B: 234, A: 38}}))
	}
	point := func(e gg.EventCtx) image.Point {
		return image.Pt(int((e.Event.MouseX-e.Layout.Shape.X)/sx), int((e.Event.MouseY-e.Layout.Shape.Y)/sy))
	}
	return gg.Column(gg.ContainerCfg{ID: "eve-glass", Sizing: gg.FillFill, Padding: gg.NoPadding, Content: content,
		OnMouseDown: func(e gg.EventCtx) {
			p.cancelFade()
			p.holding = true
			p.lastInput = time.Now()
			if p.job != nil && p.job.idle {
				p.cancelWork("touch")
			}
			pt := point(e)
			p.origin = pt
			p.action = v.Tap(pt.X, pt.Y)
			p.pressed = v.ButtonBounds(pt)
			p.flash = p.action != "" && !p.pressed.Empty()
			if profile {
				if down := p.down.Swap(nil); down != nil {
					p.feedback = *down
				}
			}
			e.Consume()
			w.InvalidateLayout()
		},
		OnMouseUp: func(e gg.EventCtx) {
			pt := point(e)
			held := p.holding
			p.holding = false
			p.lastInput = time.Now()
			action := p.action
			p.action = ""
			same := v.Tap(pt.X, pt.Y) == action
			if delta := pt.Sub(p.origin); held && p.origin.Y > 120 && delta.Y*delta.Y > delta.X*delta.X && (delta.Y > 70 || delta.Y < -70) {
				action = f.model.HouseSwipe(delta.Y)
				same = true
			}
			stableNavigation := same && p.current != nil && f.model.Page != "" &&
				(action == "Home" || action == "Back") &&
				f.model.Page == p.model.Page && f.model.Nav == p.model.Nav &&
				f.model.Line == p.model.Line && f.model.Day == p.model.Day &&
				f.model.Page == p.current.model.Page && p.current.view.Tap(pt.X, pt.Y) == action
			if held && action != "" && !p.returning.Load() && same &&
				(stableNavigation || f == p.current && p.accept(f, action)) {
				if !p.flash {
					p.feedback = time.Time{}
				}
				begin := time.Now()
				if profile {
					if !p.release.IsZero() {
						log.Print("navigation cancelled=superseded")
					}
					p.release = begin
					if up := p.up.Swap(nil); up != nil {
						p.release = *up
					}
				}
				p.apply(action)
				p.advance()
				if p.job != nil && p.job.frameKey != keyFor(p.model, width, height, p.wall()) {
					p.cancelWork("input")
				}
				if profile {
					log.Printf("input apply_us=%d", time.Since(begin).Microseconds())
				}
			}
			e.Consume()
			w.InvalidateLayout()
		}})
}

// Frame reports helper acknowledgement only. There is no scanout fence.
type submission struct {
	backend.Sink
	sh    *shell.Shell
	batch orbBatch
}

func (s *submission) Texture(id uint32, w, h, x, y, rw, rh int, pix []byte) error {
	start := time.Now()
	err := s.Sink.Texture(id, w, h, x, y, rw, rh, pix)
	if profile && len(pix) >= 128*1024 {
		log.Printf("texture bytes=%d ipc_us=%d ok=%t", len(pix), time.Since(start).Microseconds(), err == nil)
	}
	return err
}

func (s *submission) Frame(rot int, c [4]float32, q []float32, r []uint32) (uint32, uint32, error) {
	start := time.Now()
	p, _ := s.sh.Top().(*page)
	animated := p != nil && p.orb != nil && p.orbActive(start)
	if animated {
		var err error
		q, r, err = s.compose(p, start, q, r)
		if err != nil {
			return 0, 0, err
		}
	}
	a, b, err := s.Sink.Frame(rot, c, q, r)
	end := time.Now()
	if panel != nil && err == nil && p != nil && p.current != nil && p.navReady {
		panel.submitted()
	}
	if p != nil && p.flash {
		p.flash = false
		if !p.holding {
			// Down and up were coalesced. Submit the highlight before resolving.
			p.window.QueueCommand(func(w *gg.Window) { w.InvalidateLayout() })
		} else {
			p.preparePressed()
		}
	}
	if p, ok := s.sh.Top().(*page); ok {
		if err == nil && end.Sub(start) < time.Second/60 {
			p.fastFrames = min(3, p.fastFrames+1)
		} else {
			p.fastFrames = 0
		}
	}
	if profile && err == nil {
		if animated {
			s.batch.sample(end, p.interval())
		} else {
			s.batch.last = time.Time{}
			s.batch.count, s.batch.late, s.batch.worst, s.batch.total = 0, 0, 0, 0
		}
		if !animated || s.batch.count == 0 {
			log.Printf("submitted frame_ipc_us=%d helper_submit_us=%d helper_finish_us=%d", end.Sub(start).Microseconds(), a, b)
		}
		if p, ok := s.sh.Top().(*page); ok {
			if !p.feedback.IsZero() && !p.pressed.Empty() {
				log.Printf("down_to_highlight_submit_us=%d route=%q key=%d preparing=%t", end.Sub(p.feedback).Microseconds(), p.current.route(), p.current.id, p.job != nil)
				p.feedback = time.Time{}
			}
			if p.navReady && p.current != nil && !p.release.IsZero() {
				log.Printf("release_to_first_submit_us=%d route=%q key=%d cached=%t", end.Sub(p.release).Microseconds(), p.current.route(), p.current.id, p.cached)
				p.release = time.Time{}
			}
		}
	}
	return a, b, err
}

func (p *page) transitionStep() time.Duration {
	if p.model.Reduced || (p.model.FPS != 15 && p.model.FPS != 30) {
		return 0
	}
	if p.fastFrames >= 3 && p.model.FPS == 30 {
		return time.Second / 30
	}
	return time.Second / 15
}

// While the requested page is still painting, only allow another primary
// navigation choice from the visible rail. Never replay a stale control.
func (p *page) accept(f *screen, action string) bool {
	k := keyFor(p.model, f.width, f.height, time.Now())
	if k.model == f.model || p.model.SameDailyTarget(f.model, action) {
		return true
	}
	// The same snapshot controls stay in place while image age, pixels or
	// frame counts change. Never rebase across a session or layout.
	if k.model.Page == "cameras" && k.model.Viewer.Token != 0 && k.model.Viewer.CatalogCurrent() {
		prior := f.model
		prior.Viewer.Frame = k.model.Viewer.Frame
		prior.Viewer.Freshness = k.model.Viewer.Freshness
		if prior == k.model {
			return true
		}
	}
	if !f.priority() || !k.priority() || f.model.Page == "Settings" {
		return false
	}
	switch action {
	case "Home", "Apps", "Settings", "Conversation":
		// Only rebase a pure route change, never a settings or fixture update.
		visible := p.model
		visible.Page = f.model.Page
		if keyFor(visible, f.width, f.height, time.Now()).model != f.model {
			return false
		}
		m := visible
		m.Apply(k.route())
		if m == p.model {
			p.model = visible
			return true
		}
	}
	return false
}
