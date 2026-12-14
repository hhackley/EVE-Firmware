//go:build eve_synthetic

package gui

import (
	"context"
	"errors"
	"fmt"
	"github.com/ygelfand/LANovo/internal/config"
	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/libcountertop/pkg/assistant/wakesettings"
	"github.com/ygelfand/libcountertop/pkg/display/lockview"
	"github.com/ygelfand/libcountertop/pkg/display/screen"
	"github.com/ygelfand/libcountertop/pkg/display/shell"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
	"github.com/ygelfand/libcountertop/pkg/settings/storage"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSettingsNativeReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.json")
	st, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	panel := storage.Bind(func() *storage.Store[config.Config] { return st.Store }, func(c *config.Config) *schema.Screen { return &c.Screen })
	lit := 0
	sc := screen.New(screen.Options{Settings: panel, UISize: func() string { return "medium" }, Backlight: func(n int) error { lit = n; return nil }})
	if sc.Set("auto", "off") != nil || sc.Set("backlight", "35") != nil || lit != 35 || sc.Set("backlight", "120") == nil {
		t.Fatal("native screen")
	}
	words := wakesettings.New(wakesettings.Options{Screen: true, Slots: 2, Read: func() schema.Wake { return st.Get().Wake }, Write: st.Set().Wake})
	for k, v := range map[string]int{"threshold": 63, "max_listen": 25, "max_think": 110, "buffer": 700, "delivery": 1, "wake_screen": 1} {
		val, ok := wakeValue(k, v)
		if !ok {
			t.Fatal(k)
		}
		if err := words.Controls().Change(wakesettings.SlotName(1, k), val); err != nil {
			t.Fatal(k, err)
		}
	}
	if err := st.Set().Idle().After(schema.Delay5m); err != nil {
		t.Fatal(err)
	}
	st, err = config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	p := preferencesOf(st.Get())
	w := p.Voices[1]
	if p.Brightness != 35 || p.Automatic || p.Timeout != "5m" || w.Listen != 25 || w.Think != 110 || w.Buffer != 700 || !w.Stream || !w.Screen || w.Sensitivity != 63 || p.Voices[0].Listen != 15 {
		t.Fatal(p)
	}
	for k, n := range map[string]int{"delivery": 3, "max_listen": 61, "max_think": 11, "threshold": 49, "buffer": 3001, "known_voices": 1, "follow_up": 1, "recordings": 1} {
		if _, ok := wakeValue(k, n); ok {
			t.Fatal(k)
		}
	}
}
func TestSettingsGateAndWriteFailure(t *testing.T) {
	c := config.Defaults()
	c.Lock.PIN = "572861"
	c.Network.HomeKey = "synthetic-secret"
	c.Weather.Entity = "synthetic-secret"
	p := preferencesOf(c)
	if s := fmt.Sprint(p); strings.Contains(s, c.Lock.PIN) || strings.Contains(s, "synthetic-secret") {
		t.Fatal("secret in frame")
	}
	m := glass.Model{Page: "Settings", Prefs: p}
	g := lockview.New(lockview.Options{Shell: shell.New(), Read: func() schema.Lock { return c.Lock }, Save: func(v schema.Lock) error { c.Lock = v; return nil }})
	writes := 0
	change := func(o glass.Option, v, slot int) error { writes++; return errors.New("synthetic failure") }
	enter := func() {
		o, ok := m.SettingRequest()
		if !ok {
			t.Fatal("request")
		}
		g.Open(func() { runSetting(&m, o, change, nil) })
	}
	m.Apply("pref/Accessibility")
	enter()
	g.Enter("0000")
	if m.Nav.Depth != 0 || writes != 0 {
		t.Fatal("wrong PIN")
	}
	g.Enter(c.Lock.PIN)
	if m.Nav.Depth != 1 {
		t.Fatal("entry")
	}
	m.Apply("pref/motion")
	m.Apply("Apply")
	enter()
	if writes != 0 {
		t.Fatal("cached grant")
	}
	g.Enter(c.Lock.PIN)
	if writes != 1 || m.Reduced || !strings.Contains(m.UI.Hint, "Could not save") {
		t.Fatal("feedback")
	}
	m.Apply("pref/motion")
	m.Apply("Apply")
	enter()
	m.Apply("Home")
	g.Enter(c.Lock.PIN)
	if writes != 1 {
		t.Fatal("stale grant")
	}
}

type selectorProbe struct {
	current string
	values  []string
	chosen  string
	slot    int
}

func (s *selectorProbe) Read(context.Context, int) (string, []string, error) {
	return s.current, s.values, nil
}
func (s *selectorProbe) Choose(_ context.Context, i int, v string) error {
	s.chosen = v
	s.slot = i
	return nil
}
func TestSettingsHASelector(t *testing.T) {
	for _, k := range []string{"word", "pipeline"} {
		s := &selectorProbe{current: "One", values: []string{"One", "Two"}}
		allowed := true
		auth := func() bool { return allowed }
		r := selectAssist(t.Context(), s, auth, k, 1, glass.Option{}, 0)
		if r.Choice.Key != k {
			t.Fatal(k)
		}
		allowed = false
		selectAssist(t.Context(), s, auth, k, 1, r.Choice, 1)
		if s.chosen != "" {
			t.Fatal("disconnected")
		}
		allowed = true
		s.values[1] = "Changed"
		selectAssist(t.Context(), s, auth, k, 1, r.Choice, 1)
		if s.chosen != "" {
			t.Fatal("stale")
		}
		s.values[1] = "Two"
		selectAssist(t.Context(), s, auth, k, 1, r.Choice, 1)
		if s.chosen != "Two" || s.slot != 1 {
			t.Fatal("wrong slot")
		}
	}
}

func TestSettingsPermit(t *testing.T) {
	now := time.Unix(100, 0)
	for _, reason := range []string{"active", "hidden", "rotated", "changed draft", "generation", "new tap", "timeout"} {
		t.Run(reason, func(t *testing.T) {
			p := glassPage{model: glass.Model{Page: "Settings"}}
			p.model.UI.Pending = "brightness"
			permit := p.settingPermit(now)
			top, when := true, now
			switch reason {
			case "hidden":
				top = false
			case "rotated":
				p.model.Portrait = true
			case "changed draft":
				p.model.UI.Draft++
			case "generation":
				p.settingsEpoch.Add(1)
			case "new tap":
				p.receiverSerial++
			case "timeout":
				when = now.Add(45 * time.Second)
			}
			if permit(when, top) != (reason == "active") || permit(now, true) {
				t.Fatal("invalid or repeated native continuation")
			}
		})
	}
}

func TestSettingsPresentationUpdates(t *testing.T) {
	m := glass.Model{Page: "Settings", Prefs: glass.Preferences{Enabled: true, Board: true, Brightness: 65}}
	m.Apply("category/Display")
	if !samePresentation(m, m) {
		t.Fatal("identical Settings presentation must be reusable")
	}
	updated := m
	updated.Prefs.Brightness = 35
	if samePresentation(m, updated) {
		t.Fatal("changed native report must redraw the visible preference")
	}
	updated = m
	updated.Portrait = true
	if samePresentation(m, updated) {
		t.Fatal("orientation must redraw")
	}
	m.Page = ""
	updated = m
	updated.Media.Levels[0] = 70
	if !samePresentation(m, updated) {
		t.Fatal("hidden Sound level invalidated Home")
	}
}

// Exercise the pinned shell's real keypad transition. Glass drops its frame
// under the prompt, while the ordinary preference remains scoped to this action.
func TestSettingsNativePromptContinuation(t *testing.T) {
	for _, scenario := range []string{"approved", "wrong then approved", "cancelled", "interrupted"} {
		t.Run(scenario, func(t *testing.T) {
			sh := shell.New()
			c := schema.Lock{PIN: "8416"}
			gate := lockview.New(lockview.Options{Shell: sh, Read: func() schema.Lock { return c }, Save: func(v schema.Lock) error { c = v; return nil }})
			p := glassPage{model: glass.Model{Prefs: glass.Preferences{Enabled: true, Locked: true}}}
			p.model.Apply("Settings")
			p.model.Apply("category/Accessibility")
			p.model.Apply("pref/motion")
			if p.model.Apply("Apply") != "protected-setting" {
				t.Fatal("missing native request")
			}
			sh.Push(&p)
			sh.Changed.Listen(func(change shell.Change) {
				p.settingsShellChange(change)
				if change.To != &p {
					p.suspendHouse()
				}
			})
			start := time.Now()
			permit := p.settingPermit(start)
			request, ok := p.model.SettingRequest()
			if !ok {
				t.Fatal("missing option")
			}
			writes := 0
			gate.Open(func() {
				if permit(start, sh.Top() == &p) {
					runSetting(&p.model, request, func(o glass.Option, value, slot int) error {
						writes++
						return nil
					}, nil)
				}
			})
			if _, ok := sh.Top().(*lockview.Prompt); !ok || p.generation.Load() == 0 {
				t.Fatal("missing native prompt or frame withdrawal")
			}
			switch scenario {
			case "wrong then approved":
				gate.Enter(c.PIN + "1")
				if writes != 0 {
					t.Fatal("wrong PIN accepted")
				}
			case "cancelled":
				sh.Pop()
				// The resumed Glass build invalidates the dismissed prompt.
				p.settingsEpoch.Add(1)
			case "interrupted":
				sh.Push(&shell.Page{Title: "Interruption"})
				sh.Pop()
			}
			gate.Enter(c.PIN)
			gate.Enter(c.PIN)
			want := 1
			if scenario == "cancelled" || scenario == "interrupted" {
				want = 0
			}
			if writes != want {
				t.Fatal("wrong number of native writes", writes, want)
			}
		})
	}
}
