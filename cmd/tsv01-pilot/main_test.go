//go:build linux && tsv01_pilot && payload && eve_synthetic && !eve_glass_primary

package main

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/terminal"
	"github.com/ygelfand/libcountertop/pkg/display/appearance"
	backend "github.com/ygelfand/libcountertop/pkg/display/gogui"
	"github.com/ygelfand/libcountertop/pkg/display/shell"
	"github.com/ygelfand/libcountertop/pkg/input/touch"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

type sink struct {
	frames                    chan bool
	uploaded                  bool
	uploads, patches, atlases atomic.Int32
	highlight, blend          atomic.Bool
}

func (*sink) Program(int, string, string) error { return nil }
func (s *sink) Texture(id uint32, w, h, _, _, _, _ int, _ []byte) error {
	if id == orbTexture {
		s.atlases.Add(1)
	}
	if w == 1280 && h == 800 {
		s.uploaded = true
		s.uploads.Add(1)
	}
	return nil
}
func (s *sink) Frame(_ int, _ [4]float32, q []float32, runs []uint32) (uint32, uint32, error) {
	if len(runs) >= 40 && runs[len(runs)-40] == orbSlot {
		s.patches.Add(1)
	}
	for len(q) >= 36 {
		if q[0] == 1102 && q[1] == 610 && q[8] > 0 && q[8] < 0.2 {
			s.highlight.Store(true)
		}
		if q[0] == 0 && q[18] == 1280 && q[8] > 0 && q[8] < 1 {
			s.blend.Store(true)
		}
		q = q[36:]
	}
	select {
	case s.frames <- s.uploaded:
	default:
	}
	return 0, 0, nil
}

func TestOfflineDrawer(t *testing.T) {
	sh := shell.New()
	var settings schema.Screen
	gg.SetTheme(appearance.Look("", "", "medium", settings.Font, settings.Custom))
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	w := gg.SimpleWindow("EVE", 1280, 800, sh, func(w *gg.Window) { w.SetView(home(sh, stop)) })
	s := &sink{frames: make(chan bool, 32)}
	r, err := newRenderer(&submission{Sink: s, sh: sh}, w)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx, w) }()
	wait := func(upload bool) {
		t.Helper()
		for {
			select {
			case b := <-s.frames:
				if b == upload {
					return
				}
			case err := <-done:
				t.Fatalf("renderer stopped %v, stack %T", err, sh.Top())
			case <-ctx.Done():
				t.Fatalf("waiting for upload=%v, stack %T", upload, sh.Top())
			}
		}
	}
	wait(false)
	r.Touch(backend.Began, 1, 590, 740)
	r.Touch(backend.Ended, 1, 590, 740)
	wait(true)
	// Exercise the actual clock and surface runs without full-page uploads.
	for s.patches.Load() < 3 {
		wait(true)
	}
	if (!cpuOrb && s.atlases.Load() != 1) || (cpuOrb && s.atlases.Load() < 3) || s.uploads.Load() != 1 {
		t.Fatal("unexpected texture uploads")
	}
	var width atomic.Int32
	width.Store(1280)
	send := contacts(sh, w, r, &width, new(atomic.Uint32))
	// Start an idle Conversation draw while Home still owns input.
	started := make(chan struct{})
	w.QueueCommand(func(w *gg.Window) {
		p := sh.Top().(*page)
		// Freeze only the painted clock. Real frame timers still advance.
		fixed := time.Unix(p.current.minute*60, 0)
		p.wall = func() time.Time { return fixed }
		m := p.model
		m.Apply("Conversation")
		now := p.wall()
		p.prepare(w, keyFor(m, 1280, 800, now), now, true)
		close(started)
	})
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("idle preparation blocked")
	}
	send(touch.Contact{ID: 1, Phase: touch.Down, X: 1172, Y: 682})
	for !s.highlight.Load() {
		wait(true)
	}
	if s.uploads.Load() != 1 {
		t.Fatal("highlight re-uploaded Glass")
	}
	send(touch.Contact{ID: 1, Phase: touch.Up, X: 1172, Y: 682})
	checked := make(chan bool, 1)
	for {
		select {
		case <-ctx.Done():
			t.Fatal("Apps tap not handled")
		case <-s.frames:
		}

		w.QueueCommand(func(w *gg.Window) {
			p := sh.Top().(*page)
			m := &p.model
			checked <- p.current != nil && p.current.route() == "Apps" && m.Page == "Apps" && m.Management.State == terminal.Disabled && !m.Voice && m.Viewer.Blocked && m.House.Catalog != nil

		})
		select {
		case ok := <-checked:
			if ok {
				goto back
			}
		case <-ctx.Done():
			t.Fatal("UI blocked")
		}
	}
back:
	// Home is resident. Its transition should only submit textured quads.
	send(touch.Contact{ID: 1, Phase: touch.Down, X: 180, Y: 398})
	send(touch.Contact{ID: 1, Phase: touch.Up, X: 180, Y: 398})
	for {
		wait(true)
		w.QueueCommand(func(w *gg.Window) {
			p := sh.Top().(*page)
			checked <- p.current != nil && p.current.route() == "Home" && p.model.Page == "" && p.outgoing == nil
		})
		select {
		case ok := <-checked:
			if ok {
				goto verify
			}
		case <-ctx.Done():
			t.Fatal("transition hung")
		}
	}
verify:
	if !s.blend.Load() || s.uploads.Load() != 2 {
		t.Fatalf("blend=%v uploads=%d", s.blend.Load(), s.uploads.Load())
	}
	send(touch.Contact{ID: 1, Phase: touch.Down, X: 1279, Y: 400})
	send(touch.Contact{ID: 1, Phase: touch.Up, X: 1040, Y: 400})
	for sh.Open() {
		select {
		case <-s.frames:
		case <-ctx.Done():
			t.Fatal("native back failed")
		}
	}
	r.Touch(backend.Began, 1, 690, 740)
	r.Touch(backend.Ended, 1, 690, 740)
	select {
	case err := <-done:
		if err != nil || ctx.Err() != context.Canceled || sh.Open() {
			t.Fatalf("exit: %v %v", err, ctx.Err())
		}
	case <-time.After(6 * time.Second):
		t.Fatal("exit hung")
	}
}

func TestPilotTemp(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "pilot")
	if err := os.Mkdir(root, 0755); err != nil {
		t.Fatal(err)
	}
	dir, err := prepareTemp(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{root, dir} {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0700 {
			t.Fatal(path, err)
		}
	}
	link := filepath.Join(parent, "link")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	if _, err := prepareTemp(link); err == nil {
		t.Fatal("followed link")
	}
}

func TestFrameKeys(t *testing.T) {
	sh := shell.New()
	openGlass(sh)
	p := sh.Top().(*page)
	defer func() {
		for _, key := range keys {
			gg.DropImage(key)
		}
	}()
	now := time.Unix(120, 0)
	check := func(w, h int, want bool) {
		t.Helper()
		k := keyFor(p.model, w, h, now)
		f := p.find(&k)
		hit := f != nil
		if !hit {
			p.serial++
			f = p.store(&request{frameKey: k, id: p.serial}, glass.Render(p.model, now))
		}
		if hit != want || f.view.Rect.Dx() != w {
			t.Fatalf("hit=%v width=%v", hit, f.view.Rect.Dx())
		}
	}
	check(1280, 800, false)
	check(1280, 800, true)
	p.model.Reduced = true
	check(1280, 800, false)
	now = now.Add(time.Minute)
	check(1280, 800, false)
	p.model.Portrait = true
	check(800, 1280, false)
	check(800, 1280, true)
}
