//go:build eve_synthetic

package gui

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/ygelfand/LANovo/internal/feature/homeassistant"
	"github.com/ygelfand/LANovo/internal/feature/shell"
	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/hardware/wifi"
	"github.com/ygelfand/LANovo/internal/lib/wake"
	haapi "github.com/ygelfand/libcountertop/pkg/homeassistant"
)

type assistSelect interface {
	Read(context.Context, int) (string, []string, error)
	Choose(context.Context, int, string) error
}
type wordSelect struct{ haapi.WakeWords }

func (wordSelect) Read(_ context.Context, i int) (string, []string, error) {
	return currentWord(i), append([]string{"Off"}, wake.Lib().Phrases()...), nil
}
func (w wordSelect) Choose(ctx context.Context, i int, v string) error {
	if v == "Off" {
		v = ""
	}
	return w.WakeWords.Choose(ctx, i, v)
}

type selectResult struct {
	Choice glass.Option
	Hint   string
}
type pendingSelect struct {
	done   <-chan selectResult
	cancel context.CancelFunc
	nav    glass.Navigation
	ui     glass.SettingsUI
}

// Only select from options just read for this slot. Never interpolate option
// text into HA templates or treat it as a Glass action.
func selectAssist(ctx context.Context, s assistSelect, allowed func() bool, key string, i int, edit glass.Option, n int) selectResult {
	failure := selectResult{Hint: "HA selection unavailable. Try again."}
	if i < 0 || i > 1 || !allowed() || key != "word" && key != "pipeline" {
		return failure
	}
	current, values, err := s.Read(ctx, i)
	if err != nil || len(values) == 0 || len(values) > 128 || !allowed() {
		return failure
	}
	for j, v := range values {
		if len(v) > 128 || strings.TrimSpace(v) == "" || strings.ContainsAny(v, "|\r\n") || slices.Contains(values[:j], v) {
			return failure
		}
	}
	title := "Assist pipeline"
	if key == "word" {
		title = "Wake word"
	}
	opt := glass.Option{Key: key, Title: title, Value: current, Level: slices.Index(values, current), Min: 0, Max: len(values) - 1, Step: 1, Choices: strings.Join(values, "|")}
	if opt.Level < 0 {
		opt.Value = "Not selected"
	}
	if edit.Key == "" {
		return selectResult{Choice: opt}
	}
	if edit != opt || !opt.Valid(n) || opt.Level == n || ctx.Err() != nil {
		return selectResult{Hint: "Selection changed. Open it again."}
	}
	if !allowed() || s.Choose(ctx, i, values[n]) != nil {
		return failure
	}
	return selectResult{Hint: "Requested from Home Assistant"}
}
func (p *glassPage) startSelect(key string) {
	if p.selection != nil {
		return
	}
	controller := homeassistant.Get()
	mac := func() string { return wifi.Get().MAC() }
	var s assistSelect = haapi.Pipelines{Controller: controller, MAC: mac}
	if key == "word" {
		s = wordSelect{haapi.WakeWords{Controller: controller, MAC: mac}}
	}
	u := p.model.UI
	ctx, cancel := context.WithTimeout(p.ctx, 8*time.Second)
	ch := make(chan selectResult, 1)
	p.model.FinishSetting("Waiting for Home Assistant")
	p.model.UI.Loading = true
	p.selection = &pendingSelect{ch, cancel, p.model.Nav, p.model.UI}
	go func() {
		defer cancel()
		ch <- selectAssist(ctx, s, radioReady, key, u.Slot, u.Editing, u.Draft)
		shell.Get().Redraw()
	}()
}
func (p *glassPage) checkSelect(m *glass.Model) {
	s := p.selection
	if s == nil {
		return
	}
	if p.cancelStale(m, s) {
		return
	}
	select {
	case r := <-s.done:
		p.selection = nil
		m.FinishSetting(r.Hint)
		if r.Choice.Key != "" {
			m.UI.Editing = r.Choice
			m.UI.Draft = max(0, r.Choice.Level)
		}
	default:
	}
}
func (p *glassPage) cancelStale(m *glass.Model, s *pendingSelect) bool {
	if m.Page == "Settings" && m.Nav == s.nav && m.UI == s.ui && m.Prefs.HA && m.Prefs.Allowed {
		return false
	}
	s.cancel()
	p.selection = nil
	if m.UI.Loading {
		m.FinishSetting("Selection interrupted")
	}
	return true
}
