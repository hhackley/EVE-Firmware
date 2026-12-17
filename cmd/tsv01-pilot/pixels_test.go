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
	// P3F visual review fixture digests, landscape followed by portrait.
	want := []string{"7037cdfa60dbc76632a47330cc9ee2806b5287f29c380587d204f5b8ededddc5",
		"944ec43d58fc934bc098e1d184dbc14537e552b9ded3f6cd70078fbf30d40e0e",
		"5f8a7da7739c96d7c3518cb8b7b3c3b6ec74206c710c693f5b46bf55dbdb6450",
		"812cb290581b583555f39fd352c558bbf4caceaf4174d659834b75f116a53fb7",
		"5859167f77169c2339e618ab65f943eba83e46ccb25cc989c650b1ffb99e5a9b",
		"e753c9be4cf128ba4390aa5bbc578e1c9da887a609e54f528faf2e3f9e34bb04",
		"ff681754f7586e37f1659910d4a5967d133873f2a835f9aaadea0240fd08c868",
		"5439f8b1865681a59de5e302e7b13faf13fefec7131a3638873a7490baccd2e8",
	}
	sh := shell.New()
	openGlass(sh)
	m := sh.Top().(*page).model
	m.Day = nil // Keep the original no-daily-data fixture for this regression.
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
