//go:build linux && tsv01_pilot && payload && (eve_synthetic || eve_native) && !eve_glass_primary

// The Penghu renderer runs as a standalone pilot or a supervised native UI.
package main

import (
	"context"
	"fmt"
	"image"
	"log"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/ygelfand/LANovo/internal/board"
	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/hardware/display"
	"github.com/ygelfand/LANovo/internal/hardware/motion"
	hwtouch "github.com/ygelfand/LANovo/internal/hardware/touch"
	"github.com/ygelfand/LANovo/internal/house"
	"github.com/ygelfand/LANovo/internal/terminal"
	"github.com/ygelfand/libcountertop/pkg/display/appearance"
	"github.com/ygelfand/libcountertop/pkg/display/drawer"
	backend "github.com/ygelfand/libcountertop/pkg/display/gogui"
	"github.com/ygelfand/libcountertop/pkg/display/navigation"
	"github.com/ygelfand/libcountertop/pkg/display/shell"
	"github.com/ygelfand/libcountertop/pkg/display/style"
	"github.com/ygelfand/libcountertop/pkg/display/surface"
	"github.com/ygelfand/libcountertop/pkg/display/widgets"
	"github.com/ygelfand/libcountertop/pkg/input/touch"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
	"golang.org/x/sync/errgroup"
)

type files struct{}

func (files) ReadFile(path string) ([]byte, error) { return os.ReadFile(path) }

// The native entry installs one hardware owner. Offline pilot builds leave
// it nil and retain their original drawer and fixtures.
var panel interface {
	start(context.Context, *gg.Window)
	refresh(*page, time.Time) bool
	apply(*page, string)
	wake(touch.Contact) bool
	submitted()
	sensor(bool)
}

type page struct {
	viewport           nativeViewport
	viewportScreen     *screen
	viewportList       *glass.AppReply
	contentOffsets     [8]contentOffset
	scrollGesture      scrollGesture
	scrollFromViewport bool
	dragSlider         image.Rectangle
	dragSliderX        int
	wall               func() time.Time
	model              glass.Model
	lab                *house.Lab
	frames             [slots]*screen
	job                *request
	serial, fresh      uint64
	holding, low       bool
	orb                *image.RGBA
	orbTimer           *time.Timer
	deadline           time.Time
	flash              bool
	window             *gg.Window
	lastInput          time.Time
	fastFrames         int
	step               time.Duration
	navReady           bool
	cached             bool

	current, outgoing             *screen
	sequence                      uint64
	fadeStart, lastFrame, release time.Time
	timer                         *time.Timer
	origin                        image.Point
	pressed                       image.Rectangle
	action                        string
	pending, returning, warmed    atomic.Bool
	down, up                      atomic.Pointer[time.Time]
	feedback                      time.Time
}

func (*page) Covers() bool           { return true }
func (*page) Timeout() time.Duration { return 24 * time.Hour }

func openGlass(sh *shell.Shell) {
	if sh.Open() {
		return
	}
	if panel != nil {
		p := &page{wall: time.Now}
		panel.refresh(p, time.Now())
		sh.Push(p)
		return
	}
	p := &page{lab: house.Fixture(), wall: time.Now}
	m := &p.model
	m.Management.State = terminal.Disabled
	m.FPS = 15 // Balanced for the offline pilot.
	m.Reduced = os.Getenv("EVE_PILOT_REDUCED") == "1"
	m.Muted = true
	m.Viewer.Blocked = true
	now := time.Now()
	m.Demo = glass.Fixtures(now, 0)
	m.ObserveDay(pilotDay(now), now)
	m.Admin.Enabled = true
	m.Admin.Everyday = glass.EverydayFixture()
	m.Prefs.Enabled = true
	m.ObserveHouse(p.lab.Discover(), true)
	sh.Push(p)
}

func (p *page) apply(action string) {
	if panel != nil {
		panel.apply(p, action)
		return
	}
	// Effects are never dispatched to native services.
	if p.model.Apply(action) == "house-refresh" {
		p.lab.Refresh()
		p.model.ObserveHouse(p.lab.Discover(), false)
	}
}

func home(sh *shell.Shell, exit func()) func(*gg.Window) gg.View {
	rail := drawer.New(drawer.Options{Shell: sh})
	rail.Add(drawer.Entry{Name: func() string { return "EVE" }, Open: func() { openGlass(sh) }})
	rail.Add(drawer.Entry{Name: func() string { return "Exit" }, Order: 90, Open: exit})
	kit := widgets.Toolkit{Kit: func() style.Kit { return style.ByName("").Kit },
		Pressable: func(layout func(gg.ContainerCfg) gg.View, cfg gg.ContainerCfg, do func(gg.EventCtx)) gg.View {
			cfg.OnClick = func(e gg.EventCtx) { e.Consume(); do(e); e.Window.InvalidateLayout() }
			return layout(cfg)
		}}
	return func(w *gg.Window) gg.View {
		if p, ok := sh.Top().(*page); ok {
			return p.build(w)
		}
		for _, key := range keys {
			gg.DropImage(key)
		}
		var entries []widgets.RailEntry
		for _, e := range rail.Entries() {
			entries = append(entries, widgets.RailEntry{Label: e.Label(), Open: e.Open})
		}
		t := gg.CurrentTheme()
		return gg.Column(gg.ContainerCfg{Sizing: gg.FillFill, Color: t.Cfg.ColorPanel, HAlign: gg.HAlignCenter, VAlign: gg.VAlignMiddle,
			Content: []gg.View{gg.Label("TSV-01   /   Offline", t.Cfg.TextStyleDef), gg.Label("Tap EVE below. Swipe left from the right edge to return.", t.Cfg.TextStyleDef),
				widgets.Floating(0, kit.Rail(w, widgets.RailOptions{Entries: entries, Edge: schema.EdgeBottom}))}})
	}
}

func contacts(sh *shell.Shell, w *gg.Window, r *backend.Renderer, width *atomic.Int32, rotation *atomic.Uint32) func(touch.Contact) {
	type press struct {
		point [2]int
		epoch uint32
	}
	starts := map[int]press{}
	return func(t touch.Contact) {
		if panel != nil && panel.wake(t) {
			return
		}
		var start time.Time
		if profile && (t.Phase == touch.Down || t.Phase == touch.Up) {
			start = time.Now()
			if p, ok := sh.Top().(*page); ok {
				if t.Phase == touch.Down {
					p.down.Store(&start)
				} else {
					p.up.Store(&start)
				}
			}
			defer func() { log.Printf("input phase=%v enqueue_us=%d", t.Phase, time.Since(start).Microseconds()) }()
		}
		sh.Touch()
		phase := backend.Moved
		switch t.Phase {
		case touch.Down:
			phase = backend.Began
			starts[t.ID] = press{[2]int{t.X, t.Y}, rotation.Load()}
		case touch.Up:
			phase = backend.Ended
			from, ok := starts[t.ID]
			delete(starts, t.ID)
			if ok && from.epoch != rotation.Load() {
				r.Touch(backend.Cancelled, uint64(t.ID), float32(t.X), float32(t.Y))
				return
			}
			if ok && sh.Open() && navigation.BackSweep(from.point, t.X, t.Y, int(width.Load())) {
				// The toolkit synthesizes mouse-up even for cancellation.
				if p, ok := sh.Top().(*page); ok {
					p.returning.Store(true)
				}
				r.Touch(backend.Cancelled, uint64(t.ID), float32(t.X), float32(t.Y))
				w.QueueCommand(func(w *gg.Window) {
					if panel != nil {
						if p, ok := sh.Top().(*page); ok {
							p.holding, p.flash, p.action = false, false, ""
							p.resetScroll()
							p.returning.Store(false)
							p.apply("Back")
							p.advance()
							w.InvalidateLayout()
						}
						return
					}
					if p, ok := sh.Top().(*page); ok {
						p.close()
					}
					sh.Pop()
					w.InvalidateLayout()
				})
				return
			}
		}
		if scrollCapture != nil && phase != backend.Began {
			scrollCapture.input(t.X, t.Y, phase == backend.Ended, t.At)
		}
		r.Touch(phase, uint64(t.ID), float32(t.X), float32(t.Y))
	}
}

func run(parent context.Context) error {
	ctx, stop := context.WithCancel(parent)
	defer stop()
	b := board.Penghu
	if err := board.Detected(); err != nil {
		// The normal matcher also requires an audio input. Only use the panel
		// and the Penghu touch names for this display-only fallback.
		facts, e := board.Read(files{})
		if e != nil || facts.Width != b.PanelWidth || facts.Height != b.PanelHeight {
			return err
		}
		board.Set(b)
	}
	if board.Current().Name != b.Name {
		return fmt.Errorf("expected Penghu")
	}
	d, s := display.Get(), hwtouch.Get()
	if err := s.Start(ctx); err != nil {
		return err
	}
	defer s.Close()
	d.SetOrientation(display.Mounted())
	if err := d.Start(ctx); err != nil {
		return err
	}
	defer d.Close()
	c := d.Helper()
	const layer = 60
	nw, nh := d.Native()
	if err := c.UIOpen(layer, nw, nh, 5); err != nil {
		return err
	}
	defer c.VideoClose(layer)
	scrollCapture = openScrollProfile()
	if scrollCapture != nil {
		defer scrollCapture.close()
	}
	sh := shell.New()
	var settings schema.Screen
	gg.SetTheme(appearance.Look(settings.Style, settings.Theme, b.UISize, settings.Font, settings.Custom))
	vw, vh := d.Size()
	w := gg.SimpleWindow("EVE", vw, vh, sh, func(w *gg.Window) { w.SetView(home(sh, stop)) })
	r, err := newRenderer(&submission{Sink: surface.UILayer{C: c, ID: layer}, sh: sh, scroll: scrollCapture}, w)
	if err != nil {
		return err
	}
	if panel != nil {
		panel.start(ctx, w)
		openGlass(sh)
	}
	r.SetRotation(int(d.Orientation()) / 90)
	var width atomic.Int32
	var rotation atomic.Uint32
	width.Store(int32(vw))
	detach := s.Contacts.Listen(contacts(sh, w, r, &width, &rotation))
	defer detach()
	group, live := errgroup.WithContext(ctx)
	for _, run := range []func(context.Context) error{d.Run, s.Run} {
		group.Go(func() error { defer stop(); return run(live) })
	}
	group.Go(func() error {
		tracker := motion.NewTracker()
		sensor, bus, err := motion.Open()
		if panel != nil {
			panel.sensor(err == nil)
		}
		if err == nil {
			defer bus.Close()
		} else {
			log.Print(err)
		}
		minute := time.Now().Unix() / 60
		var check time.Time
		low := false
		tick := time.NewTicker(250 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-live.Done():
				return nil
			case now := <-tick.C:
				if sensor != nil {
					if sample, e := sensor.Read(); e == nil && tracker.Update(sample) {
						rot := tracker.Orientation()
						w.QueueCommand(func(w *gg.Window) {
							if p, ok := sh.Top().(*page); ok {
								p.holding, p.flash, p.action = false, false, ""
								p.resetScroll()
							}
							rotation.Add(1)
							d.SetOrientation(rot)
							r.SetRotation(int(rot) / 90)
							x, y := rot.Size(nw, nh)
							width.Store(int32(x))
							w.EventFn(&gg.Event{Type: gg.EventResized, WindowWidth: x, WindowHeight: y})
						})
					}
				}
				if p, ok := sh.Top().(*page); ok {
					previous := low
					if now.Sub(check) >= 5*time.Second {
						low = memoryLow(low)
						check = now
					}
					pressure := low
					update := now.Unix()/60 != minute || p.pending.Load()
					minute = now.Unix() / 60
					if panel == nil && !update && previous == low && p.warmed.Load() {
						continue
					}
					w.QueueCommand(func(w *gg.Window) {
						if sh.Top() == p {
							if panel != nil && panel.refresh(p, time.Now()) {
								w.InvalidateLayout()
							}
							p.pressure(pressure)
							if update {
								p.advance()
								w.InvalidateLayout()
							} else {
								if !p.warmed.Load() {
									p.warm(w, p.wall())
								}
							}
						}
					})
				}
			}
		}
	})
	if panel == nil {
		log.Print("TSV-01 offline drawer ready")
	}
	err = r.Run(live, w)
	if p, ok := sh.Top().(*page); ok {
		p.close()
	}
	stop()
	if e := group.Wait(); e != nil {
		return e
	}
	return err
}

func prepareTemp(root string) (string, error) {
	if err := os.Mkdir(root, 0700); err != nil && !os.IsExist(err) {
		return "", err
	}
	info, err := os.Lstat(root)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return "", fmt.Errorf("unsafe pilot temp directory %s", root)
	}
	if err = os.Chmod(root, 0700); err != nil {
		return "", err
	}
	return os.MkdirTemp(root, "run-")
}

func start(ctx context.Context) error {
	if panel != nil {
		// Hold the hardware lease across startup and surface teardown.
		lock, err := os.OpenFile("/data/misc/eve/panel.lock", os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			return err
		}
		defer lock.Close()
		if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			return err
		}
	}

	dir, err := prepareTemp("/data/misc/lanovo/pilot-tmp")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err = os.Setenv("TMPDIR", dir); err != nil {
		return err
	}
	return run(ctx)
}

func main() {
	if profile {
		log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := start(ctx); err != nil {
		log.Fatal(err)
	}
}

// Same sample readings as eve-preview, dated relative to this session.
func pilotDay(now time.Time) *glass.Daily {
	d := &glass.Daily{ClockValid: true}
	a := &d.Weather
	*a = glass.Conditions{Title: "partly cloudy", Temperature: "68 F", Humidity: "54%", Feels: "67 F", Wind: "9 mph", Entity: "Synthetic weather", State: "Synthetic", Forecast: "Synthetic forecast"}
	for i, row := range [][3]string{{"partly cloudy", "69", "51"}, {"sunny", "71", "55"}, {"rainy", "65", "46"}, {"cloudy", "61", "43"}, {"sunny", "61", "40"}} {
		a.Days[i] = glass.ForecastDay{Date: now.AddDate(0, 0, i).Format("Mon 2"), Condition: row[0], High: row[1], Low: row[2]}
		a.DayCount++
	}
	return d
}
