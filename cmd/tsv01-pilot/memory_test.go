//go:build linux && payload && eve_native && tsv01_pilot && !eve_glass_primary

package main

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
)

func TestSoftformMemoryManagement(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		p := &page{model: glass.Model{Page: "Apps", Portrait: portrait, Prefs: glass.Preferences{Native: true, Enabled: true}}}
		m := &p.model
		m.Apply("memory")
		if m.HouseAppLoad() != "app/memory-list" {
			t.Fatal("missing list request")
		}
		m.HouseApps.Reply = &glass.AppReply{MemoryItems: []glass.AppMemory{
			{ID: "fixture", Version: "original", Category: "fact", Content: "Stanley is our dog.", Source: "A shared conversation in Kitchen", Updated: "2026-12-19"},
		}}
		f := testSoftPane(t, p, time.Now())
		if f.view.Viewport().Bands != 1 {
			t.Fatal("memory list does not use the cached viewport")
		}
		m.Apply("Memory search")
		f = testSoftPane(t, p, time.Now())
		for _, action := range []string{"key/d", "key/o", "key/g"} {
			if !p.accept(f, action) {
				t.Fatal("keyboard missed a queued tap")
			}
			m.Apply(action)
		}
		if m.Apply("Send") != "app/memory-list" {
			t.Fatal("search did not request shared memories")
		}
		if q, _ := m.MemoryRequest("memory-list"); q != "dog" {
			t.Fatal("wrong search query")
		}
		m.FinishMemory("memory-list", "dog", m.HouseApps.Reply)
		m.Apply("memory/fixture")
		testSoftPane(t, p, time.Now())
		if !testPaneAction(&p.viewport, "Memory forget").Empty() {
			t.Fatal("unauthorized terminal exposed a mutation")
		}
		m.HouseApps.Reply.Controls = []string{"memory-edit", "memory-forget"}
		m.Apply("Memory edit")
		m.Apply("Clear")
		m.Apply("key/s")
		if m.Apply("Send") != "app/memory-edit" {
			t.Fatal("missing correction request")
		}
		raw, ok := m.MemoryRequest("memory-edit")
		var change map[string]string
		if !ok || json.Unmarshal([]byte(raw), &change) != nil || change["version"] != "original" || change["content"] != "s" {
			t.Fatal("invalid versioned correction")
		}
		m.Apply("Back")
		m.Apply("Memory forget")
		testSoftPane(t, p, time.Now())
		if testPaneAction(&p.viewport, "Forget memory").Empty() || m.Apply("Forget memory") != "app/memory-forget" {
			t.Fatal("forget confirmation missing")
		}
		m.FinishMemory("memory-forget", "", &glass.AppReply{})
		if m.HouseAppRoute() != "" || m.HouseApps.Status != "Memory forgotten" {
			t.Fatal("write receipt did not clear stale selection")
		}
	}
}
