package glass

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/ygelfand/LANovo/internal/announcement"
	"github.com/ygelfand/LANovo/internal/house"
	"github.com/ygelfand/LANovo/internal/terminal"
)

type reviewHit struct {
	Action string `json:"action"`
	Rect   [4]int `json:"rect"`
}

type reviewArtifact struct {
	File        string      `json:"file"`
	Description string      `json:"description"`
	Fixture     string      `json:"fixture"`
	Orientation string      `json:"orientation"`
	Dimensions  [2]int      `json:"dimensions"`
	PNG         string      `json:"png_sha256"`
	RGBA        string      `json:"rgba_sha256"`
	Touch       string      `json:"touch_sha256"`
	Targets     []reviewHit `json:"targets"`
	Labels      []string    `json:"observation_labels"`
	Count       int         `json:"observation_rows"`
}

func TestP3E2RPublicDetails(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 34, 0, 0, time.UTC)
	out := os.Getenv("EVE_P3E2R_RENDER_DIR")
	var manifest []reviewArtifact
	for _, portrait := range []bool{false, true} {
		orientation := choose(portrait, "portrait", "landscape")
		t.Run(orientation, func(t *testing.T) {
			activate := func(m Model, action string) Model {
				t.Helper()
				v := Render(m, now)
				for _, hit := range v.targets {
					if hit.action == action {
						p := hit.Min.Add(hit.Size().Div(2))
						if effect := m.Apply(v.Tap(p.X, p.Y)); effect != "" {
							t.Fatalf("%q issued %q", action, effect)
						}
						return m
					}
				}
				t.Fatalf("missing action %q on %q", action, m.Page)
				return Model{}
			}
			dimensions := [2]int{choose(portrait, H, W), choose(portrait, W, H)}
			labels := func(m Model) (out []string) {
				m = m.DetailPresentation()
				if m.Page == "Microphone" {
					a, b := m.microphoneLabels()
					return []string{"Microphone / " + a, "Voice readiness / " + b}
				}
				_, cards := m.diagnosticCards()
				for _, row := range cards {
					out = append(out, row.title+" / "+row.value)
				}
				return out
			}
			record := func(name, description, fixture string, m Model, v *View) {
				t.Helper()
				artifact := reviewArtifact{
					File: orientation + "/" + name + ".png", Description: description,
					Fixture: fixture, Orientation: orientation, Dimensions: dimensions,
					RGBA: fmt.Sprintf("%x", sha256.Sum256(v.Pix)), Labels: labels(m),
				}
				artifact.Count = len(artifact.Labels)
				if v.Rect.Dx() != dimensions[0] || v.Rect.Dy() != dimensions[1] {
					t.Fatal("incorrect native Glass dimensions", v.Rect)
				}
				for i, h := range v.targets {
					if !h.In(v.Bounds()) || h.Dx() < 60 || h.Dy() < 60 || v.Tap(h.Min.X+1, h.Min.Y+1) != h.action {
						t.Fatal("incorrect touch geometry", h)
					}
					for _, other := range v.targets[:i] {
						if other.Overlaps(h.Rectangle) {
							t.Fatal("overlapping ordinary route controls", h, other)
						}
					}
					artifact.Targets = append(artifact.Targets, reviewHit{h.action, [4]int{h.Min.X, h.Min.Y, h.Max.X, h.Max.Y}})
				}
				touch, err := json.Marshal(artifact.Targets)
				if err != nil {
					t.Fatal(err)
				}
				artifact.Touch = fmt.Sprintf("%x", sha256.Sum256(touch))
				t.Logf("%s %v rows=%d rgba=%s touch=%s", artifact.File, dimensions, artifact.Count, artifact.RGBA, artifact.Touch)
				if out == "" {
					return
				}
				var pngBytes bytes.Buffer
				if err := png.Encode(&pngBytes, v.RGBA); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(out, artifact.File), pngBytes.Bytes(), 0644); err != nil {
					t.Fatal(err)
				}
				artifact.PNG = fmt.Sprintf("%x", sha256.Sum256(pngBytes.Bytes()))
				manifest = append(manifest, artifact)
			}
			equivalent := func(a Model, va *View, b Model, vb *View) {
				t.Helper()
				if !bytes.Equal(va.Pix, vb.Pix) || va.Rect != vb.Rect || !slices.Equal(va.targets, vb.targets) ||
					!slices.Equal(labels(a), labels(b)) || a.DetailPresentation() != b.DetailPresentation() {
					t.Fatalf("public projection differed on %s", a.Page)
				}
			}
			home := Model{Known: true, Voice: true, Portrait: portrait, FPS: 15}
			home.Prefs.Enabled, home.Prefs.Locked, home.Admin.Enabled = true, true, true
			home.Management.State = terminal.Connected
			home.Hardware = DiagnosticHardware{WiFiConnected, CameraUncovered}
			diag := activate(activate(home, "Apps"), "diagnostics")
			settings := activate(activate(home, "Settings"), "category/diagnostics")
			if diag.Page != "diagnostics" || settings.Page != diag.Page || !diag.Prefs.Locked {
				t.Fatal("ordinary Diagnostics admission")
			}
			mic := activate(home, "Microphone")
			if mic.Page != "Microphone" || activate(activate(mic, "Home"), "Microphone").Page != "Microphone" ||
				activate(mic, "Apps").Page != "Apps" || activate(mic, "Settings").Page != "Settings" ||
				activate(mic, "System").Page != "System" || activate(mic, "Conversation").Page != "Conversation" {
				t.Fatal("microphone navigation")
			}
			vDiag, vMic := Render(diag, now), Render(mic, now)
			equivalent(diag, vDiag, settings, Render(settings, now))
			for _, m := range []Model{diag, mic} {
				m.Day = &Daily{}
				b := Bulletin{Policy: announcement.Defaults()}
				b.Policy.Room = "Fixture room"
				b.Health = "Current"
				b.History[0] = announcement.Record{ID: "synthetic-warning", Title: "Fixture warning", Priority: 4, State: "Alert"}
				m.ObserveBulletins(b, now)
				projected := m.DetailPresentation()
				if m.Bulletins.Policy.Room != "" || projected.bulletinTitle(now) != "Fixture warning  /  Alert" {
					t.Fatal("authorized bulletin or native room boundary lost", m.Page)
				}
				v := Render(m, now)
				if v.Tap(v.Rect.Dx()/2, 54) != "Notifications" {
					t.Fatal("authorized bulletin touch missing", m.Page)
				}
				m.Phase = "Thinking"
				equivalent(projected, v, m, Render(m, now))
			}
			record("diagnostics", "Corrected ordinary Diagnostics", "Apps entry, local approved observations", diag, vDiag)
			record("diagnostics-absent", "Protected metadata absent", "Same approved observations, empty protected inputs", diag, vDiag)
			record("microphone", "Corrected ordinary Microphone details", "Home entry, known open microphone and ready native voice", mic, vMic)
			// Historical metrics, adoption, counters and request stages no longer
			// have a Go input or collector. The preserved probe supplies those
			// before-fix fixtures. Exercise all remaining contextual inputs here.
			for i, f := range []struct{ name, phase, detail string }{
				{"populated", "Listening", "Event history"},
				{"changed", "Speaking", "Voice timing"},
				{"withdrawn", "", "Services"},
			} {
				for _, base := range []struct {
					model Model
					view  *View
				}{{diag, vDiag}, {mic, vMic}} {
					m := base.model
					if i < 2 {
						m.Management.Config = terminal.Config{Name: fmt.Sprintf("Fixture %d", i), Room: "Sample room", Revision: int64(i + 1), Brightness: 40, Idle: 600}
						m.Phase, m.Generation = f.phase, uint64(i+10)
						m.House.Catalog = house.Fixture().Discover()
						m.Media.Enabled = true
						m.Media.Providers[i] = true
						m.Prefs.HA = i == 1
						m.Viewer.Source = house.VideoFixture()
						m.Line.Enabled = true
						m.Line.Camera = i == 1
					}
					m.Nav = Navigation{Stack: [8]string{f.detail}, Depth: 1, Offset: 21}
					v := Render(m, now)
					equivalent(base.model, base.view, m, v)
					if m.Apply(f.detail) != "" || m.Apply("Cancel voice") != "" || m.Page != base.model.Page || m.Nav != (Navigation{}) {
						t.Fatal("obsolete route or voice action admitted", f)
					}
					name := "diagnostics-" + f.name
					if m.Page == "Microphone" {
						if f.phase == "" {
							continue
						}
						name = "microphone-" + choose(i == 0, "listening", "speaking")
					}
					record(name, "Protected inputs "+f.name, "Synthetic "+f.phase+" and retained route "+f.detail+" with unchanged public observations", m, v)
				}
			}
			for _, route := range []string{"System metrics", "Network", "Audio and display", "Services", "Voice stages", "Voice timing", "Event history", "Refresh metrics", "diagnostics"} {
				direct := diag
				direct.Page, direct.Admin.Enabled = route, false
				want := direct
				want.Page = "Apps"
				got, expected := Render(direct, now), Render(want, now)
				if !bytes.Equal(got.Pix, expected.Pix) || !slices.Equal(got.targets, expected.targets) {
					t.Fatal("direct retired or disabled route did not fail closed", route)
				}
			}
			unsupported := diag
			unsupported.Management.State = ""
			unsupported.Hardware = DiagnosticHardware{WiFiUnavailable, CameraUnsupported}
			record("diagnostics-unsupported", "Unavailable connectivity and unsupported camera-cover telemetry", "Unavailable radio/Core observations and a board without a camera", unsupported, Render(unsupported, now))
			unknown, unexpected := diag, diag
			unknown.Management.State, unknown.Hardware = "", DiagnosticHardware{}
			unexpected.Management.State, unexpected.Hardware = terminal.State("unreviewed"), DiagnosticHardware{255, 255}
			equivalent(unknown, Render(unknown, now), unexpected, Render(unexpected, now))
			unready := mic
			unready.Voice = false
			if got := labels(unready); !slices.Equal(got, []string{"Microphone / Available", "Voice readiness / Unavailable"}) {
				t.Fatal("unready voice changed the hardware observation", got)
			}
			unready.Connect(true, false, false)
			if got := labels(unready); !slices.Equal(got, []string{"Microphone / Unknown hardware state", "Voice readiness / Unknown"}) {
				t.Fatal("unknown microphone observation was treated as known", got)
			}
			for _, c := range []struct {
				name, title, fixture, label string
				model                       Model
				prior                       *View
			}{
				{"diagnostics-offline", "Authorized Core connectivity change", "Current Core status offline", "EVE Core / Offline", func() Model { m := diag; m.Management.State = terminal.Offline; return m }(), vDiag},
				{"microphone-private", "Authorized microphone privacy withdrawal", "Effective microphone privacy engaged", "Microphone / Blocked by privacy controls", func() Model { m := mic; m.Connect(true, true, true); return m }(), vMic},
			} {
				v := Render(c.model, now)
				if bytes.Equal(c.prior.Pix, v.Pix) || !slices.Equal(c.prior.targets, v.targets) || !slices.Contains(labels(c.model), c.label) {
					t.Fatal("authorized change was suppressed", c.name)
				}
				record(c.name, c.title, c.fixture, c.model, v)
			}
		})
	}
	if out != "" {
		contents, err := json.MarshalIndent(manifest, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(out, "scenes.json"), append(contents, '\n'), 0644); err != nil {
			t.Fatal(err)
		}
	}
}
