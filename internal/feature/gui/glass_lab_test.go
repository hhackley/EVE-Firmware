//go:build eve_synthetic

package gui

import (
	"bytes"
	"testing"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/interaction"
	"github.com/ygelfand/LANovo/internal/terminal"
)

func animated() glass.Model {
	return glass.Model{Known: true, Voice: true, Phase: "Speaking", FPS: 15, Management: terminal.Snapshot{Config: terminal.Config{Indicator: "pulse"}}}
}
func TestNativeSnapshots(t *testing.T) {
	defer releaseGlass()
	p := &glassPage{}
	now := time.Unix(0, 0)
	a := animated()
	p.upload(a, now, true)
	base, ok := gg.LookupImage(p.src)
	if !ok || &base.Pix[0] == &p.view.Pix[0] {
		t.Fatal("ownership")
	}
	old := bytes.Clone(base.Pix)
	p.upload(a, now.Add(time.Second), true)
	orb, ok := gg.LookupImage(p.orb)
	if !ok || len(orb.Pix) != orbW*orbH*4 || !bytes.Equal(old, base.Pix) {
		t.Fatal("partial upload")
	}
	for row := range orbH {
		at := p.view.PixOffset(orbX, orbY+row)
		copy(old[at:at+orbW*4], orb.Pix[row*orbW*4:(row+1)*orbW*4])
	}
	if !bytes.Equal(old, p.view.Pix) {
		t.Fatal("overlay mismatch")
	}
	immutable := bytes.Clone(orb.Pix)
	a.Demo = glass.Fixtures(now, 3)
	a.Apply("Apps")
	p.upload(a, now, true)
	if gg.HasImage(orbKey) || !bytes.Equal(immutable, orb.Pix) || a.Phase != "Speaking" {
		t.Fatal("navigation")
	}
	a.Apply("Home")
	a.Reduced = true
	p.upload(a, now, true)
	if gg.HasImage(orbKey) {
		t.Fatal("reduced")
	}
	releaseGlass()
	if gg.HasImage(baseKey) {
		t.Fatal("cleanup")
	}
}
func BenchmarkRegistryTick(b *testing.B) {
	defer releaseGlass()
	p := &glassPage{}
	m := animated()
	now := time.Unix(0, 0)
	p.upload(m, now, true)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		p.upload(m, now, true)
	}
}

func TestGlassVoiceSequence(t *testing.T) {
	m := interaction.New()
	id, _ := m.Begin(interaction.Wake, true, true)
	a := animated()
	now := time.Unix(0, 0)
	p := &glassPage{}
	defer releaseGlass()
	var preparing []byte
	for _, e := range []interaction.Event{interaction.Capture, interaction.Intent, interaction.TTS, interaction.Audio, interaction.Playback, interaction.Drained} {
		if !m.Apply(id, e) {
			t.Fatal(e)
		}
		a.Phase = m.Snapshot().Phase.Label()
		a.Generation = id
		if e == interaction.Intent {
			a.Demo = glass.Fixtures(now, 3)
			a.Apply("Apps")
			if a.Apply("Talk") != "" || a.Status() != "Thinking" {
				t.Fatal("navigation")
			}
			a.Apply("Home")
		}
		p.upload(a, now, true)
		if e == interaction.TTS {
			preparing = bytes.Clone(p.view.Pix)
		}
		if e == interaction.Playback && bytes.Equal(preparing, p.view.Pix) {
			t.Fatal("replying indistinguishable")
		}
	}
	if a.Phase != "" || m.Apply(id, interaction.Playback) {
		t.Fatal("revived")
	}
}
