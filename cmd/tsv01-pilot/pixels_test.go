//go:build linux && tsv01_pilot && payload && eve_synthetic && !eve_glass_primary

package main

import (
	"crypto/sha256"
	"fmt"
	"testing"
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/libcountertop/pkg/display/shell"
)

func TestPilotPixels(t *testing.T) {
	// P3F fixture digests, landscape followed by portrait.
	want := []string{"24b9569c98133e8a31e23b66edf0d3c2add0264d309d074e19435f0c655d3171",
		"75f371ef86da88e239e19cc244ffd62f8dc784b86d392c5246807d0cde28c9ae",
		"5f8a7da7739c96d7c3518cb8b7b3c3b6ec74206c710c693f5b46bf55dbdb6450",
		"812cb290581b583555f39fd352c558bbf4caceaf4174d659834b75f116a53fb7",
		"9adfce1614d617815511006e3a0b22a591989b91dfc99d4447e0364d17044a20",
		"de61705163d5ec512764d3c32e669de04c2c74d8a9e4adc6b4a52f264b9c7692",
		"ff681754f7586e37f1659910d4a5967d133873f2a835f9aaadea0240fd08c868",
		"5439f8b1865681a59de5e302e7b13faf13fefec7131a3638873a7490baccd2e8",
	}
	sh := shell.New()
	openGlass(sh)
	m := sh.Top().(*page).model
	now := time.Date(2026, 12, 15, 13, 24, 0, 0, time.UTC)
	m.Demo = glass.Fixtures(now, 0)
	for _, m.Portrait = range []bool{false, true} {
		for _, a := range []string{"Home", "Apps", "Conversation", "Settings"} {
			m.Apply(a)
			v := glass.Render(m, now)
			if got := fmt.Sprintf("%x", sha256.Sum256(v.Pix)); got != want[0] {
				t.Errorf("%s portrait=%t got %s", a, m.Portrait, got)
			}
			want = want[1:]
		}
	}
}
