//go:build eve_synthetic

package gui

import (
	"bytes"
	"testing"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/ygelfand/LANovo/internal/feature/assistant"
	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/house"
	"github.com/ygelfand/LANovo/internal/interaction"
	"github.com/ygelfand/LANovo/internal/terminal"
)

func TestP3E2RDetailsPublication(t *testing.T) {
	defer releaseGlass()
	now := time.Unix(10000, 0)
	for _, portrait := range []bool{false, true} {
		for _, route := range []string{"diagnostics", "Microphone"} {
			name := route + "/landscape"
			if portrait {
				name = route + "/portrait"
			}
			t.Run(name, func(t *testing.T) {
				base := animated()
				base.Page, base.Portrait, base.Phase, base.Generation = route, portrait, "", 0
				base.Admin.Enabled, base.Prefs.Enabled = true, true
				base.Hardware = glass.DiagnosticHardware{WiFi: glass.WiFiConnected, Camera: glass.CameraUncovered}
				owner := &terminal.Client{}
				s := terminal.Snapshot{State: terminal.Connected, Config: terminal.Config{Room: "Sample room", Revision: 1}}
				base.Management = glass.ManagementPresentation(s)
				p := glassPage{model: base, scope: s, videoOwner: owner}
				p.upload(base, now, true)
				old, ok := gg.LookupImage(p.src)
				if !ok || &old.Pix[0] == &p.view.Pix[0] {
					t.Fatal("publication missing or aliased its draw buffer")
				}
				saved := bytes.Clone(old.Pix)
				generation := p.generation.Load()
				if !p.frameRouteCurrent(generation, route, base.Nav, portrait) {
					t.Fatal("current callback rejected")
				}
				for i, phase := range []string{"Listening", "Thinking", "Speaking", "Follow-up listening", "Unknown phase", ""} {
					current := base
					current.Phase, current.Generation = phase, uint64(i+1)
					if i < 5 {
						s.Config.Room, s.Config.Revision = "Reassigned fixture room", int64(i+2)
						current.Management.Config = s.Config
						current.Viewer.Source = house.VideoFixture()
						current.House.Catalog = house.Fixture().Discover()
						current.Prefs.HA = i%2 == 0
						current.Media.Providers[i%len(current.Media.Providers)] = true
					} else {
						s.Config = terminal.Config{}
					}
					p.checkHouseholdScope(s, &terminal.Client{})
					if p.needsUpload(current, now.Add(time.Hour), true) || p.last.Phase != "" || p.last.Generation != 0 ||
						p.last.Viewer.Source != nil || p.last.House.Catalog != nil || p.last.Management.Config != (terminal.Config{}) {
						t.Fatal("denied observation entered cache or triggered publication", phase)
					}
				}
				complete := base
				complete.Phase, complete.Generation = "Speaking", 100
				complete.Confirmed(100, now)
				if p.needsUpload(complete, now, true) {
					t.Fatal("private completion animated an ordinary page")
				}
				if route == "diagnostics" {
					next := base
					for _, state := range []terminal.State{terminal.Reconnecting, terminal.Revoked, terminal.Connected} {
						next.Management.State = state
						changed := state != terminal.Revoked
						if p.needsUpload(next, now, true) != changed {
							t.Fatal("unexpected publication for current Core connection", state)
						}
						if changed {
							p.upload(next, now, true)
						}
					}
				}
				updated := base
				updated.Connect(true, true, true)
				if !p.needsUpload(updated, now, true) {
					t.Fatal("privacy withdrawal did not invalidate publication")
				}
				p.upload(updated, now, true)
				privacyFrame, ok := gg.LookupImage(p.src)
				if !ok || bytes.Equal(saved, privacyFrame.Pix) || !bytes.Equal(saved, old.Pix) || gg.HasImage(orbKey) {
					t.Fatal("privacy presentation or immutable ownership failed")
				}
				mutable := p.view.Pix
				wasVisible := assistant.GlassVisible.Swap(false)
				defer assistant.GlassVisible.Store(wasVisible)
				p.suspendHouse()
				if p.frameRouteCurrent(generation, route, base.Nav, portrait) || gg.HasImage(baseKey) ||
					p.last != (glass.Model{}) || !bytes.Equal(mutable, make([]byte, len(mutable))) || !bytes.Equal(saved, old.Pix) {
					t.Fatal("sleep retained a publication or callable frame")
				}
				if _, ok := visibleSample(func() glass.Model { t.Fatal("hidden sampling"); return updated }); ok {
					t.Fatal("hidden update")
				}
				assistant.GlassVisible.Store(true)
				updated.Portrait = !portrait
				p.model = updated
				wake, ok := visibleSample(func() glass.Model { return updated })
				if !ok || !p.needsUpload(wake, now, true) {
					t.Fatal("wake failed to request current frame")
				}
				p.upload(wake, now, true)
				if width := p.view.Bounds().Dx(); width == old.W || p.frameRouteCurrent(generation, route, base.Nav, portrait) {
					t.Fatal("rotation or stale callback fence")
				}
				generation = p.generation.Load()
				p.model.Apply("Apps")
				if p.frameRouteCurrent(generation, route, base.Nav, updated.Portrait) {
					t.Fatal("navigation failed to fence prior callback")
				}
			})
		}
	}
}

func TestP3E2ROrbAndDetails(t *testing.T) {
	defer releaseGlass()
	now := time.Unix(10000, 0)
	for _, portrait := range []bool{false, true} {
		var p glassPage
		base := animated()
		base.Portrait, base.Phase = portrait, ""
		base.Admin.Enabled = true
		orb := glass.Render(base, now)
		machine, ok := interaction.NewSimulation(9 * time.Second)
		if !ok {
			t.Fatal("invalid simulation duration")
		}
		id, ctx := machine.Begin(interaction.Manual, true, true)
		for _, step := range []struct {
			event interaction.Event
			phase interaction.Phase
		}{
			{interaction.Capture, interaction.Listening},
			{interaction.Intent, interaction.Thinking},
			{interaction.TTS, interaction.Replying},
			{interaction.Audio, interaction.Replying},
			{interaction.Playback, interaction.Speaking},
			{interaction.Drained, interaction.FollowUp},
			{interaction.Stop, interaction.Cancelled},
		} {
			if !machine.Apply(id, step.event) || machine.Snapshot().Phase != step.phase {
				t.Fatal("synthetic lifecycle", step)
			}
			current := base
			current.Phase, current.Generation = step.phase.Label(), id
			next := glass.Render(current, now)
			if step.event != interaction.Audio && bytes.Equal(next.Pix, orb.Pix) {
				t.Fatal("authorized Orb phase suppressed", step.phase)
			}
			if step.event != interaction.Stop && current.Status() != step.phase.Label() {
				t.Fatal("authorized Orb label suppressed", step.phase)
			}
			if step.event == interaction.Stop && (ctx.Err() == nil || machine.Apply(id, interaction.Playback)) {
				t.Fatal("cancelled turn admitted stale playback")
			}
			for _, page := range []string{"diagnostics", "Microphone"} {
				before := base
				before.Page = page
				current.Page = page
				p.upload(before, now, true)
				if p.needsUpload(current, now, true) || p.view.OrbOnly() || p.orb != "" {
					t.Fatal("private phase affected ordinary publication", page, step.phase)
				}
			}
			orb = next
		}
		base.Phase = "Speaking"
		p.upload(base, now, true)
		base.Connect(true, true, true)
		p.upload(base, now, true)
		if p.orb != "" || base.Phase != "" || base.FrameActive() {
			t.Fatal("privacy withdrawal left the Orb active")
		}
		for _, reduced := range []bool{false, true} {
			m := animated()
			m.Portrait, m.Reduced = portrait, reduced
			if !reduced {
				m.Management.Config.Indicator = "static"
			}
			if m.FrameActive() {
				t.Fatal("motion restriction failed")
			}
		}
	}
}
