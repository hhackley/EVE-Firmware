//go:build eve_synthetic

package gui

import (
	"bytes"
	"context"
	"github.com/ygelfand/libcountertop/pkg/display/ui"
	"github.com/ygelfand/libcountertop/pkg/display/widgets"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/ygelfand/libcountertop/pkg/assistant/turn"
	entry "github.com/ygelfand/libcountertop/pkg/display/drawer"
	"github.com/ygelfand/libcountertop/pkg/display/screens"
	shared "github.com/ygelfand/libcountertop/pkg/display/shell"

	bulletin "github.com/ygelfand/LANovo/internal/announcement"
	"github.com/ygelfand/LANovo/internal/board"
	"github.com/ygelfand/LANovo/internal/config"
	"github.com/ygelfand/LANovo/internal/feature/assistant"
	"github.com/ygelfand/LANovo/internal/feature/clock"
	"github.com/ygelfand/LANovo/internal/feature/drawer"
	"github.com/ygelfand/LANovo/internal/feature/lock"
	"github.com/ygelfand/LANovo/internal/feature/privacy"
	"github.com/ygelfand/LANovo/internal/feature/remember"
	"github.com/ygelfand/LANovo/internal/feature/settings"
	"github.com/ygelfand/LANovo/internal/feature/shell"
	"github.com/ygelfand/LANovo/internal/feature/voice"
	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/hardware/buttons"
	"github.com/ygelfand/LANovo/internal/house"
	"github.com/ygelfand/LANovo/internal/layout"
	"github.com/ygelfand/LANovo/internal/terminal"
	slot "github.com/ygelfand/libcountertop/pkg/runtime/remember"
)

// Only the GUI thread owns the model and texture.
func layoutSlot() slot.Slot[glass.Layout] {
	return slot.NewSlot[glass.Layout](remember.Get(), "eve.house.lab.v1")
}

const videoInterval = 125 * time.Millisecond

var labVideo = house.VideoFixture()
var unavailableHouse = &house.Catalog{Status: "Disconnected"}
var restrictedHouse = &house.Catalog{Status: "Restricted"}

func houseScopeAvailable(s terminal.Snapshot) bool {
	return s.State == terminal.Disabled || s.State == terminal.Connected
}

func sameHouseScope(a, b terminal.Snapshot) bool {
	return houseScopeAvailable(a) && houseScopeAvailable(b) &&
		a.Config.Room == b.Config.Room && a.Config.Revision == b.Config.Revision
}

func currentHouseScope(previous terminal.Snapshot) bool {
	if c := labClient().client; c != nil {
		return sameHouseScope(previous, c.Snapshot())
	}
	return previous.State == terminal.Disabled
}

func houseTouchCurrent(shown, model glass.Household, current *house.Catalog) bool {
	return shown == model && (shown.Catalog == current || shown.Catalog == unavailableHouse || shown.Catalog == restrictedHouse)
}

type glassPage struct {
	receiverSerial   uint64
	noticeFrame      uint64
	lab              *house.Lab
	catalog          atomic.Pointer[house.Catalog]
	unsubscribe      func()
	houseMu          sync.Mutex // fences subscription, video, upload and hide
	generation       atomic.Uint64
	houseHidden      atomic.Bool
	videoInvalidated atomic.Bool
	videoNext        time.Time
	videoOwner       *terminal.Client
	selection        *pendingSelect
	newsMu           sync.Mutex
	feed             sharedFeed
	news             *bulletin.Engine
	newsRoom         string
	output           bulletin.Audio
	player           mediaBridge
	daily            dailySource
	ctx              context.Context
	request          <-chan bool
	requestDraft     uint64
	model, last      glass.Model
	answered, ending string
	reset            atomic.Bool
	view             *glass.View
	minute           int64
	frame            int
	src              string
	orb              string
	budget           glass.Budget
	elapsed          time.Duration
}

var page = &glassPage{model: glass.Model{Demo: glass.Fixtures(time.Now(), 0)}}
var cadence atomic.Int64

func (*glassPage) Covers() bool           { return true }
func (*glassPage) Timeout() time.Duration { return 24 * time.Hour }
func eveScreen(v shared.View) *screens.Screen {
	if !glassVisible(v) {
		return nil
	}
	return &screens.Screen{View: v, Clear: true, Fixed: true, Build: page.build}
}
func (m *management) mount(ctx context.Context) {
	s := shell.Get()
	page.ctx = ctx
	drawer.Get().Add(entry.Entry{Name: func() string { return "EVE" }, Icon: "mdi:home", Open: func() {
		if s.Top() != page {
			s.Push(page)
		}
	}})
	unwatch := s.Changed.Listen(func(shared.Change) {
		visible := glassVisible(s.Top())
		assistant.GlassVisible.Store(visible)
		if !visible {
			page.suspendHouse()
			if !slices.Contains(s.Views(), shared.View(page)) {
				page.reset.Store(true)
				page.daily.radar.Store(false)
			}
			announcement.stop()
		}
	})
	unvoice := voice.Shown.Listen(func(turn.Showing) {
		if assistant.GlassVisible.Load() {
			s.Redraw()
		}
	})
	unprivacy := privacy.Get().Watch(func() {
		if privacy.Get().CameraCovered() {
			page.withdrawVideo()
		}
		if assistant.GlassVisible.Load() {
			s.Redraw()
		}
	})
	go page.daily.run(ctx)
	if page.feed.Events != nil {
		go page.monitor(ctx, m)
	}
	if primaryGlass && !s.Open() && config.Get().API.Adopted {
		s.Push(page)
	}
	go func() {
		defer announcement.stop()
		defer unwatch()
		defer page.suspendHouse()
		defer unvoice()
		defer unprivacy()
		defer releaseGlass()
		defer assistant.GlassVisible.Store(false)
		ticker := time.NewTimer(250 * time.Millisecond)
		defer ticker.Stop()
		var last glass.Model
		var minute int64
		var frame int
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				delay := time.Duration(cadence.Load())
				if delay <= 0 || !assistant.GlassVisible.Load() {
					delay = 250 * time.Millisecond
				}
				ticker.Reset(delay)
				a, visible := visibleSample(m.sample)
				if !visible {
					last = glass.Model{}
					continue
				}
				page.checkHouseholdScope(a.Management, m.client)
				next := now.Unix()
				f := 0
				if delay < 250*time.Millisecond {
					f = int(now.UnixNano() / int64(delay))
				} else if cadence.Load() > 0 {
					f = a.Frame(now)
				}
				if last != a || next != minute || frame != f {
					last, minute, frame = a, next, f
					s.Redraw()
				}
			}
		}
	}()
}
func visibleSample(sample func() glass.Model) (glass.Model, bool) {
	if !assistant.GlassVisible.Load() {
		return glass.Model{}, false
	}
	return sample(), true
}

func (m *management) sample() glass.Model {
	a := glass.Model{Firmware: layout.Version, Line: snapshot()}
	if m.client != nil {
		a.Management = m.client.Snapshot()
	} else {
		a.Management.State = terminal.Disabled
	}
	muted, known := buttons.Get().State(buttons.MicMute)
	v := voice.Get()
	a.Connect(v.Ready(), muted || privacy.Get().MicMuted(), known)
	if a.Voice && known && !a.Muted {
		state := voice.State()
		a.Phase = state.Phase.Label()
		a.Generation = state.ID
	}
	return a
}

// Management cannot grant communication rights. Withdrawal can invalidate
// a panel action even while its native peer remains in discovery.
func withdrawn(s terminal.Snapshot) bool {
	switch s.State {
	case terminal.Revoked, terminal.Unenrolled, terminal.Invalid, terminal.Incompatible:
		return true
	}
	return false
}
func currentScope(previous terminal.Snapshot) bool {
	if withdrawn(previous) {
		return false
	}
	if c := labClient().client; c != nil {
		s := c.Snapshot()
		return !withdrawn(s) && s.Config.Room == previous.Config.Room && s.Config.Revision == previous.Config.Revision
	}
	return previous.State == terminal.Disabled
}
func resetNoticeOwner(a *glass.Model, previous terminal.Snapshot) {
	revoked := a.Management.State == terminal.Revoked || a.Management.State == terminal.Unenrolled
	if a.Management.Config.Room != previous.Config.Room || revoked && a.Management.State != previous.State {
		// Retain the serial so old detail actions cannot select a replacement.
		a.Tools.Inbox = glass.Demo{}
		a.Tools.SelectedNotice = ""
	}
}

func (p *glassPage) build(w *gg.Window) gg.View {
	generation := p.generation.Load()
	if p.reset.Swap(false) {
		p.player.bind(nil)
		p.model.Page = ""
		p.model.StopVideo()
		p.model.House.Command = glass.Command{}
		p.model.UI = glass.SettingsUI{}
		p.model.Prefs = glass.Preferences{}
		p.model.Nav = glass.Navigation{}
		p.model.Tools = glass.Tools{Pending: p.request != nil, TimerDraft: p.model.Tools.TimerDraft + 1}
	}
	a := labClient().sample()
	a.Media = p.player.sampleMedia(p.model.Page == "media" && p.model.Nav.Depth == 0)
	if p.model.Page == "media" && p.model.Media.Revision != a.Media.Revision {
		p.model.Nav.Offset = 0
	}
	a.Launcher = p.model.Launcher
	if a.Line.ID == "" || a.Line.ID != p.model.Line.ID || a.Line.Epoch != p.model.Line.Epoch {
		p.answered = ""
		p.ending = ""
	}
	a.Tools = p.model.Tools
	a.Page, a.Reduced = p.model.Page, p.model.Reduced
	a.Demo, a.FPS = p.model.Demo, p.model.FPS
	line := a.Line
	a.Line = p.model.Line
	a.Nav = p.model.Nav
	a.House = p.model.House
	a.Admin = p.model.Admin
	if !a.Admin.Enabled {
		a.Admin.Everyday = glass.EverydayFixture()
	}
	a.Admin.Enabled = true
	switch channel := config.Get().Update.Channel; channel {
	case "stable", "dev":
		a.Admin.Channel = channel
	default:
		a.Admin.Channel = ""
	}
	if a.Page == "diagnostics" && a.Admin.At.IsZero() {
		a.Admin.Metrics = sampleMetrics(glass.Metrics{})
	}
	a.HealthTick(time.Now(), p.model.Management.State)
	if board.Detected() == nil {
		a.Admin.Hardware = board.Current().Model
	}
	if client := labClient().client; client != nil {
		a.Admin.ShortID, a.Admin.LastSync = client.DisplayInfo()
	}
	a.Viewer = p.model.Viewer
	p.houseMu.Lock()
	if generation != p.generation.Load() || !assistant.GlassVisible.Load() {
		p.houseMu.Unlock()
		return nil
	}
	scopeChanged := a.Management != p.model.Management && !sameHouseScope(a.Management, p.model.Management) ||
		a.Admin.ShortID != p.model.Admin.ShortID
	hidden := p.houseHidden.Swap(false)
	videoInvalid := p.videoInvalidated.Swap(false)
	if hidden || scopeChanged || videoInvalid || p.videoOwner != labClient().client {
		a.InvalidateVideo()
	}
	if (hidden || scopeChanged) && p.unsubscribe != nil {
		p.unsubscribe()
		p.unsubscribe = nil
		p.catalog.Store(nil)
	}
	if p.lab == nil {
		p.lab = house.Fixture()
		a.LoadLayout(layoutSlot())
	}
	if !houseScopeAvailable(a.Management) {
		next := unavailableHouse
		if withdrawn(a.Management) {
			next = restrictedHouse
		}
		a.ObserveHouse(next, true)
		a.House.Restricted = withdrawn(a.Management)
	} else {
		if p.unsubscribe == nil {
			p.unsubscribe = p.lab.Subscribe(p.catalog.Store)
		}
		a.ObserveHouse(p.catalog.Load(), hidden || scopeChanged && p.model.House.Catalog != nil)
		if a.House.Result == house.Accepted && a.Page == "house" {
			p.lab.Observe(a.House.Request)
			a.ObserveHouse(p.catalog.Load(), false)
		}
	}
	p.houseMu.Unlock()
	if withdrawn(a.Management) || a.Management.Config.Room != p.model.Management.Config.Room {
		announcement.stop()
		line.Rooms = [32]glass.Room{}
		line.Count = 0
		line.Restricted = true
		if a.Page == "intercom" && (a.Management != p.model.Management || a.Nav.Sheet != "") {
			a.Nav = glass.Navigation{}
		}
	}
	a.Observe(line)
	resetNoticeOwner(&a, p.model.Management)
	a.ObserveDay(p.daily.value.Load(), time.Now())
	a.CheckTask(time.Now())
	a.HouseholdEvents(time.Now())
	p.bulletins(&a)
	a.UI = p.model.UI
	a.Prefs.Enabled = true
	if !p.model.Prefs.Enabled {
		a.Reduced = reducedMotion().Get()
	}
	if a.Page == "Settings" {
		loadPreferences(&a)
		if a.Line.State != "" || a.Day != nil && (a.Day.AlarmRinging || a.Day.TimerRinging) {
			a.FinishSetting("")
		}
	}
	p.checkSelect(&a)
	p.daily.radar.Store(a.RadarVisible())
	if p.request != nil {
		select {
		case ok := <-p.request:
			p.request = nil
			a.Tools.Pending = false
			if a.CreatingTimer(p.requestDraft) {
				if ok {
					a.Nav = glass.Navigation{}
					a.Tools.Hint = "Timer requested"
				} else {
					a.Tools.Hint = "Timer request failed. Check Home Assistant."
				}
			}
		default:
		}
	}
	a.FPS = p.budget.Adapt(a, p.elapsed)
	p.elapsed = 0
	if a.FrameActive() {
		cadence.Store(int64(a.Interval()))
	} else {
		cadence.Store(0)
	}
	requested := p.model.FPS
	width, height := w.WindowSize()
	a.Portrait = height > width
	p.houseMu.Lock()
	defer p.houseMu.Unlock()
	if generation != p.generation.Load() || !assistant.GlassVisible.Load() {
		return nil
	}
	if a.House.Request.ID != "" {
		if a.House.Catalog == p.catalog.Load() && currentHouseScope(a.Management) {
			a.Advance(p.lab)
		} else {
			a.House.Command = glass.Command{}
		}
	}
	cameraBlocked := privacy.Get().CameraCovered() || withdrawn(a.Management)
	var video house.Video
	if !cameraBlocked && houseScopeAvailable(a.Management) && currentHouseScope(a.Management) {
		video = labVideo
	}
	p.videoOwner = labClient().client
	a.Viewer.Blocked = cameraBlocked
	tick := time.Now()
	poll := !tick.Before(p.videoNext)
	a.UpdateVideo(video, true, poll)
	if a.Viewer.Token != 0 {
		if poll {
			p.videoNext = tick.Add(videoInterval)
		}
		cadence.Store(int64(videoInterval))
	} else {
		p.videoNext = time.Time{}
	}
	p.model = a
	p.model.FPS = requested
	now := time.Now()
	if !clock.Get().Valid() {
		now = time.Time{}
	}
	minute, frame := publicationTime(a, now), a.Frame(now)

	native := int(width) == glass.W && int(height) == glass.H || int(width) == glass.H && int(height) == glass.W
	if p.view == nil || !samePresentation(p.last, a) || minute != p.minute || frame != p.frame || !gg.HasImage(baseKey) || p.orb != "" && (!native || !gg.HasImage(orbKey)) {
		started := time.Now()
		p.upload(a, now, native)
		p.elapsed = time.Since(started)
	} else {
		p.last.House.Catalog = a.House.Catalog
	}
	content := []gg.View{gg.Image(gg.ImageCfg{Src: p.src, Width: float32(width), Height: float32(height)})}
	if p.orb != "" {
		r := glass.AnimationBounds(a.Portrait)
		content = append(content, widgets.Placed(ui.Rect{X: r.Min.X, Y: r.Min.Y, W: orbW, H: orbH}, gg.Image(gg.ImageCfg{Src: p.orb, Width: orbW, Height: orbH})))
	}
	presentedLine := a.Line
	presentedScope := a.Management
	presentedHouse := a.House
	presentedVideo := a.Viewer
	cameraSerial := p.receiverSerial
	noticeFrame := p.noticeFrame
	page, nav, portrait, day := a.Page, a.Nav, a.Portrait, a.Day
	return gg.Column(gg.ContainerCfg{ID: "eve-glass", Sizing: gg.FillFill, Padding: gg.NoPadding,
		Content: content,
		OnClick: func(e gg.EventCtx) {
			if e.Event == nil || width <= 0 || height <= 0 {
				return
			}
			x, y := e.Event.MouseX-e.Layout.Shape.X, e.Event.MouseY-e.Layout.Shape.Y
			p.houseMu.Lock()
			staleHouse := (page == "house" || page == "litter") && (!houseTouchCurrent(presentedHouse, p.model.House, p.catalog.Load()) ||
				houseScopeAvailable(presentedScope) && !currentHouseScope(presentedScope))
			staleVideo := page == "cameras" && (cameraSerial != p.receiverSerial || !cameraTouchCurrent(presentedVideo, p.model.Viewer) ||
				p.videoInvalidated.Load() || presentedVideo.Source != nil && (privacy.Get().CameraCovered() || !currentHouseScope(presentedScope)))
			staleNotice := noticeFrame != p.noticeFrame || page == "Notifications" && p.model.Tools.Inbox != p.last.Tools.Inbox
			if (page == "intercom" || presentedLine.State != "" || p.model.Line.State != "") && (presentedLine != p.model.Line || presentedScope != p.model.Management) || staleNotice || staleHouse || staleVideo || p.reset.Load() || p.view == nil || generation != p.generation.Load() ||
				p.model.Page != page || p.model.Nav != nav || p.model.Portrait != portrait || p.model.Day != day {
				p.houseMu.Unlock()
				return
			}
			action := p.view.Tap(int(x*float32(p.view.Rect.Dx())/float32(width)), int(y*float32(p.view.Rect.Dy())/float32(height)))
			if page == "cameras" {
				p.receiverSerial++
				before := p.model.Viewer.Token
				if p.model.Apply(action) == "house-save" {
					p.model.SaveLayout(layoutSlot())
				}
				if p.model.Page != page || p.model.Nav != nav && nav.Depth != 0 || before != 0 && p.model.Viewer.Token == 0 {
					p.clearHouseholdPresentation()
				}
				p.houseMu.Unlock()
				e.Consume()
				e.Window.InvalidateLayout()
				return
			}
			p.houseMu.Unlock()
			if action == "Call settings" && p.model.Page == "intercom" {
				lock.Get().Gate().Open(func() {
					if shell.Get().Top() == p && p.model.Page == "intercom" && !p.reset.Load() {
						p.model.Apply(action)
						shell.Get().Redraw()
					}
				})
				e.Consume()
				return
			}
			p.receiverSerial++
			switch effect := p.model.Apply(action); effect {
			case "local-gate":
				p.localGate()
			case "local-metrics":
				p.model.Admin.Metrics = sampleMetrics(p.model.Admin.Metrics)
			case "house-save":
				p.model.SaveLayout(layoutSlot())
			case "house-refresh":
				p.lab.Refresh()
			case "protected-setting":
				p.protectedSetting()
			case "player/Mixer", "player/AirPlay", "player/Bluetooth", "player/Output", "player/DIAL", "player/Services":
				route := effect[len("player/"):]
				permit := p.receiverPermit(route, time.Now())
				lock.Get().Gate().Open(func() {
					if permit(time.Now(), shell.Get().Top() == p) {
						settings.OpenMedia(route)
					}
				})
			default:
				if !p.policy(effect) && !p.player.effect(effect, p.model.Media) && !p.dailyEffect(effect) {
					p.dispatch(effect)
				}
			case "Device settings":
				lock.Get().Gate().Open(settings.Open)
			case "Stop":
				voice.Get().CancelVoice()
			case "Talk":
				fresh := labClient().sample()
				if fresh.Known && !fresh.Muted && fresh.Voice && !voice.Get().Turn().Busy() {
					voice.Get().Start(0)
				}
			}
			e.Consume()
			e.Window.InvalidateLayout()
		}})
}

const (
	baseKey = "eve/glass"
	orbKey  = "eve/glass/voice"
	orbW    = 224
	orbH    = 224
)

// Outside home and household, only catalog availability affects navigation.
// Always process the full authoritative model before comparing pixels.
func samePresentation(a, b glass.Model) bool {
	_, applianceBefore := a.House.Catalog.LitterCount()
	_, applianceAfter := b.House.Catalog.LitterCount()
	if a.Page != "" && a.Page != "Conversation" && a.Page != "house" && a.Page != "litter" && a.House.Catalog != nil && b.House.Catalog != nil &&
		(a.Page != "Apps" || applianceBefore == applianceAfter) {
		a.House.Catalog = b.House.Catalog
	}
	if a.Page == b.Page && a.Day != nil && b.Day != nil && a.Day != b.Day && (a.Page == "Notifications" || a.IgnoreCountdown() && b.IgnoreCountdown()) {
		x, y := *a.Day, *b.Day
		for i := range x.Times {
			x.Times[i].Seconds = y.Times[i].Seconds
		}
		if x == y {
			a.Day = b.Day
		}
	}
	if a.Page == b.Page && a.Page != "media" {
		a.Media = visibleMedia(a)
		b.Media = visibleMedia(b)
	}
	if a.Page != "cameras" && b.Page != "cameras" {
		a.Viewer = glass.Viewer{Enabled: a.Viewer.Enabled, Source: visibleVideoSource(a)}
		b.Viewer = glass.Viewer{Enabled: b.Viewer.Enabled, Source: visibleVideoSource(b)}
	}
	return a == b
}

func visibleVideoSource(m glass.Model) house.Video {
	if m.Page == "diagnostics" && m.Viewer.Source != nil {
		return labVideo
	}
	return nil
}

func cameraTouchCurrent(shown, current glass.Viewer) bool {
	// A newly delivered frame does not change action geometry. All route,
	// grant, handle and state changes still fence obsolete callbacks.
	shown.Frame = current.Frame
	return shown == current && current.CatalogCurrent()
}

// Keep only fields consumed outside Music. Native dispatch uses the full model.
func visibleMedia(m glass.Model) glass.Playback {
	b := m.Media
	out := glass.Playback{Enabled: b.Enabled, Active: b.Active, Board: b.Board, Levels: b.Levels, Providers: b.Providers}
	if m.Page == "" || m.Page == "Conversation" {
		out.Title, out.Source = b.Title, b.Source
	}
	return out
}

func releaseGlass() { gg.DropImage(orbKey); gg.DropImage(baseKey) }

func publicationTime(m glass.Model, now time.Time) int64 {
	if m.Line.State != "" || m.Page == "intercom" && (m.Day == nil || !m.Day.AlarmRinging && !m.Day.TimerRinging) {
		return 0
	}
	if m.Line.State == "" && (m.Day == nil || !m.Day.AlarmRinging && !m.Day.TimerRinging) {
		if m.Page == "recipes" || m.Page == "litter" {
			return 0
		}
		if m.Page == "calendar" || m.Page == "Notifications" && m.Day != nil {
			return int64(now.Year()*1000 + now.YearDay())
		}
	}
	return now.Unix() / 60
}

// The registry owns each published byte slice indefinitely, including
// across DropImage. Never publish the mutable drawing surface itself.
func (p *glassPage) upload(a glass.Model, now time.Time, native bool) {
	if a.Page == "Notifications" || p.last.Page == "Notifications" {
		p.noticeFrame++
	}
	minute := publicationTime(a, now)
	partial := native && p.view != nil && a.FrameActive() && a == p.last && minute == p.minute && gg.HasImage(baseKey)
	if p.view == nil {
		p.view = new(glass.View)
	}
	level := 0.
	if a.FrameActive() {
		level = voice.OrbLevel(a.Generation, a.Status())
	} else {
		voice.OrbLevel(0, "")
	}
	p.view.DrawLevel(a, now, level)
	gg.DropImage(orbKey)
	p.orb = ""
	if partial && p.view.OrbOnly() {
		r := glass.AnimationBounds(a.Portrait)
		pixels := make([]byte, orbW*orbH*4)
		for y := range orbH {
			at := p.view.PixOffset(r.Min.X, r.Min.Y+y)
			copy(pixels[y*orbW*4:(y+1)*orbW*4], p.view.Pix[at:at+orbW*4])
		}
		p.orb = gg.UseImage(orbKey, orbW, orbH, pixels)
	} else {
		gg.DropImage(baseKey)
		p.src = gg.UseImage(baseKey, p.view.Rect.Dx(), p.view.Rect.Dy(), bytes.Clone(p.view.Pix))
	}
	p.last, p.minute, p.frame = a, minute, a.Frame(now)
}

// The caller holds houseMu. Registry removal leaves immutable copies already
// acquired by consumers under their existing ownership contract.
func (p *glassPage) clearHouseholdPresentation() {
	releaseGlass()
	if p.view != nil {
		clear(p.view.Pix)
		p.view = nil
	}
	p.last = glass.Model{}
	p.src, p.orb = "", ""
}

func (p *glassPage) withdrawVideo() {
	p.houseMu.Lock()
	defer p.houseMu.Unlock()
	p.withdrawVideoLocked()
}

func (p *glassPage) withdrawVideoLocked() {
	labVideo.Close(0)
	p.videoInvalidated.Store(true)
	if p.last.Page == "cameras" {
		p.generation.Add(1)
		p.clearHouseholdPresentation()
	}
}

func (p *glassPage) checkHouseholdScope(current terminal.Snapshot, owner *terminal.Client) {
	p.houseMu.Lock()
	defer p.houseMu.Unlock()
	if p.last.Page == "cameras" && p.last.Viewer.Source != nil &&
		(p.videoOwner != owner || !sameHouseScope(p.last.Management, current) || !p.last.Viewer.CatalogCurrent()) {
		p.withdrawVideoLocked()
	}
	if shown := p.last.House.Catalog; p.last.Page == "litter" && shown.LitterSynthetic() {
		projected := p.catalog.Load()
		if p.videoOwner != owner || !sameHouseScope(p.last.Management, current) ||
			projected == nil || projected.Epoch != shown.Epoch || projected.Status != shown.Status {
			p.generation.Add(1)
			if p.model.Page == "litter" {
				p.model.ObserveHouse(restrictedHouse, true)
				p.model.House.Restricted = true
			}
			p.clearHouseholdPresentation()
		}
	}
}

func (p *glassPage) suspendHouse() {
	p.houseMu.Lock()
	defer p.houseMu.Unlock()
	if p.unsubscribe != nil {
		p.unsubscribe()
		p.unsubscribe = nil
	}
	voice.OrbLevel(0, "")
	labVideo.Close(0)
	p.generation.Add(1)
	p.houseHidden.Store(true)
	p.catalog.Store(nil)
	if p.model.Page == "litter" {
		p.model.ObserveHouse(nil, true)
	}
	releaseGlass()
	if p.view != nil {
		clear(p.view.Pix)
	}
	p.view = nil
	p.last = glass.Model{}
	p.src, p.orb = "", ""
}

func (p *glassPage) localGate() {
	id := p.model.Admin.Serial
	lock.Get().Gate().Open(func() {
		if p.reset.Load() || shell.Get().Top() != p {
			return
		}
		current := labClient().sample()
		p.model.Management = current.Management
		p.model.ResolveTask(id, current.Line.State == "" && !p.reset.Load(), time.Now())
		p.model.OpenAbout(id, time.Now(), func() bool { return settings.OpenEditor("about", 0) })
		shell.Get().Redraw()
	})
}

// GUI-thread only. Bind a single PIN continuation to the initiating route.
func (p *glassPage) receiverPermit(route string, now time.Time) func(time.Time, bool) bool {
	p.receiverSerial++
	revision := p.model.Media.Revision
	id, nav, until := p.receiverSerial, p.model.Nav, now.Add(45*time.Second)
	return func(at time.Time, visible bool) bool {
		if id != p.receiverSerial {
			return false
		}
		p.receiverSerial++
		m := &p.model
		return visible && !p.reset.Load() && at.Before(until) && m.Page == "media" && m.Nav == nav && m.Line.State == "" && (m.Day == nil || !m.Day.AlarmRinging && !m.Day.TimerRinging) && revision == m.Media.Revision && m.Media.Allows(route)
	}
}
