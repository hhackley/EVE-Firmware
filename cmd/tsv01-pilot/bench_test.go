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
