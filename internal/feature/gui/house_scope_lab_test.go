//go:build eve_synthetic

package gui

import (
	"bytes"
	"testing"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/house"
	"github.com/ygelfand/LANovo/internal/terminal"
)

func TestSmartHomeScopeAndPublication(t *testing.T) {
	var p glassPage
	defer releaseGlass()
	src := house.Fixture()
	p.unsubscribe = src.Subscribe(p.catalog.Store)
	m := glass.Model{Management: terminal.Snapshot{State: terminal.Connected, Config: terminal.Config{Room: "Studio", Revision: 1}}}
	m.ObserveHouse(p.catalog.Load(), false)
	m.Apply("house")
	m.Apply("Lighting")
	m.Apply("device/light.desk")
	m.Apply("set/0/0")
	p.upload(m, time.Time{}, true)
	published, ok := gg.LookupImage(p.src)
	if !ok {
		t.Fatal("missing first frame")
	}
	original := bytes.Clone(published.Pix)
	before := m
	src.Change(func(l *house.Lab) { l.Rows[0].Visible = false })
	if houseTouchCurrent(before.House, m.House, p.catalog.Load()) {
		t.Fatal("old callbacks remain valid")
	}
	m.ObserveHouse(p.catalog.Load(), false)
	p.upload(m, time.Time{}, true)
	replacement, ok := gg.LookupImage(p.src)
	if !ok || !bytes.Equal(original, published.Pix) || bytes.Equal(original, replacement.Pix) ||
		m.Nav.Depth != 0 || m.House.Request.ID != "" || !m.House.Restricted {
		t.Fatal("projection replacement or frame ownership")
	}
	reassigned := m.Management
	reassigned.Config.Room = "Hall"
	if sameHouseScope(m.Management, reassigned) {
		t.Fatal("room change retained scope")
	}
	reassigned = m.Management
	reassigned.State = terminal.Offline
	if sameHouseScope(m.Management, reassigned) {
		t.Fatal("connection loss retained scope")
	}
	p.suspendHouse()
	if p.catalog.Load() != nil || p.view != nil || gg.HasImage(baseKey) || !p.houseHidden.Load() {
		t.Fatal("hide retained a projection")
	}
	src.Refresh()
	if p.catalog.Load() != nil {
		t.Fatal("hidden callback restored old projection")
	}
}
