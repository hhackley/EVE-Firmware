//go:build linux && tsv01_pilot && payload && eve_synthetic && !eve_glass_primary

package main

import (
	"crypto/sha256"
	"testing"
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/libcountertop/pkg/display/shell"
)

func BenchmarkRouteDraw(b *testing.B) {
	sh := shell.New()
	openGlass(sh)
	m := sh.Top().(*page).model
	now := time.Date(2026, 12, 15, 13, 24, 0, 0, time.UTC)
	m.Demo = glass.Fixtures(now, 0)
	var v glass.View
	for i := 0; i < b.N; i++ {
		for _, a := range []string{"Home", "Apps", "Conversation", "Settings"} {
			m.Apply(a)
			start := time.Now()
			v.Draw(m, now)
			b.ReportMetric(float64(time.Since(start).Microseconds()), a+"-last-us")
			if i == 0 {
				b.Logf("%s %x", a, sha256.Sum256(v.Pix))
			}
		}
	}
}

func BenchmarkPilotOrbCPU(b *testing.B) {
	sh := shell.New()
	openGlass(sh)
	m := sh.Top().(*page).model
	t := time.Now()
	glass.Render(m, t)
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		if m.PilotOrbFrame(t.Add(time.Duration(i)*time.Second/30)) == nil {
			b.Fatal("missing orb")
		}
	}
}

func BenchmarkPilotOrbBatch(b *testing.B) {
	sh := shell.New()
	openGlass(sh)
	p := sh.Top().(*page)
	t := time.Now()
	glass.Render(p.model, t)
	p.orb = p.model.PilotOrbAtlas(t)
	s := submission{Sink: &sink{}, sh: sh}
	q, r := make([]float32, 36), make([]uint32, 40)
	s.compose(p, t, q, r)
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		if _, _, e := s.compose(p, t.Add(time.Duration(i)*time.Second/30), q, r); e != nil {
			b.Fatal(e)
		}
	}
}
