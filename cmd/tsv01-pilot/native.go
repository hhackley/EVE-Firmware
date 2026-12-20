//go:build linux && tsv01_pilot && payload && eve_native && !eve_glass_primary

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/ygelfand/LANovo/internal/config"
	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/hardware/buttons"
	"github.com/ygelfand/LANovo/internal/hardware/display"
	"github.com/ygelfand/LANovo/internal/hardware/speaker"
	"github.com/ygelfand/LANovo/internal/house"
	"github.com/ygelfand/LANovo/internal/kitchen"
	"github.com/ygelfand/LANovo/internal/terminal"
	"github.com/ygelfand/libcountertop/pkg/input/touch"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

var version = "development"

func init() { panel = &nativePanel{} }

type nativePanel struct {
	apps      kitchenApps
	music     kitchenMusic
	layout    glass.Layout
	announced map[string]time.Time
	commands  chan localCommand
	clocks    []countdown
	clockFile string
	saving    bool
	active    *page
	post      func(func(*glass.Model))
	saved     atomic.Pointer[string]
	seen      []string
	hotword   wakeState
	chat      conversation
	home      household
	radar     radarPlayer
	path      string
	locked    bool
	camera    atomic.Uint32
	slider    atomic.Pointer[micSwitch]

	state                        atomic.Pointer[kitchen.State]
	settings                     kitchen.Settings
	sound, ready, asleep, motion atomic.Bool
	skip                         map[int]bool // touch reader only
	lastPulse                    time.Time
	level                        int
	failed                       bool
	zone                         string
	location                     *time.Location
}

type micSwitch struct{ muted, known bool }

// Watch both edges. The native watcher reports false for read errors too,
// so confirm the GPIO before treating a release as permission. Reconcile
// at startup and after missed events, even if the volume keys fail to open.
func (n *nativePanel) watchMic(ctx context.Context, keys *buttons.Controller, read func() (bool, bool), ticks <-chan time.Time) {
	changed := make(chan struct{}, 1)
	off := keys.Events.Listen(func(e buttons.Event) {
		if e.Button == buttons.MicMute {
			select {
			case changed <- struct{}{}:
			default:
			}
		}
	})
	defer off()
	for {
		muted, known := read()
		n.slider.Store(&micSwitch{muted, known})
		select {
		case <-ctx.Done():
			return
		case <-changed:
		case <-ticks:
		}
	}
}

func (n *nativePanel) screenAsleep() bool { return n.asleep.Load() }
func (n *nativePanel) submitted()         { n.ready.Store(true) }
func (n *nativePanel) start(ctx context.Context, w *gg.Window) {
	n.commands = make(chan localCommand, 1)
	n.post = func(fn func(*glass.Model)) {
		w.QueueCommand(func(w *gg.Window) {
			if n.active != nil {
				fn(&n.active.model)
				n.refresh(n.active, time.Now())
				w.InvalidateLayout()
			}
		})
	}
	n.chat.changed = func() {
		w.QueueCommand(func(w *gg.Window) {
			if n.active != nil && n.refresh(n.active, time.Now()) {
				w.InvalidateLayout()
			}
		})
	}
	n.apps.changed = n.chat.changed
	n.apps.nativeMusic = &n.music
	kitchen.Read(playerPath, &n.apps.player)
	kitchen.Read(layoutPath, &n.layout)
	n.clockFile = kitchen.Root + "/clock.json"
	n.restore()
	n.home.start(ctx, n)
	n.path = kitchen.SettingsPath
	n.settings = kitchen.Load()
	if client, err := terminal.OpenHousehold(kitchen.Root, "0.0.13"); err == nil {
		n.apps.client = client
	}
	n.chat.permission.Store(n.settings.AllowMic)
	n.locked = config.LoadError() != nil || config.Get().Lock.PIN != ""
	n.skip = make(map[int]bool)
	go func() {
		dec := json.NewDecoder(os.Stdin)
		for {
			var s kitchen.State
			if dec.Decode(&s) != nil {
				if ctx.Err() == nil {
					os.Exit(1)
				}
				return
			}
			n.state.Store(&s)
		}
	}()
	go func() {
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		n.watchMic(ctx, buttons.Get(), buttons.ReadMicMute, tick.C)
	}()
	volume := n.settings.Volume
	musicCore := n.apps.client
	go func() {
		sp := speaker.Get()
		if sp.Start(ctx) != nil {
			return
		}
		defer sp.Close()
		if !(speaker.Amplifier{}).Startup().Done {
			return
		}
		sp.SetLevel(schema.StreamMain, volume)
		sp.SetLevel(schema.StreamMedia, 100)
		sp.SetLevel(schema.StreamVoice, 100)
		sp.SetLevel(schema.StreamFeedback, 100)
		n.sound.Store(true)
		defer n.sound.Store(false)
		musicCtx, cancelMusic := context.WithCancel(ctx)
		musicDone := make(chan struct{})
		go func() {
			defer close(musicDone)
			n.music.run(musicCtx, sp, musicCore)
		}()
		_ = sp.Run(ctx)
		cancelMusic()
		<-musicDone
	}()
	go func() {
		keys := buttons.Get()
		if keys.Start(ctx) != nil {
			return
		}
		defer keys.Close()
		setCover := func(covered bool) {
			state := glass.CameraUncovered
			if covered {
				state = glass.CameraCovered
			}
			n.camera.Store(uint32(state))
		}
		if covered, known := keys.State(buttons.CameraCover); known {
			setCover(covered)
		}
		defer n.camera.Store(uint32(glass.CameraUnknown))
		off := keys.Events.Listen(func(e buttons.Event) {
			if e.Button == buttons.CameraCover {
				setCover(e.Pressed)
				return
			}
			if !e.Pressed || (e.Button != buttons.VolumeUp && e.Button != buttons.VolumeDown) {
				return
			}
			w.QueueCommand(func(*gg.Window) {
				if !n.sound.Load() {
					return
				}
				step := 5
				if e.Button == buttons.VolumeDown {
					step = -5
				}
				next := n.settings
				next.Volume = max(0, min(100, next.Volume+step))
				if n.save(next) {
					n.tone()
				}
			})
		})
		defer off()
		_ = keys.Run(ctx)
	}()
}

func (n *nativePanel) tone() { n.chime("") }
func (n *nativePanel) chime(volume string) {
	if !n.sound.Load() {
		return
	}
	amp := 4200.
	if volume == "static" {
		amp = 7600
	}
	const count = speaker.Rate / 7
	samples := make([]int16, count*2)
	for i := range count {
		x := float64(i) * math.Pi
		sample := int16(amp * math.Sin(880*x/speaker.Rate) * math.Sin(x/count))
		samples[i*2], samples[i*2+1] = sample, sample
	}
	sp := speaker.Get()
	release := speaker.Sound().Backgrounds().Duck()
	sp.Overlay(schema.StreamFeedback, samples)
	time.AfterFunc(220*time.Millisecond+max(0, sp.Delay()), release)
}

func (n *nativePanel) save(next kitchen.Settings) bool {
	if n.locked || kitchen.Save(n.path, next) != nil {
		return false
	}
	if next.Volume != n.settings.Volume && n.sound.Load() {
		speaker.Get().SetLevel(schema.StreamMain, next.Volume)
	}
	if !next.AllowMic || !next.WakeEnabled || next.WakeSensitivity != n.settings.WakeSensitivity {
		n.hotword.stop()
		n.hotword.next = time.Time{}
		n.hotword.fail = false
	}
	n.settings = next
	n.chat.permission.Store(next.AllowMic)
	if !next.AllowMic {
		n.chat.stop()
	}
	return true
}

func (n *nativePanel) apply(p *page, action string) {
	m := &p.model
	if action == "Ring voice" && m.Day != nil && (m.Day.TimerRinging || m.Day.AlarmRinging) && m.Voice && !m.Muted {
		n.talk()
		return
	}
	before, route, player := m.Page, m.HouseAppRoute(), m.HouseApps.Player
	wasCalendar := m.KitchenCalendar()
	effect := m.Apply(action)
	if player != m.HouseApps.Player {
		n.apps.artKey = ""
		n.apps.persistPlayer(m.HouseApps.Player)
		n.apps.lastMedia = time.Time{}
		if n.apps.pending != nil && !n.apps.mutating {
			n.apps.cancel()
			n.apps.pending = nil
		}
	}
	if before != m.Page {
		n.apps.open(n.home.ctx, m)
	} else if (action == "Back" || before == "media") && route != m.HouseAppRoute() && n.apps.pending != nil && !n.apps.mutating &&
		!(wasCalendar && m.KitchenCalendar()) {
		n.apps.cancel()
		n.apps.pending = nil
		m.HouseApps.Busy = false
	}
	if strings.HasPrefix(effect, "app/") {
		n.apps.request(n.home.ctx, m, effect)
		return
	}
	if effect == "" && (m.Page == "timers" || m.Page == "clock" || m.Page == "weather" || m.Page == "alarms") {
		n.refresh(p, time.Now())
	}
	if m.House.Result == house.Pending && n.home.result == nil {
		m.Advance(&n.home)
	}
	if m.Page != "" && m.Page != "Conversation" && m.Page != "cameras" && !m.CookingRecipe() {
		n.chat.stop()
	}
	switch effect {
	case "left", "right", "up", "down", "preset", "refresh-camera", "last-event":
		h, v := &n.home, &m.Viewer
		if h.video == nil || v.Source != h.video || !v.CatalogCurrent() || v.Token == 0 || !v.List.Get(v.Selected).CanView() {
			return
		}
		if effect == "refresh-camera" || effect == "last-event" {
			action := "capture"
			if effect == "last-event" {
				action = "last-event"
			}
			h.video.request(v.Token, action)
			v.Feedback = "Refreshing..."
			return
		}
		if h.ctx == nil || h.result != nil {
			v.Feedback = "Command pending"
			return
		}
		row := h.video.rows[v.Selected-1]
		h.cameraSource, h.cameraToken = h.video, v.Token
		h.send(house.Request{ID: row.ID, Revision: row.Revision, Value: v.Preset}, effect)
		v.Feedback = "Requesting..."
		return
	case "Save alarm", "Delete alarm", "Toggle alarm", "Snooze", "Dismiss alarm", "Start timer", "Pause", "Resume", "Cancel timer", "Stop timers":
		n.timerAction(m, effect)
		n.refresh(p, time.Now())
		return
	case "Time format":
		next := n.settings
		next.Hours24 = !next.Hours24
		if !n.save(next) {
			m.Tools.Hint = "Could not save time format"
		}
		n.refresh(p, time.Now())
		return
	case "Recipe timer":
		before := slices.Clone(n.clocks)
		if n.saving || !n.addTimer(time.Now(), 300, "Cooking") {
			m.HouseApps.Status = "Timer unavailable"
		} else if !n.commitClock(before, nil, nil) {
			n.clocks = before
			m.HouseApps.Status = "Could not save the timer"
		} else if n.saving {
			m.HouseApps.Status = "Saving 5 minute timer..."
		} else {
			m.HouseApps.Status = "5 minute timer started"
		}
		return
	case "Talk":
		n.talk()
		return
	case "Stop":
		n.chat.stop()
		return
	case "Retry radar":
		n.radar = radarPlayer{}
		n.refresh(p, time.Now())
		return
	case "house-refresh", "Refresh weather":
		if effect == "Refresh weather" {
			m.Tools.Hint = "Refreshing..."
			n.radar = radarPlayer{}
		}
		select {
		case n.home.refresh <- struct{}{}:
		default:
		}
		return
	case "start", "stop", "setting":
		if n.home.result == nil && n.home.ctx != nil {
			n.home.send(house.Request{ID: m.House.CycleID, Revision: m.House.CycleRevision, Value: m.House.Choice}, effect)
		} else {
			m.House.Message = "Unavailable"
		}
		return
	case "house-save":
		next := m.House.Layout
		next.Version = 1
		if kitchen.Save(layoutPath, next) == nil {
			n.layout = next
			m.House.Message = "Saved locally"
		} else {
			m.House.Layout = n.layout
			m.House.Message = "Could not save shortcuts"
		}
		return
	}
	next := n.settings
	switch effect {
	case "protected-setting":
		if m.Prefs.Locked {
			m.FinishSetting("Unavailable")
			return
		}
		o, ok := m.AuthorizedSetting()
		if !ok {
			return
		}
		value := m.UI.Draft
		switch o.Key {
		case "wakeEnabled":
			next.WakeEnabled = value == 1
		case "wakeSensitivity":
			next.WakeSensitivity = value
		case "brightness":
			next.Brightness = value
		case "volume":
			next.Volume = value
		case "tone":
			n.tone()
			m.FinishSetting("")
			return
		case "after":
			next.Timeout = o.Display(value)
		case "motion":
			next.Reduced = value == 1
		case "hours":
			next.Hours24 = value == 1
		case "allow":
			next.AllowMic = value == 1
		default:
			m.FinishSetting("Unavailable")
			return
		}
	case "":
		if m.FPS == next.FPS {
			return
		}
		next.FPS = m.FPS
	default:
		m.Tools.Hint = "Unavailable"
		return
	}
	if !n.save(next) {
		m.FPS = n.settings.FPS
		m.FinishSetting("Could not save")
	} else {
		m.FinishSetting("Saved")
	}
	n.refresh(p, time.Now())
	if n.failed {
		m.FinishSetting("Backlight unavailable")
	}
}

func (n *nativePanel) wake(c touch.Contact) bool {
	if c.Phase == touch.Down && n.asleep.Load() {
		n.skip[c.ID] = true
	}
	if !n.skip[c.ID] {
		return false
	}
	if c.Phase == touch.Up {
		delete(n.skip, c.ID)
	}
	// The window loop acknowledges wake before accepting another gesture.
	n.asleep.Store(false)
	return true
}

func idleDuration(timeout string, seconds int) time.Duration {
	if timeout == "never" {
		return 0
	}
	if d, e := time.ParseDuration(timeout); e == nil && d >= 30*time.Second {
		return d
	}
	if seconds < 15 {
		seconds = 300
	}
	return time.Duration(seconds) * time.Second
}
func (n *nativePanel) refresh(p *page, now time.Time) bool {
	if n.ready.Load() && now.Sub(n.lastPulse) >= 5*time.Second {
		fmt.Println("ready")
		n.lastPulse = now
	}
	s := kitchen.State{Core: terminal.Offline, Blocked: true}
	if current := n.state.Load(); current != nil {
		s = *current
	}
	pref := n.settings
	m := &p.model
	n.active = p
	old := *m
	if n.location == nil || n.zone != s.Zone {
		n.zone = s.Zone
		loc, e := time.LoadLocation(s.Zone)
		if e != nil {
			loc = time.UTC
		}
		n.location = loc
	}
	p.wall = func() time.Time { return time.Now().In(n.location) }
	m.Management = glass.ManagementPresentation(terminal.Snapshot{State: s.Core, Config: terminal.Config{Zone: s.Zone, Locale: s.Locale, Indicator: s.Indicator}})
	m.Hardware.Camera = glass.CameraCover(n.camera.Load())
	m.Hardware.WiFi = glass.WiFiUnavailable
	if s.Associated {
		m.Hardware.WiFi = glass.WiFiConnected
	} else if s.Radio {
		m.Hardware.WiFi = glass.WiFiDisconnected
	}
	slider := n.slider.Load()
	switchKnown := slider != nil && slider.known
	switchMuted := switchKnown && slider.muted
	// The installed supervisor also checks the PCM input and slider. A
	// release never overrides its block or the saved software restriction.
	known := s.Known && switchKnown
	m.Connect(n.sound.Load() && s.Core == terminal.Connected && n.home.view.Status == "Connected", !known || switchMuted || s.Blocked || !pref.AllowMic, known)
	voiceAllowed := m.Voice && !m.Muted
	if n.home.ctx != nil && n.wakeTick(now, m.Day == nil || !m.Day.TimerRinging && !m.Day.AlarmRinging, voiceAllowed) {
		if m.Page != "" && m.Page != "Conversation" && m.Page != "cameras" && !m.CookingRecipe() {
			m.OpenHouseApp("Conversation")
			n.apps.open(n.home.ctx, m)
		}
	}
	if voiceAllowed {
		m.Phase = n.chat.status()
		if n.chat.running.Load() {
			p.lastInput = now
		}
	} else {
		n.chat.stop()
	}
	m.Admin.Enabled = true

	m.FPS, m.Reduced = pref.FPS, pref.Reduced
	m.Firmware = "0.0.13 / " + version
	light := pref.Brightness
	if light == 0 {
		light = s.Brightness
	}
	if light == 0 {
		light = 65
	}
	light = max(10, min(100, light))
	waking := n.level == 0 && !n.asleep.Load()
	if p.lastInput.IsZero() || waking {
		p.lastInput = now
	}
	idle := idleDuration(pref.Timeout, s.Idle)
	if !p.holding && idle > 0 && now.Sub(p.lastInput) >= idle {
		n.asleep.Store(true)
	}
	target := light
	if n.asleep.Load() {
		target = 0
	}
	if target != n.level {
		n.failed = display.Get().Brightness(target) != nil
		if n.failed {
			n.asleep.Store(false)
		} else {
			n.level = target
		}
	}
	timeout := pref.Timeout
	if timeout == "" {
		timeout = "Core"
	}
	m.Prefs = glass.Preferences{
		Wake:        n.hotword.label(pref.WakeEnabled, m.Voice && m.Known, m.Muted || n.chat.running.Load()),
		WakeEnabled: pref.WakeEnabled, WakeSensitivity: pref.WakeSensitivity,
		Native: true, Locked: n.locked, Enabled: true, Model: "Penghu",
		Board: !n.failed, Motion: n.motion.Load(), Brightness: light, Timeout: timeout,
		Hours24: pref.Hours24, Wireless: s.Associated, Speaker: n.sound.Load(),
		Volume: pref.Volume, AllowMic: pref.AllowMic,
		SwitchKnown: switchKnown, SwitchMuted: switchMuted,
	}
	if t := n.chat.timing.Load(); t != nil {
		m.Prefs.VoiceTiming, m.Prefs.VoiceStart, m.Prefs.VoiceBuffer = t.turn, t.startup, t.buffer
	}
	hadCatalog := m.House.Catalog != nil && m.House.Catalog.Status == "Connected"
	n.home.update(m, now.In(n.location), s.Core == terminal.Connected, !n.asleep.Load())
	m.Prefs.HA = n.home.view.Status == "Connected"
	if !hadCatalog && m.House.Catalog != nil && m.House.Catalog.Status == "Connected" && n.layout.Version == 1 {
		m.House.Layout = n.layout
	}
	n.apps.update(n.home.ctx, m, now, s.Core == terminal.Connected)
	day := glass.Daily{ClockValid: s.Clock && s.Zone != "", Zone: s.Zone, Hours24: pref.Hours24, Weather: glass.Conditions{State: "Disconnected"}}
	if n.home.view.Status == "Connected" {
		day.Weather = n.home.view.Weather
	}
	if m.RadarVisible() && n.home.ctx != nil && n.home.view.Status == "Connected" && !n.asleep.Load() {
		n.radar.update(n.home.ctx, now.In(n.location), &day.Weather, m.Nav.Selected == "paused")
	} else {
		n.radar = radarPlayer{}
	}
	n.tickClocks(now, &day, m)
	if id := n.home.view.Notice; id != "" && n.home.ctx != nil && m.Voice && !m.Muted && !day.TimerRinging && !day.AlarmRinging && (m.Page == "" || m.Page == "Conversation") && !n.chat.running.Load() && now.After(n.announced[id]) {
		if n.announced == nil {
			n.announced = make(map[string]time.Time)
		}
		for k, until := range n.announced {
			if now.After(until) {
				delete(n.announced, k)
			}
		}
		n.announced[id] = now.Add(24 * time.Hour)
		n.asleep.Store(false)
		n.beginVoice(id)
	}
	if m.Day != nil && (day.TimerRinging || day.AlarmRinging || m.IgnoreCountdown() || m.Page != "" && m.Page != "clock" && m.Page != "timers") {
		// Don't churn unrelated frame keys for hidden countdown digits.
		for i := range day.Count {
			if day.Times[i].ID == m.Day.Times[i].ID && day.Times[i].Paused == m.Day.Times[i].Paused {
				day.Times[i].Seconds = m.Day.Times[i].Seconds
			}
		}
	}
	if m.Day != nil && !m.Day.TimerRinging && !m.Day.AlarmRinging && (day.TimerRinging || day.AlarmRinging) {
		p.lastInput = now
	}
	if m.Day == nil || *m.Day != day {
		m.ObserveDay(&day, now)
	}
	progress := m.Page == "media" && m.HouseAppRoute() == "Music playing" && m.MusicOutput().State == "playing" && p.current != nil && p.current.minute != now.Unix()
	return waking || progress || old != *m
}
func (n *nativePanel) sensor(on bool) { n.motion.Store(on) }

const layoutPath = kitchen.Root + "/house-layout.json"
