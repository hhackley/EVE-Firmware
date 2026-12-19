//go:build linux && tsv01_pilot && payload && eve_native && !eve_glass_primary

package main

import (
	"bytes"
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/hardware/buttons"
	"github.com/ygelfand/LANovo/internal/house"
	"github.com/ygelfand/LANovo/internal/kitchen"
	"github.com/ygelfand/LANovo/internal/terminal"
	"github.com/ygelfand/libcountertop/pkg/display/appearance"
	backend "github.com/ygelfand/libcountertop/pkg/display/gogui"
	"github.com/ygelfand/libcountertop/pkg/display/shell"
	"github.com/ygelfand/libcountertop/pkg/input/touch"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

func projection() *nativePanel {
	n := &nativePanel{level: 60, settings: kitchen.Settings{FPS: 15}, skip: map[int]bool{}}
	n.slider.Store(&micSwitch{known: true})
	n.state.Store(&kitchen.State{Core: terminal.Connected, Clock: true, Zone: "America/Chicago", Associated: true, Known: true, Brightness: 60})
	return n
}

func TestNativeState(t *testing.T) {
	n := projection()
	p := new(page)
	now := time.Now()
	n.refresh(p, now)
	m := &p.model
	if !m.Muted || m.Voice || m.Demo.Enabled || p.lab != nil || m.Hardware.WiFi != glass.WiFiConnected || m.Management.State != terminal.Connected || m.Day.Weather.Temperature != "" {
		t.Fatal("projection")
	}
	if n.refresh(p, now) {
		t.Fatal("invalidated stable projection")
	}
	n.settings.AllowMic = true
	n.refresh(p, now)
	if m.Muted || m.Voice {
		t.Fatal("availability")
	}
	for _, portrait := range []bool{false, true} {
		m.Portrait = portrait
		for _, page := range []string{"", "Apps", "Conversation", "weather", "house", "Microphone", "diagnostics", "Settings"} {
			m.Page = page
			if glass.PilotDraw(*m, p.wall(), nil, new(atomic.Bool), nil) == nil {
				t.Fatal(page)
			}
		}
	}
	n.state.Store(&kitchen.State{Blocked: true, Core: terminal.Offline})
	n.refresh(p, now)
	if !m.Muted || m.Management.State != terminal.Offline {
		t.Fatal("loss")
	}
	n.asleep.Store(true)
	if !n.wake(touch.Contact{Phase: touch.Down}) || !n.wake(touch.Contact{Phase: touch.Up}) || n.wake(touch.Contact{Phase: touch.Down}) {
		t.Fatal("wake gesture")
	}
	if idleDuration("Core", 63) != 63*time.Second || idleDuration("never", 63) != 0 {
		t.Fatal("idle")
	}
}

type nativeSink struct {
	orb      atomic.Bool
	uploaded uint64
	rotation int
}

func (*nativeSink) Program(int, string, string) error { return nil }
func (s *nativeSink) Texture(_ uint32, _, _, _, _, _, _ int, pix []byte) error {
	s.uploaded += uint64(len(pix))
	return nil
}
func (s *nativeSink) Frame(rot int, _ [4]float32, _ []float32, r []uint32) (uint32, uint32, error) {
	s.rotation = rot
	if len(r) >= 40 && r[len(r)-40] == orbSlot {
		s.orb.Store(true)
	}
	return 0, 0, nil
}
func TestNativeBootAndTouch(t *testing.T) {
	prev := panel
	n := projection()
	panel = n
	defer func() { panel = prev }()
	sh := shell.New()
	var settings schema.Screen
	gg.SetTheme(appearance.Look("", "", "medium", settings.Font, settings.Custom))
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	w := gg.SimpleWindow("EVE", 1280, 800, sh, func(w *gg.Window) { w.SetView(home(sh, cancel)) })
	sink := new(nativeSink)
	r, e := newRenderer(&submission{Sink: sink, sh: sh}, w)
	if e != nil {
		cancel()
		t.Fatal(e)
	}
	openGlass(sh)
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx, w) }()
	defer func() { cancel(); <-done; sh.Top().(*page).close() }()
	for !sink.orb.Load() && ctx.Err() == nil {
		time.Sleep(20 * time.Millisecond)
	}
	if !n.ready.Load() || !sink.orb.Load() {
		t.Fatal("Home or GPU submission missing")
	}
	r.Touch(backend.Began, 1, 273, 751)
	r.Touch(backend.Ended, 1, 273, 751)
	waitFor := func(check func(*page) bool) {
		t.Helper()
		for ctx.Err() == nil {
			result := make(chan bool, 1)
			w.QueueCommand(func(*gg.Window) { result <- check(sh.Top().(*page)) })
			select {
			case ok := <-result:
				if ok {
					return
				}
			case <-ctx.Done():
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("native touch or submission timed out")
	}
	waitFor(func(p *page) bool { return p.navReady && p.current.route() == "Apps" && p.viewport.next() < 0 })
	r.Touch(backend.Began, 2, 440, 500)
	waitFor(func(p *page) bool { return p.holding })
	r.Touch(backend.Moved, 2, 440, 456)
	waitFor(func(p *page) bool { return p.holding && p.viewport.displayed == 44 && p.viewport.next() < 0 })
	var bytes uint64
	waitFor(func(p *page) bool { bytes = sink.uploaded; return true })
	r.Touch(backend.Moved, 2, 440, 444)
	waitFor(func(p *page) bool { return p.viewport.displayed == 56 })
	waitFor(func(p *page) bool {
		if bytes != sink.uploaded {
			t.Error("warm Launcher movement uploaded texture data")
		}
		return true
	})
	r.Touch(backend.Ended, 2, 440, 444)
	waitFor(func(p *page) bool { return !p.holding && p.model.Page == "Apps" })

	tap := func(id uint64, x, y float32) {
		r.Touch(backend.Began, id, x, y)
		r.Touch(backend.Ended, id, x, y)
	}
	tap(3, 1228, 50)
	waitFor(func(p *page) bool { return p.navReady && p.current.route() == "Settings" && p.viewport.next() < 0 })
	tap(4, 1049, 207)
	waitFor(func(p *page) bool {
		return p.navReady && p.current.model.Nav.Stack[0] == "Privacy" && p.viewport.next() < 0
	})
	r.Touch(backend.Began, 5, 600, 480)
	waitFor(func(p *page) bool { return p.holding })
	r.Touch(backend.Moved, 5, 600, 436)
	waitFor(func(p *page) bool { return p.viewport.displayed == 44 && p.viewport.next() < 0 })
	waitFor(func(*page) bool { bytes = sink.uploaded; return true })
	r.Touch(backend.Moved, 5, 600, 424)
	waitFor(func(p *page) bool { return p.viewport.displayed == 56 })
	waitFor(func(*page) bool {
		if bytes != sink.uploaded {
			t.Error("warm Settings movement uploaded texture data")
		}
		return true
	})
	r.Touch(backend.Ended, 5, 600, 424)
	waitFor(func(p *page) bool { return !p.holding && p.model.Nav.Stack[0] == "Privacy" })
	w.QueueCommand(func(w *gg.Window) {
		sh.Top().(*page).resetScroll()
		r.SetRotation(1)
		w.EventFn(&gg.Event{Type: gg.EventResized, WindowWidth: 800, WindowHeight: 1280})
	})
	waitFor(func(p *page) bool {
		return p.navReady && p.current.model.Portrait && p.model.Nav.Stack[0] == "Privacy" && p.viewport.displayed == 0
	})
}

func TestPanelSettings(t *testing.T) {
	n := projection()
	n.path = t.TempDir() + "/panel.json"
	p := new(page)
	n.refresh(p, time.Now())
	for _, action := range []string{
		"Settings", "category/Privacy", "pref/allow", "Apply", "pref/wakeEnabled", "Apply", "pref/wakeSensitivity", "value/2", "Apply",
		"category/Interface", "pref/Appearance", "quality/high", "Back", "pref/motion", "Apply", "pref/hours", "Apply",
		"category/Display", "pref/after", "value/1", "Apply",
	} {
		n.apply(p, action)
	}
	var saved kitchen.Settings
	if !kitchen.Read(n.path, &saved) || !saved.AllowMic || !saved.WakeEnabled || saved.WakeSensitivity != 2 || saved.FPS != 30 ||
		!saved.Reduced || !saved.Hours24 || idleDuration(saved.Timeout, 60) != 30*time.Second {
		t.Fatalf("settings %+v", saved)
	}
	n.locked = true
	if n.save(kitchen.Settings{}) {
		t.Fatal("lock bypass")
	}
}

func TestMicSwitchEvents(t *testing.T) {
	n := projection()
	n.slider.Store(nil)
	keys := new(buttons.Controller)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	defer func() { cancel(); <-done }()
	ticks := make(chan time.Time, 1)
	var sample atomic.Pointer[micSwitch]
	sample.Store(&micSwitch{true, true})
	go func() {
		defer close(done)
		n.watchMic(ctx, keys, func() (bool, bool) { s := sample.Load(); return s.muted, s.known }, ticks)
	}()
	p := new(page)
	check := func(want micSwitch, muted, known bool) {
		t.Helper()
		deadline := time.Now().Add(time.Second)
		for {
			s := n.slider.Load()
			if s != nil && *s == want {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("slider did not propagate", want)
			}
			time.Sleep(time.Millisecond)
		}
		n.refresh(p, time.Now())
		m := p.model
		if m.Voice || m.Muted != muted || m.Known != known || m.Prefs.SwitchKnown != want.known || m.Prefs.SwitchMuted != (want.muted && want.known) {
			t.Fatalf("wrong privacy for %+v, muted=%v known=%v", want, m.Muted, m.Known)
		}
	}
	edge := func(muted, known bool) {
		sample.Store(&micSwitch{muted, known})
		keys.Deliver(buttons.Event{Button: buttons.MicMute, Pressed: muted})
	}
	check(micSwitch{true, true}, true, true)
	before := p.model
	edge(false, true)
	check(micSwitch{false, true}, true, true)
	if before == p.model || n.settings.AllowMic {
		t.Fatal("software block obscured edge or was cleared")
	}
	// A saved software block must keep the mute symbol, but changing
	// the physical switch must still change the visible explanation.
	for _, route := range []string{"Home", "Privacy"} {
		a, b := before, p.model
		if route == "Privacy" {
			for _, m := range []*glass.Model{&a, &b} {
				m.Apply("Settings")
				m.Apply("category/Privacy")
			}
		}
		now := p.wall()
		first := glass.PilotDraw(a, now, nil, new(atomic.Bool), nil)
		second := glass.PilotDraw(b, now, nil, new(atomic.Bool), nil)
		if bytes.Equal(first.Pix, second.Pix) {
			t.Fatalf("%s did not repaint the switch", route)
		}
	}
	n.settings.AllowMic = true
	check(micSwitch{false, true}, false, true)
	edge(true, true)
	check(micSwitch{true, true}, true, true)
	state := *n.state.Load()
	state.Blocked = true
	n.state.Store(&state)
	edge(false, true)
	check(micSwitch{false, true}, true, true)
	clear := state
	clear.Blocked = false
	n.state.Store(&clear)
	check(micSwitch{false, true}, false, true)
	edge(false, false)
	check(micSwitch{}, true, false)
	sample.Store(&micSwitch{false, true})
	ticks <- time.Now()
	check(micSwitch{false, true}, false, true)
	n.state.Store(&kitchen.State{})
	check(micSwitch{false, true}, true, false)
}

func TestPlaylistContactMovesBeforeRelease(t *testing.T) {
	sh := shell.New()
	var settings schema.Screen
	gg.SetTheme(appearance.Look("", "", "medium", settings.Font, settings.Custom))
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	w := gg.SimpleWindow("Music", 1280, 800, sh, func(w *gg.Window) { w.SetView(home(sh, cancel)) })
	p := &page{wall: time.Now}
	p.model.Prefs.Native = true
	p.model.Reduced = true
	p.model.OpenHouseApp("media")
	h := &p.model.HouseApps
	h.Player = "kitchen"
	h.Reply = &glass.AppReply{Players: []glass.AppPlayer{{AppSource: glass.AppSource{ID: "kitchen"}, MusicAssistant: true}}}
	p.model.Apply("shelf/4")
	h.MusicList = &glass.AppReply{MusicItems: make([]glass.MusicItem, 60)}
	for i := range h.MusicList.MusicItems {
		h.MusicList.MusicItems[i] = glass.MusicItem{Name: "Song", Kind: "track"}
	}
	sh.Push(p)
	sink := new(nativeSink)
	metrics := &scrollProfile{samples: make(chan scrollSample, 128)}
	metrics.enabled.Store(true)
	previousCapture := scrollCapture
	scrollCapture = metrics
	defer func() { scrollCapture = previousCapture }()
	r, err := newRenderer(&submission{Sink: sink, sh: sh, scroll: metrics}, w)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx, w) }()
	defer func() { cancel(); <-done; p.close() }()
	wait := func(check func() bool) {
		t.Helper()
		var state string
		for ctx.Err() == nil {
			type status struct {
				ok    bool
				state string
			}
			result := make(chan status, 1)
			w.QueueCommand(func(*gg.Window) {
				ok := check()
				result <- status{ok, fmt.Sprintf("from=%t holding=%t drag=%t offset=%d displayed=%d lastY=%d canScroll=%t position=%d work=%t ready=%t nav=%t",
					p.scrollFromViewport, p.holding, p.scrollGesture.dragging, p.viewport.offset, p.viewport.displayed, p.scrollGesture.lastY, p.canScrollViewport(), p.model.MusicPosition(), p.viewport.work != nil, p.viewport.ready.tile != nil, p.navReady)}
			})
			select {
			case got := <-result:
				state = got.state
				if got.ok {
					return
				}
			case <-ctx.Done():
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("touch or presentation timed out", state)
	}
	wait(func() bool { return p.navReady && p.viewport.next() < 0 })
	var width atomic.Int32
	var epoch atomic.Uint32
	width.Store(1280)
	send := contacts(sh, w, r, &width, &epoch)
	send(touch.Contact{ID: 1, Phase: touch.Down, X: 500, Y: 450})
	wait(func() bool { return p.holding })
	send(touch.Contact{ID: 1, Phase: touch.Move, X: 500, Y: 410})
	wait(func() bool { return p.viewport.displayed == 40 && p.viewport.next() < 0 })
	var uploaded uint64
	var initial *screen
	var serial uint64
	wait(func() bool {
		for len(metrics.samples) > 0 {
			<-metrics.samples
		}
		uploaded, initial, serial = sink.uploaded, p.current, p.serial
		p.navReady = false
		p.job = &request{frameKey: p.current.frameKey} // Simulate an outstanding paint.
		return true
	})
	for _, y := range []int{404, 397, 385} {
		send(touch.Contact{ID: 1, Phase: touch.Move, X: 500, Y: y})
		wait(func() bool { return p.holding && p.viewport.displayed == 450-y })
	}
	wait(func() bool {
		if p.current != initial || p.serial != serial || sink.uploaded != uploaded {
			t.Error("cached movement changed the stationary frame or uploaded pixels")
		}
		timed := 0
		for len(metrics.samples) > 0 {
			if sample := <-metrics.samples; sample.touch >= 0 {
				timed++
				if sample.bytes != 0 || sample.full != 0 || sample.reused == 0 {
					t.Errorf("cached movement profile = %+v", sample)
				}
			}
		}
		if timed != 3 {
			t.Errorf("recorded %d touch-to-submit samples, want 3", timed)
		}
		p.job = nil
		return true
	})
	send(touch.Contact{ID: 1, Phase: touch.Up, X: 500, Y: 385})
	wait(func() bool { return !p.holding && p.navReady })
	time.Sleep(100 * time.Millisecond)
	wait(func() bool {
		if p.model.Nav.Offset != 0 || p.model.Nav.MusicRemainder != 65 || p.model.HouseAppRoute() != "Music folder/shelf://tracks" {
			t.Error("reduced-motion drag coasted, selected or paged")
		}
		p.model.Reduced = false
		w.InvalidateLayout()
		return true
	})
	wait(func() bool { return p.navReady && !p.current.model.Reduced })
	send(touch.Contact{ID: 2, Phase: touch.Down, X: 500, Y: 450})
	wait(func() bool { return p.holding })
	send(touch.Contact{ID: 2, Phase: touch.Move, X: 500, Y: 405})
	wait(func() bool { return p.viewport.displayed == 110 })
	send(touch.Contact{ID: 2, Phase: touch.Up, X: 500, Y: 405})
	wait(func() bool { return !p.holding && p.viewport.displayed > 110 })

	// Rotating invalidates landscape bands and cancels the coast.
	wait(func() bool {
		p.resetScroll()
		epoch.Add(1)
		width.Store(800)
		r.SetRotation(1)
		w.EventFn(&gg.Event{Type: gg.EventResized, WindowWidth: 800, WindowHeight: 1280})
		return true
	})
	wait(func() bool {
		return p.navReady && p.current != nil && p.current.model.Portrait && sink.rotation == 1 &&
			p.viewport.source != nil && p.viewport.next() < 0
	})
	wait(func() bool {
		if p.viewport.source.Bounds.Min.X != 28 || p.viewport.source.Bounds.Min.Y != 222 {
			t.Error("rotated viewport has landscape coordinates")
		}
		return true
	})
	send(touch.Contact{ID: 3, Phase: touch.Down, X: 77, Y: 1215})
	wait(func() bool { return p.holding })
	send(touch.Contact{ID: 3, Phase: touch.Up, X: 77, Y: 1215})
	wait(func() bool {
		return p.navReady && p.current.route() == "Home" && p.current.view.Soft && p.viewport.source.Bands == 0
	})
}

func TestMusicSeekPreviewsUntilRelease(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	n := projection()
	n.home.ctx = ctx
	previous := panel
	panel = n
	defer func() { panel = previous }()
	seeks := make(chan int, 2)
	n.apps.client = appFixture(func(_ context.Context, action, id, item string, value int) ([]byte, error) {
		if action == "music-control" && id == "kitchen" && item == "seek" {
			seeks <- value
		}
		return []byte(`{"Accepted":true}`), nil
	})
	p := &page{model: playlistFixture(false), wall: time.Now}
	p.model.Management.State = terminal.Connected
	p.model.FPS = n.settings.FPS
	p.model.Apply("Music playing")
	player := &p.model.HouseApps.Reply.Players[0]
	player.Duration, player.Position, player.State, player.Title = 200, 10, "paused", "Fixture track"
	player.Controls = append(player.Controls, "seek")
	sh := shell.New()
	sh.Push(p)
	var settings schema.Screen
	gg.SetTheme(appearance.Look("", "", "medium", settings.Font, settings.Custom))
	w := gg.SimpleWindow("Music", 1280, 800, sh, func(w *gg.Window) { w.SetView(home(sh, cancel)) })
	sink := new(nativeSink)
	r, err := newRenderer(&submission{Sink: sink, sh: sh}, w)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx, w) }()
	defer func() { cancel(); <-done; p.close() }()
	wait := func(check func() bool) {
		t.Helper()
		for ctx.Err() == nil {
			result := make(chan bool, 1)
			w.QueueCommand(func(*gg.Window) { result <- check() })
			select {
			case valid := <-result:
				if valid {
					return
				}
			case <-ctx.Done():
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatal("slider preview did not reach the window")
	}
	wait(func() bool { return p.navReady })
	r.Touch(backend.Began, 1, 725, 337)
	wait(func() bool { return p.holding && !p.dragSlider.Empty() })
	r.Touch(backend.Moved, 1, 950, 337)
	wait(func() bool { return p.dragSliderX == 950 && p.model.MusicOutput().Position == 10 })
	select {
	case <-seeks:
		t.Fatal("drag sent a request before release")
	default:
	}
	r.Touch(backend.Ended, 1, 950, 337)
	select {
	case got := <-seeks:
		if got != 130 {
			t.Fatalf("released at %d seconds, want 130", got)
		}
	case <-ctx.Done():
		t.Fatal("release did not send a seek")
	}
	wait(func() bool { return !p.holding && p.dragSlider.Empty() })
}

func TestNativeSmartHomeSliderAndRotation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	previous := panel
	n := projection()
	panel = n
	defer func() { panel = previous }()
	p := &page{wall: time.Now}
	p.model.Prefs.Native = true
	p.model.FPS = n.settings.FPS
	p.model.ObserveHouse(house.Fixture().Discover(), false)
	p.model.Apply("house")
	p.model.Apply("Lighting")
	p.model.Apply("device/light.desk")
	sh := shell.New()
	sh.Push(p)
	var settings schema.Screen
	gg.SetTheme(appearance.Look("", "", "medium", settings.Font, settings.Custom))
	w := gg.SimpleWindow("Smart Home", 1280, 800, sh, func(w *gg.Window) { w.SetView(home(sh, cancel)) })
	sink := new(nativeSink)
	renderer, err := newRenderer(&submission{Sink: sink, sh: sh}, w)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- renderer.Run(ctx, w) }()
	defer func() { cancel(); <-done; p.close() }()
	wait := func(check func() bool) {
		t.Helper()
		for ctx.Err() == nil {
			result := make(chan bool, 1)
			w.QueueCommand(func(*gg.Window) { result <- check() })
			select {
			case ok := <-result:
				if ok {
					return
				}
			case <-ctx.Done():
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatal("Smart Home touch or rotation timed out")
	}
	wait(func() bool { return p.navReady && p.viewport.next() < 0 })
	renderer.Touch(backend.Began, 1, 620, 456)
	wait(func() bool { return p.holding && !p.dragSlider.Empty() })
	var bytes uint64
	wait(func() bool { bytes = sink.uploaded; return true })
	renderer.Touch(backend.Moved, 1, 1170, 456)
	wait(func() bool { return p.dragSliderX == 1170 })
	wait(func() bool {
		if sink.uploaded != bytes || p.model.House.Result != "" {
			t.Error("slider preview uploaded a texture or changed confirmed state")
		}
		return true
	})
	renderer.Touch(backend.Ended, 1, 1170, 456)
	wait(func() bool { return p.navReady && p.model.House.Result == house.Requested && p.dragSlider.Empty() })
	w.QueueCommand(func(w *gg.Window) {
		renderer.SetRotation(1)
		w.EventFn(&gg.Event{Type: gg.EventResized, WindowWidth: 800, WindowHeight: 1280})
	})
	wait(func() bool { return p.navReady && p.current.model.Portrait && sink.rotation == 1 })
	if p.model.House.Result != house.Requested {
		t.Fatal("rotation discarded the draft")
	}
}
