//go:build linux && tsv01_pilot && payload && (eve_synthetic || eve_native) && !eve_glass_primary

package main

import (
	"image"
	"slices"
	"strings"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/ygelfand/LANovo/internal/glass"
)

func (p *page) acceptMusicControl(f *screen, action string) bool {
	shown, live := f.model, p.model
	if !shown.KitchenMusic() || !live.KitchenMusic() || f.view == nil || !f.view.Soft ||
		shown.Portrait != live.Portrait || shown.HouseAppRoute() != live.HouseAppRoute() ||
		shown.HouseApps.Player != live.HouseApps.Player || !live.MusicInputAvailable() {
		return false
	}

	// Drafts, polling and cover updates cannot change these stationary targets.
	if strings.HasPrefix(action, "key/") || action == "Shift" || action == "Erase" || action == "Send" || action == "Music dismiss" || action == "Music clear" {
		return shown.MusicKeyboard() && live.MusicKeyboard()
	}
	switch action {
	case "Music edit", "Music search", "Station search", "Music queue", "Music playing", "Music library", "Destinations", "More", "Earlier", "Reload", "Music retry":
		return true
	}
	if strings.HasPrefix(action, "shelf/") {
		return true
	}
	if id, ok := strings.CutPrefix(action, "player/"); ok && shown.HouseAppRoute() == "Destinations" && live.HouseApps.Reply != nil {
		return slices.ContainsFunc(live.HouseApps.Reply.Players, func(p glass.AppPlayer) bool { return p.ID == id })
	}
	route := live.HouseAppRoute()
	if f.layeredMusic && p.viewportList != nil && p.viewportList == live.HouseApps.MusicList && !live.HouseApps.Busy &&
		(strings.HasPrefix(action, "music-item/") || strings.HasPrefix(action, "app/music-remove/") || strings.HasPrefix(action, "app/music-enqueue/")) {
		// The viewport's displayed band validates list identity and button
		// availability. The collection or featured-item button also needs its
		// stationary content to match, so those still use the full frame check.
		if route != "" && p.viewport.source != nil && p.pressed.In(p.viewport.source.Bounds) && !p.pressed.Empty() &&
			slices.Equal(shown.MusicOutput().Controls, live.MusicOutput().Controls) && shown.MusicOutput().Offline == live.MusicOutput().Offline {
			return true
		}
	}
	return live.MusicControlCurrent(shown, action)
}

// The drag indicator uses solid toolkit quads. The confirmed track remains
// in the prepared screen, and the native command is sent once, on release.
func sliderPreview(track image.Rectangle, x int, sx, sy float32, house bool) []gg.View {
	x = max(track.Min.X, min(track.Max.X-1, x))
	y := track.Min.Y + track.Dy()/2
	bar := func(left, top, w, h, radius int, color gg.Color) gg.View {
		return gg.Column(gg.ContainerCfg{
			Float: true, FloatZIndex: 3, Padding: gg.NoPadding,
			FloatOffsetX: float32(left) * sx, FloatOffsetY: float32(top) * sy,
			Sizing: gg.FixedFixed, Width: float32(w) * sx, Height: float32(h) * sy,
			Radius: gg.RadiusPx(float32(radius) * min(sx, sy)), Color: color,
		})
	}
	violet := gg.Color{R: 98, G: 70, B: 234, A: 255}
	background := gg.Color{R: 223, G: 209, B: 250, A: 255}
	if house {
		background = gg.Color{R: 210, G: 233, B: 250, A: 255}
	}
	return []gg.View{
		bar(track.Min.X-12, y-12, track.Dx()+24, 24, 0, background),
		bar(track.Min.X, y-4, track.Dx(), 8, 4, gg.Color{R: 218, G: 208, B: 229, A: 255}),
		bar(track.Min.X, y-4, max(1, x-track.Min.X), 8, 4, violet),
		bar(x-10, y-10, 20, 20, 10, violet),
	}
}
