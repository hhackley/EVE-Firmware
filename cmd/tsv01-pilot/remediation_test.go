//go:build linux && tsv01_pilot && payload && eve_synthetic && !eve_glass_primary

package main

import (
	"crypto/sha256"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/libcountertop/pkg/display/shell"
)

func TestColdRoutes(t *testing.T) {
	sh := shell.New()
	openGlass(sh)
	p := sh.Top().(*page)
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	p.model.Demo = glass.Fixtures(now, 0)
	p.model.ObserveDay(pilotDay(now), now)
	want := map[string]string{
		"Home":         "a2a500d4e0ad22b89d3aa06bc9e1f33058c24bbe3fda6db3b0f97b8007a9835b",
		"weather":      "58774d6ec94148437d89deebb7bfc1bbac901a15ac0b2999cb9c197f8b351686",
		"Apps":         "c48d836dfe03e66fb77b0ad38c9b1b1e48aa9c0213e66ff41afef51a3d82c552",
		"timers":       "74f43985540c3be7f3a6a101b43df52696db8748e4dd8df568b950fdf302f2a9",
		"house":        "512e32b1736e3005a646a1558ef4b7b78a88a7b697b0aeabefc987cad3595b4b",
		"alarms":       "41bdd642cb1e07f92744057f486b00bfcf9b092bf8427b0b3ab62edfc2f45692",
		"Conversation": "28a7ad645c7a5a943f10df24cc73680c3dc34cc520d79e0c8183fa4b02497c6f",
	}
	for _, route := range []string{"Home", "weather", "Apps", "timers", "house", "alarms", "Conversation"} {
		m := p.model
		if route == "house" {
			m.Apply("Apps")
		}
		m.Apply(route)
		if k := keyFor(m, 1280, 800, now); k.route() != route {
			t.Fatal(route, m.Page)
		}
		times := map[string]time.Duration{}
		start := time.Now()
		v := glass.PilotDraw(m, now, nil, &atomic.Bool{}, times)
		elapsed := time.Since(start)
		hash := fmt.Sprintf("%x", sha256.Sum256(v.Pix))
		if hash != want[route] {
			t.Errorf("%s pixels %s", route, hash)
		}
		t.Logf("%s %d us %s %v", route, elapsed.Microseconds(), hash, times)
	}
}

func TestFixtureInvalidation(t *testing.T) {
	sh := shell.New()
	openGlass(sh)
	p := sh.Top().(*page)
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	for _, route := range []string{"weather", "timers", "alarms", "house"} {
		m := p.model
		m.Apply("Apps")
		m.Apply(route)
		key := keyFor(m, 1280, 800, now)
		if key.route() != route || key != keyFor(m, 1280, 800, now.Add(time.Minute)) {
			t.Fatal("unnecessary redraw", route)
		}
		if route == "weather" && key == keyFor(m, 1280, 800, now.Add(24*time.Hour)) {
			t.Fatal("stale high/low")
		}
		m.House.Restricted = true
		if key == keyFor(m, 1280, 800, now) {
			t.Fatal("privacy key", route)
		}
	}
}
