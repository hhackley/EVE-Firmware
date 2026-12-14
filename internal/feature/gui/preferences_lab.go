//go:build eve_synthetic

package gui

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/ygelfand/LANovo/internal/board"
	"github.com/ygelfand/LANovo/internal/config"
	"github.com/ygelfand/LANovo/internal/feature/call"
	"github.com/ygelfand/LANovo/internal/feature/clock"
	"github.com/ygelfand/LANovo/internal/feature/dashboard"
	ha "github.com/ygelfand/LANovo/internal/feature/homeassistant"
	"github.com/ygelfand/LANovo/internal/feature/idle"
	"github.com/ygelfand/LANovo/internal/feature/lock"
	"github.com/ygelfand/LANovo/internal/feature/microphone"
	"github.com/ygelfand/LANovo/internal/feature/privacy"
	"github.com/ygelfand/LANovo/internal/feature/remember"
	"github.com/ygelfand/LANovo/internal/feature/screen"
	"github.com/ygelfand/LANovo/internal/feature/sensors"
	"github.com/ygelfand/LANovo/internal/feature/settings"
	"github.com/ygelfand/LANovo/internal/feature/shell"
	"github.com/ygelfand/LANovo/internal/feature/volume"
	"github.com/ygelfand/LANovo/internal/feature/wakeword"
	"github.com/ygelfand/LANovo/internal/feature/weather"
	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/hardware/buttons"
	"github.com/ygelfand/LANovo/internal/hardware/display"
	"github.com/ygelfand/LANovo/internal/hardware/wifi"
	"github.com/ygelfand/LANovo/internal/lib/wake"
	"github.com/ygelfand/LANovo/internal/parts"
	"github.com/ygelfand/libcountertop/pkg/assistant/wakesettings"
	"github.com/ygelfand/libcountertop/pkg/display/lockview"
	native "github.com/ygelfand/libcountertop/pkg/display/settings"
	nativeshell "github.com/ygelfand/libcountertop/pkg/display/shell"
	"github.com/ygelfand/libcountertop/pkg/homeassistant"
	models "github.com/ygelfand/libcountertop/pkg/inference/wake"
	slot "github.com/ygelfand/libcountertop/pkg/runtime/remember"
	"github.com/ygelfand/libcountertop/pkg/say"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

func reducedMotion() slot.Slot[bool] {
	return slot.NewSlot[bool](remember.Get(), "eve.reduced_motion.v1")
}
func preferencesOf(c config.Config) glass.Preferences {
	p := glass.Preferences{
		Enabled:    true,
		Locked:     c.Lock.PIN != "",
		Waiting:    time.Now().Before(c.Lock.Until),
		Automatic:  c.Screen.Mode == schema.ModeAuto,
		Brightness: c.Screen.Backlight,
		Hours24:    c.Screen.Hours == schema.TwentyFourHour,
		Timeout:    string(c.Idle.After),
		Saver:      string(c.Idle.Saver),
		Wake:       string(c.Idle.Wake),
		Size:       c.Screen.Size,
		Keyboard:   string(c.Screen.Keyboard),
		Language:   c.Screen.Language,
		Leveling:   c.Microphone.Leveling,
		Denoise:    c.Microphone.Denoise,
		Input:      c.Microphone.Sensitivity,
		Alerts:     c.Weather.Alerts,
	}
	p.Night = c.Idle.Night.Label()
	p.Commands = c.Voice.Commands
	p.Gain = c.Microphone.Gain - config.DefaultMicGain
	p.Weather = "Automatic"
	if c.Weather.Entity != "" {
		p.Weather = "Selected"
	}
	p.Forecast = "Automatic"
	if c.Weather.Forecast != "" {
		p.Forecast = "Selected"
	}
	for i := range p.Voices {
		w := c.Wake.Slot(i)
		p.Voices[i] = glass.VoiceOptions{
			Word:        "Off",
			Sensitivity: native.Sensitivity(w.Threshold),
			Stream:      w.Delivery == schema.DeliveryStream,
			Buffer:      w.Buffer,
			Listen:      w.MaxListen,
			Think:       w.MaxThink,
			Screen:      w.WakeScreen,
		}
	}
	return p
}
func loadPreferences(m *glass.Model) {
	c := config.Get()
	p := preferencesOf(c)
	p.Board = board.Detected() == nil
	if p.Board {
		b := board.Current()
		p.Model = b.Model
		p.SpeechHelper = len(parts.Speech()) > 0
		p.GainMax = microphone.MaxInputGain()
		p.Motion = b.Motion
		p.CameraPresent = b.HasCamera()
		if p.CameraPresent {
			covered, known := buttons.Get().State(buttons.CameraCover)
			p.CameraKnown = known
			if known {
				p.CameraCovered = covered || privacy.Get().CameraCovered()
			}
		}
		if p.Size == "" {
			p.Size = b.UISize
		}
		_, p.Sensor = sensors.Get().Ambient()
	} else {
		p.Model = "Unavailable"
	}
	p.Wireless = wifi.Get().Network() != ""
	p.HA = ha.Get().Connected()
	p.Allowed = ha.Get().Access() == homeassistant.Allowed
	p.Language = say.Name(say.Chosen())
	p.Zone = clock.Get().Zone()
	if m.Day != nil {
		p.Face = m.Day.Face
	}
	if p.Face == "" {
		p.Face = "Native clock"
	}
	if p.Saver == "" {
		p.Saver = "Default"
	}
	if p.Wake == "" {
		p.Wake = "Tap"
	}
	if m.VoicePanel() {
		for i := range p.Voices {
			p.Voices[i].Word = currentWord(i)
		}
	}
	m.Prefs = p
	m.Reduced = reducedMotion().Get()
}
func currentWord(i int) string {
	id := config.Get().Wake.Slot(i).ID
	if id == "" {
		return "Off"
	}
	if model, ok := models.Find(wake.Lib().Ours(), id); ok {
		return model.Phrase
	}
	return "Model unavailable"
}
func wakeValue(key string, n int) (string, bool) {
	switch key {
	case "delivery":
		if n == 0 {
			return string(schema.DeliveryWhole), true
		}
		if n == 1 {
			return string(schema.DeliveryStream), true
		}
	case "wake_screen":
		if n == 0 {
			return "off", true
		}
		if n == 1 {
			return "on", true
		}
	case "threshold":
		if n >= 50 && n <= 99 {
			return strconv.Itoa(native.LeastSure + native.MostSure - n), true
		}
	case "max_listen":
		if n >= 5 && n <= 60 {
			return strconv.Itoa(n), true
		}
	case "max_think":
		if n >= 5 && n <= 300 && n%5 == 0 {
			return strconv.Itoa(n), true
		}
	case "buffer":
		if n >= 0 && n <= 3000 && n%50 == 0 {
			return strconv.Itoa(n), true
		}
	}
	return "", false
}

var invalidSetting = errors.New("invalid device setting")

func applyPreference(o glass.Option, n, which int) error {
	if !o.Valid(n) || which < 0 || which >= wakeword.Slots {
		return invalidSetting
	}
	if v, ok := wakeValue(o.Key, n); ok {
		return wakeword.Get().Controls().Change(wakesettings.SlotName(which, o.Key), v)
	}
	value := strconv.Itoa(n)
	if o.Toggle {
		value = []string{"off", "on"}[n]
	}
	switch o.Key {
	case "motion":
		return reducedMotion().Set(n == 1)
	case "auto":
		if n == 0 && config.Get().Screen.Backlight < 10 {
			return invalidSetting
		}
		return screen.Get().Set("auto", value)
	case "brightness":
		if n < 10 || n > 100 {
			return invalidSetting
		}
		return screen.Get().Set("backlight", value)
	case "size":
		return screen.Get().Set("size", o.Display(n))
	case "after":
		return idle.Get().Settings().Change("after", o.Display(n))
	case "hours":
		h := schema.TwelveHour
		if n == 1 {
			h = schema.TwentyFourHour
		}
		dashboard.Get().SetHours(h)
		if config.Get().Screen.Hours != h {
			return invalidSetting
		}
		return nil
	case "warnings":
		weather.Get().SetAlerts(n == 1)
		if config.Get().Weather.Alerts != (n == 1) {
			return invalidSetting
		}
		return nil
	case "gain", "sensitivity", "denoise", "leveling":
		return microphone.SetInput(o.Key, value)
	case "incoming", "broadcasts":
		return call.Get().Controls().Change(o.Key, value)
	case "pause":
		return call.Get().Controls().Change("pause_wake", value)
	}
	if i, err := strconv.Atoi(strings.TrimPrefix(o.Key, "level")); strings.HasPrefix(o.Key, "level") && err == nil && i >= 0 && i < len(config.Streams()) {
		s := config.Streams()[i]
		volume.Get().Set(s, n)
		if config.Get().Volume.Level(s) == n {
			return nil
		}
	}
	return invalidSetting
}

// The continuation owns a single operation, never an unlocked session.
func runSetting(m *glass.Model, expected glass.Option, apply func(glass.Option, int, int) error, open func(string, int) bool) {
	o, ok := m.SettingRequest()
	if !ok || o != expected {
		m.FinishSetting("Setting changed. Open it again.")
		return
	}
	o, external := m.AuthorizedSetting()
	if !external {
		return
	}
	if o.Step == 0 {
		if open(o.Key, m.UI.Slot) {
			m.FinishSetting("")
		} else {
			m.FinishSetting("Unavailable")
		}
		return
	}
	if err := apply(o, m.UI.Draft, m.UI.Slot); err != nil {
		m.FinishSetting("Could not save or apply. Check the current value.")
		return
	}
	m.FinishSetting("Preference saved")
}

// The native keypad hides Glass and drops its frame. An immediate return
// from that keypad still belongs to the request that opened it.
func (p *glassPage) settingsShellChange(change nativeshell.Change) {
	_, fromPIN := change.From.(*lockview.Prompt)
	_, toPIN := change.To.(*lockview.Prompt)
	if change.Idle || !(change.From == p && toPIN || fromPIN && change.To == p) {
		p.settingsEpoch.Add(1)
	}
}

// A native PIN callback is single-use and tied to the visible Settings request.
func (p *glassPage) settingPermit(now time.Time) func(time.Time, bool) bool {
	nav, ui, portrait := p.model.Nav, p.model.UI, p.model.Portrait
	p.receiverSerial++
	serial, epoch := p.receiverSerial, p.settingsEpoch.Load()
	until := now.Add(45 * time.Second)
	return func(now time.Time, top bool) bool {
		if p.receiverSerial != serial {
			return false
		}
		p.receiverSerial++
		return top && p.settingsEpoch.Load() == epoch && !p.reset.Load() && now.Before(until) &&
			p.model.Page == "Settings" && p.model.Nav == nav && p.model.UI == ui && p.model.Portrait == portrait
	}
}

func (p *glassPage) protectedSetting() {
	if shell.Get().Top() != p || p.reset.Load() {
		return
	}
	expected, ok := p.model.SettingRequest()
	if !ok {
		p.model.FinishSetting("Setting changed. Open it again.")
		return
	}
	permit := p.settingPermit(time.Now())
	orientation := display.Get().Orientation()
	client := labClient()
	state := glass.ManagementPresentation(client.terminalSnapshot()).State
	lock.Get().Gate().Open(func() {
		if !permit(time.Now(), shell.Get().Top() == p) || display.Get().Orientation() != orientation {
			return
		}
		current := labClient()
		if current.client != client.client || glass.ManagementPresentation(current.terminalSnapshot()).State != state {
			p.model.FinishSetting("Terminal state changed. Open the setting again.")
			shell.Get().Redraw()
			return
		}
		loadPreferences(&p.model)
		p.model.Line = snapshot()
		p.model.Day = p.daily.value.Load()
		p.player.sampled = time.Time{}
		p.model.Media = p.player.snapshot()
		if expected.Key == "pipeline" || expected.Key == "word" {
			if o, ok := p.model.SettingRequest(); ok && o == expected {
				p.startSelect(o.Key)
			} else {
				p.model.FinishSetting("Home Assistant unavailable")
			}
		} else {
			runSetting(&p.model, expected, applyPreference, settings.OpenEditor)
		}
		p.player.sampled = time.Time{}
		shell.Get().Redraw()
	})
}
