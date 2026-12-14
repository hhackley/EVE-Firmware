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

func TestLitterHiddenPresentationAndStaleTouch(t *testing.T) {
	l := house.LitterFixture()
	var initial, updated glass.Model
	initial.ObserveHouse(l.Discover(), false)
	l.Change(func(l *house.Lab) { l.Rows[1].Device.Reading = "Near capacity" })
	updated.ObserveHouse(l.Discover(), false)
	initial.Page, updated.Page = "Apps", "Apps"
	if !samePresentation(initial, updated) {
		t.Fatal("hidden appliance update invalidates launcher")
	}
	initial.Page, updated.Page = "litter", "litter"
	if samePresentation(initial, updated) || houseTouchCurrent(initial.House, updated.House, updated.House.Catalog) {
		t.Fatal("changed appliance frame accepted an obsolete touch")
	}
}

func TestLitterScopeAndImmutablePublication(t *testing.T) {
	var p glassPage
	defer releaseGlass()
	m := glass.Model{Page: "litter", Management: terminal.Snapshot{State: terminal.Connected, Config: terminal.Config{Room: "Utility"}}}
	m.ObserveHouse(house.LitterFixture().Discover(), false)
	p.catalog.Store(m.House.Catalog)
	p.model = m
	p.scope = m.Management
	p.upload(m, time.Unix(0, 0), true)
	published, ok := gg.LookupImage(p.src)
	if !ok {
		t.Fatal("missing immutable publication")
	}
	saved := bytes.Clone(published.Pix)
	mutable := p.view.Pix
	changed := m.Management
	changed.Config.Room = "Studio"
	p.checkHouseholdScope(changed, nil)
	if p.view != nil || gg.HasImage(baseKey) || p.generation.Load() != 1 ||
		p.model.House.Catalog != restrictedHouse ||
		!bytes.Equal(published.Pix, saved) || !bytes.Equal(mutable, make([]byte, len(mutable))) {
		t.Fatal("room reassignment failed to withdraw protected presentation")
	}
}
