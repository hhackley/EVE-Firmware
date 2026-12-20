//go:build linux && tsv01_pilot && payload && (eve_synthetic || eve_native) && !eve_glass_primary

package main

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"sync"
	"sync/atomic"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/ygelfand/LANovo/internal/glass"
)

const (
	pixelBytes = glass.W * glass.H * 4
	slots      = (24 << 20) / pixelBytes
)

var keys = [slots]string{"pilot-a", "pilot-b", "pilot-c", "pilot-d", "pilot-e", "pilot-f"}
var softCanvasImage = sync.OnceValue(func() string { return gg.UseImage("pilot-soft-canvas", 1, 1, []byte{250, 245, 238, 255}) })
var destinations = []string{"Home", "Apps", "Conversation", "Settings"}

type frameKey struct {
	model         glass.Model
	width, height int
	field         uint8
	minute        int64
	layeredMusic  bool
	musicHeading  string
	musicHero     glass.MusicItem
	clock         glass.Daily
	layeredTime   bool
}

func keyFor(m glass.Model, w, h int, t time.Time) frameKey {
	field, minute := m.PilotTime(t)
	if m.LayeredDevice(t) {
		m, field, minute = m.DeviceFrame(), 0, 0
	}
	// Generation fences events but is never painted. Launcher offset
	// matters only on Apps. Keep the actual model untouched for actions.
	m.Generation = 0
	// Back routing is read from the live model, never from the pixels.
	m.Tools.FromHome = false
	if m.Page != "Apps" {
		m.Launcher = 0
	}
	// These preferences affect the next Back action, not the pixels.
	m.SettingsReturn, m.OperationsReturn = "", ""
	// Neither of these routes reads the household or playback projection.
	// A fresh immutable catalog must not evict an unrelated page.
	if m.Page == "Conversation" || (m.Page == "Settings" && m.Prefs.Enabled) || m.Prefs.Native && (m.Page == "timers" || m.Page == "alarms" || m.Page == "weather" || m.Page == "clock") {
		m.House = glass.Household{}
		m.Media = glass.Playback{}
	}
	if (m.KitchenCommunication() || m.KitchenSecondary()) && m.Bulletins.Health == "" {
		minute = 0
	}
	apps := m.HouseApps
	layeredMusic, musicHeading := m.LayeredMusic(), ""
	var musicHero glass.MusicItem
	if layeredMusic {
		m.Nav.Offset, m.Nav.MusicRemainder = 0, 0
		musicHeading = apps.MusicList.Heading
		if m.HouseAppRoute() == "" {
			musicHero = apps.MusicList.MusicItems[0]
		}
		m.HouseApps.MusicList = nil
		if m.Bulletins.Health == "" {
			minute = 0
		}
	}
	switch m.Page {
	case "calendar", "calendar-view", "reminders", "memory", "media", "intercom", "recipes", "browser", "litter":
		if m.Prefs.Native && !m.Line.Enabled && !m.Media.Enabled {
			switch m.Page {
			case "litter":
				m.HouseApps = glass.HouseApps{Art: apps.Art, Photo: apps.Photo, Status: apps.Status}
			case "calendar", "calendar-view":
				if m.KitchenCalendar() {
					m.HouseApps = glass.HouseApps{Agenda: apps.Agenda, CalendarDay: apps.CalendarDay, AgendaSelection: apps.AgendaSelection, Status: apps.Status}
				} else {
					m.HouseApps = glass.HouseApps{Lists: apps.Lists, Detail: apps.Detail, Status: apps.Status, Draft: apps.Draft, Busy: apps.Busy, Shift: apps.Shift}
				}
			case "memory":
				m.HouseApps = glass.HouseApps{Reply: apps.Reply, Draft: apps.Draft, Shift: apps.Shift, Status: apps.Status, Busy: apps.Busy, MemoryQuery: apps.MemoryQuery}
			case "reminders":
				m.HouseApps = glass.HouseApps{Lists: apps.Lists, Detail: apps.Detail, Draft: apps.Draft, Shift: apps.Shift, Status: apps.Status, Busy: apps.Busy}
			case "media":
				out := m.MusicOutput()
				if (m.HouseAppRoute() == "Music playing" || !out.MusicAssistant && out.ID != "" && m.HouseAppRoute() == "") && out.State == "playing" && out.Duration > 0 {
					minute = t.Unix()
				}
			case "intercom":
				m.HouseApps = glass.HouseApps{Reply: apps.Reply, Draft: apps.Draft, Shift: apps.Shift, Status: apps.Status, Busy: apps.Busy}
			case "recipes", "browser":
				m.HouseApps = glass.HouseApps{Status: apps.Status, Busy: apps.Busy}
				if m.Nav.Depth == 0 {
					m.HouseApps.Inbox, m.HouseApps.Preview = apps.Inbox, apps.Preview
				} else {
					m.HouseApps.Detail, m.HouseApps.Art = apps.Detail, apps.Art
					m.HouseApps.Scale, m.HouseApps.StepPage = apps.Scale, apps.StepPage
				}
				minute = 0
			}
			if m.Page != "litter" {
				m.House = glass.Household{}
				// The agenda consumes the zone and clock format. The other
				// household apps only need a stable non-ringing daily model.
				if m.Day != nil && !m.Day.AlarmRinging && !m.Day.TimerRinging && m.Bulletins.Health == "" &&
					m.Page != "calendar" && m.Page != "calendar-view" && !m.KitchenReminders() && !m.KitchenMemory() {
					m.Day = nil
				}
			}
		}
	default:
		m.HouseApps = glass.HouseApps{}
	}
	var clock glass.Daily
	layeredTime := m.LayeredTime(t)
	if layeredTime {
		clock = *m.Day
		clock.Weather = glass.Conditions{}
		for i := range clock.Times {
			clock.Times[i].Seconds = min(1, clock.Times[i].Seconds)
		}
		m.Day = nil
		m.Tools.Timer.Seconds = 0
		minute = 0
		if m.Page == "clock" && m.Nav.Depth == 0 {
			minute = int64(t.Year()*1000 + t.YearDay())
		}
	}
	return frameKey{m, w, h, field, minute, layeredMusic, musicHeading, musicHero, clock, layeredTime}
}

func (k *frameKey) route() string {
	if k.model.Page == "" {
		return "Home"
	}
	return k.model.Page
}
func (k *frameKey) priority() bool {
	switch k.model.Page {
	case "", "Conversation":
		return true
	case "Apps":
		return k.model.Launcher == 0
	case "Settings":
		return k.model.Nav.Depth == 0 && k.model.UI == (glass.SettingsUI{})
	}
	return false
}

type screen struct {
	frameKey
	view     *glass.View
	used, id uint64
	src      string
}
type request struct {
	frameKey
	id     uint64
	idle   bool
	cancel atomic.Bool
}

func (p *page) find(k *frameKey) *screen {
	for _, f := range p.frames {
		if f != nil && f.frameKey == *k {
			return f
		}
	}
	return nil
}
func (p *page) drop(i int, reason string) {
	if f := p.frames[i]; f != nil {
		if profile {
			log.Printf("evict route=%q key=%d slot=%s reason=%s", f.route(), f.id, keys[i], reason)
		}
		gg.DropImage(keys[i])
		p.frames[i] = nil
		p.warmed.Store(false)
	}
}
func (p *page) close() {
	p.model.StopVideo()
	p.returning.Store(true)
	p.cancelFade()
	p.resetScroll()
	p.viewport.setSource(nil)
	p.cancelWork("drawer")
	p.stopOrb()
	for i := range p.frames {
		p.drop(i, "drawer")
	}
	p.current = nil
}
func (p *page) cancelWork(reason string) {
	if j := p.job; j != nil && !j.cancel.Swap(true) && profile {
		log.Printf("cancel route=%q key=%d reason=%s", j.route(), j.id, reason)
	}
}
func (p *page) count() int {
	n := 0
	for _, f := range p.frames {
		if f != nil {
			n++
		}
	}
	return n
}
func (p *page) victim() int {
	i := -1
	for n, f := range p.frames {
		if f == nil || f == p.current || f == p.outgoing {
			continue
		}
		if i < 0 || (!f.priority() && p.frames[i].priority()) || (f.priority() == p.frames[i].priority() && f.used < p.frames[i].used) {
			i = n
		}
	}
	return i
}
func (p *page) pressure(low bool) {
	if p.low != low {
		if profile {
			log.Printf("memory pressure=%t", low)
		}
		p.warmed.Store(false)
	}
	p.low = low
	if low {
		if p.job != nil && p.job.idle {
			p.cancelWork("pressure")
		}
		for p.count() > 3 {
			p.drop(p.victim(), "pressure")
		}
	}
}
func memoryLow(prev bool) bool {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return prev
	}
	for line := range bytes.Lines(data) {
		var kb int
		if bytes.HasPrefix(line, []byte("MemAvailable:")) {
			if _, err := fmt.Sscanf(string(line), "MemAvailable: %d kB", &kb); err == nil {
				return kb < 96*1024 || prev && kb < 128*1024
			}
		}
	}
	return prev
}
func (p *page) store(j *request, v *glass.View) *screen {
	// Retire older variants of the same hot root first, including an
	// expired clock. Never replace the active or fading hit map in place.
	for i, f := range p.frames {
		if f != nil && f != p.current && f != p.outgoing && f.priority() && j.priority() && f.route() == j.route() {
			p.drop(i, "superseded")
		}
	}
	if p.count() == slots || p.low && p.count() >= 3 {
		p.drop(p.victim(), "budget")
	}
	for i, f := range p.frames {
		if f != nil {
			continue
		}
		p.sequence++
		var src string
		if v.Soft {
			src = softCanvasImage()
		} else {
			src = gg.UseImage(keys[i], v.Rect.Dx(), v.Rect.Dy(), v.Pix)
		}
		s := &screen{j.frameKey, v, p.sequence, j.id, src}
		p.frames[i] = s
		if profile {
			log.Printf("cache route=%q key=%d slot=%s pixels_bytes=%d texture_ceiling_bytes=%d pressure=%t", s.route(), j.id, keys[i], p.count()*pixelBytes, slots*pixelBytes, p.low)
		}
		return s
	}
	panic("no free pilot slot")
}
func (p *page) reason(k *frameKey) (string, *glass.View) {
	for _, f := range p.frames {
		if f == nil || f.route() != k.route() {
			continue
		}
		switch {
		case f.width != k.width || f.height != k.height:
			return "orientation", nil
		case f.field != k.field:
			return "field", nil
		case f.model.Nav != k.model.Nav || f.model.Launcher != k.model.Launcher:
			return "navigation", nil
		case f.model.House.Catalog != k.model.House.Catalog:
			return "catalog", nil
		case f.model.Muted != k.model.Muted || f.model.Known != k.model.Known || f.model.Phase != k.model.Phase:
			return "status", nil
		case f.model.Reduced != k.model.Reduced || f.model.FPS != k.model.FPS:
			return "motion", nil
		case f.model != k.model:
			return "model", nil
		case k.field != 0 && k.model.Page != "Apps":
			return "clock", f.view
		default:
			return "minute", nil
		}
	}
	return "absent", nil
}

// All ownership changes happen on the window thread. At most one job is
// outstanding, including completed results waiting in QueueCommand.
func (p *page) prepare(w *gg.Window, k frameKey, now time.Time, idle bool) {
	if p.job != nil || p.returning.Load() {
		return
	}
	reason, base := p.reason(&k)
	p.serial++
	origin := keyFor(p.model, k.width, k.height, now)
	j := &request{frameKey: k, id: p.serial, idle: idle}
	p.job = j
	drawModel := k.model
	if k.layeredTime {
		drawModel.Day = &k.clock
	}
	if k.layeredMusic {
		drawModel.HouseApps.MusicList = p.model.HouseApps.MusicList
	}
	if profile {
		log.Printf("miss route=%q key=%d size=%dx%d field=%d minute=%d idle=%t invalidation=%s", k.route(), j.id, k.width, k.height, k.field, k.minute, idle, reason)
	}
	go func() {
		start := time.Now()
		var times map[string]time.Duration
		if profile {
			times = make(map[string]time.Duration)
		}
		if scrollCapture != nil {
			scrollCapture.fullPrepares.Add(1)
		}
		v := glass.PilotDrawLayered(drawModel, now, base, &j.cancel, times)
		if profile {
			log.Printf("prepare route=%q key=%d idle=%t ready_us=%d background_us=%d gradient_us=%d wallpaper_us=%d orb_us=%d veil_shadow_us=%d box_shadow_us=%d text_us=%d cancelled=%t", k.route(), j.id, idle, time.Since(start).Microseconds(), times["Background"].Microseconds(), times["Gradient"].Microseconds(), times["Wallpaper"].Microseconds(), times["Orb"].Microseconds(), times["Veil"].Microseconds(), times["Box"].Microseconds(), times["Text"].Microseconds(), v == nil)
		}
		w.QueueCommand(func(w *gg.Window) {
			if p.job != j || p.returning.Load() {
				return
			}
			p.job = nil
			width, height := w.WindowSize()
			t := p.wall()
			want := keyFor(p.model, width, height, t)
			if v != nil && !j.cancel.Load() && (want == k || idle && !p.low && want == origin && keyFor(drawModel, width, height, t) == k) {
				f := p.store(j, v)
				if want == k {
					p.fresh = f.id
				}
			}
			if profile && v != nil && !j.cancel.Load() && p.find(&k) == nil {
				log.Printf("discard route=%q key=%d reason=stale", k.route(), j.id)
			}
			if p.current == nil || p.current.frameKey != want {
				w.InvalidateLayout()
			}
		})
	}()
}

func (p *page) warm(w *gg.Window, t time.Time) {
	if p.model.Phase != "" || p.model.Viewer.Token != 0 {
		return
	}
	if p.low || (p.current != nil && !p.current.priority()) {
		p.warmed.Store(true)
		return
	}
	if (cpuOrb && p.orbTimer != nil) || p.job != nil || p.current == nil || p.outgoing != nil || p.holding || p.pending.Load() || t.Sub(p.lastInput) < 500*time.Millisecond {
		return
	}
	width, height := w.WindowSize()
	if keyFor(p.model, width, height, t) != p.current.frameKey {
		return
	}
	// Use the two spare slots only when free. Never cycle speculative
	// entries through the LRU or evict a page the user has visited.
	routes := destinations[:len(destinations):len(destinations)]
	if p.count() < slots && (p.model.Page == "" || p.model.Page == "Apps") {
		routes = append(routes, "weather", "timers")
	}
	for _, route := range routes {
		m := p.model
		if m.Page == "Settings" {
			m.Apply("Home")
		}
		if m.Apply(route) != "" {
			continue
		}
		k := keyFor(m, width, height, t)
		if k.route() == route && p.find(&k) == nil {
			p.prepare(w, k, t, true)
			return
		}
	}
	p.warmed.Store(true)
}

func (p *page) resolve(w *gg.Window, width, height int, now time.Time) (*screen, bool) {
	k := keyFor(p.model, width, height, now)
	if shown := p.current; shown != nil && shown.model.Viewer.Token != 0 &&
		(shown.model.Viewer.Source != p.model.Viewer.Source || shown.model.Viewer.Token != p.model.Viewer.Token ||
			shown.model.Viewer.State == "Viewing" && p.model.Viewer.State != "Viewing") {
		p.cancelFade()
		p.current = nil
		for i, f := range p.frames {
			if f == shown {
				p.drop(i, "camera session changed")
				break
			}
		}
	}
	if p.current != nil && (p.current.width != width || p.current.height != height) {
		p.cancelFade()
		p.resetScroll()
		p.model.ScrollMusic(0)
		p.holding = false
		p.flash = false
		p.action = ""
		p.current = nil
		for i := range p.frames {
			p.drop(i, "orientation")
		}
	}
	f := p.find(&k)
	if j := p.job; j != nil && j.frameKey != k && (!j.idle || f == nil || p.holding) {
		p.cancelWork("superseded")
	}
	if (p.holding && !p.scrollGesture.dragging || p.flash) && p.current != nil {
		return p.current, true
	}
	if f == nil {
		p.prepare(w, k, now, false)
		return p.current, false
	}
	p.sequence++
	f.used = p.sequence
	hit := f.id != p.fresh
	p.fresh = 0
	return f, hit
}

// Start a cold primary destination only after the pressed quad was
// acknowledged. Never dispatch an action from the preview model.
func (p *page) preparePressed() {
	if p.model.Viewer.Token != 0 || p.low || p.job != nil || !p.navReady || p.current == nil {
		return
	}
	switch p.action {
	case "Home", "Apps", "Conversation", "Settings", "weather", "house", "timers", "alarms", "show/timers", "show/alarms":
	case "Music playing", "Music search", "Destinations":
		if !p.current.model.KitchenMusic() {
			return
		}
	default:
		return
	}
	m := p.model
	if m.Apply(p.action) != "" {
		return
	}
	now := p.wall()
	k := keyFor(m, p.current.width, p.current.height, now)
	if p.find(&k) == nil {
		p.prepare(p.window, k, now, true)
	}
}
