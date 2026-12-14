//go:build eve_synthetic

package gui

import (
	"bytes"
	"strconv"
	"testing"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/terminal"
	"github.com/ygelfand/libcountertop/pkg/display/lockview"
	nativeshell "github.com/ygelfand/libcountertop/pkg/display/shell"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

func TestNativeAdministrationPublication(t *testing.T) {
	defer releaseGlass()
	for _, portrait := range []bool{false, true} {
		now := time.Unix(0, 0)
		var p glassPage
		owner := management{client: &terminal.Client{}}
		p.videoOwner = owner.client
		snapshot := terminal.Snapshot{State: terminal.Connected}
		base := owner.sample(snapshot)
		base.Portrait, base.Admin.Enabled = portrait, true
		base.Apply("Apps")
		base.Apply("admin")
		p.model = base
		p.upload(base, now, true)
		published, ok := gg.LookupImage(p.src)
		if !ok {
			t.Fatal("missing registry frame")
		}
		frame := bytes.Clone(published.Pix)
		mutable := p.view.Pix
		for i, next := range []terminal.Snapshot{
			{State: terminal.Connected, Config: terminal.Config{Name: "Fixture", Room: "Sample room", Revision: 5}},
			{State: terminal.Revoked},
			{State: terminal.Reconnecting},
			{State: terminal.Connected, Config: terminal.Config{Name: "New fixture", Room: "Different room", Revision: 8}},
		} {
			if i == 3 {
				owner.client = &terminal.Client{}
			}
			p.checkHouseholdScope(next, owner.client)
			current := base
			current.Management = owner.sample(next).Management
			if !samePresentation(base, current) {
				t.Fatal("protected metadata alone invalidated presentation")
			}
			current.Nav = glass.Navigation{Stack: [8]string{"Device information"}, Depth: 1, Sheet: "Confirm simulation"}
			p.upload(current, now, true)
			if !bytes.Equal(frame, p.view.Pix) || p.last.Nav != (glass.Navigation{}) || p.last.Management.Config != (terminal.Config{}) {
				t.Fatal("metadata or retained administrative route entered publication")
			}
		}
		generation := p.generation.Load()
		p.suspendHouse()
		if gg.HasImage(baseKey) || p.view != nil || p.last != (glass.Model{}) || p.generation.Load() == generation ||
			!bytes.Equal(mutable, make([]byte, len(mutable))) || !bytes.Equal(frame, published.Pix) {
			t.Fatal("suspension failed to drop publication, clear mutable pixels or fence callbacks")
		}
		p.model.Apply("Device information")
		p.upload(p.model, now, true)
		if !bytes.Equal(frame, p.view.Pix) {
			t.Fatal("resuming restored protected detail")
		}
	}
}

func TestNativeAdministrationPINIsolation(t *testing.T) {
	sh := nativeshell.New()
	pin := strconv.Itoa(100000 + time.Now().Nanosecond()%800000)
	stored := schema.Lock{PIN: pin}
	gate := lockview.New(lockview.Options{
		Shell: sh,
		Read:  func() schema.Lock { return stored },
		Save:  func(v schema.Lock) error { stored = v; return nil },
	})
	cancelled, admitted := &nativeshell.Page{Title: "Cancelled"}, &nativeshell.Page{Title: "Admitted"}
	sh.OpenSettings(cancelled)
	gate.Enter(pin + "0")
	if _, prompt := sh.Top().(*lockview.Prompt); !prompt {
		t.Fatal("failed PIN opened native settings")
	}
	sh.Pop()
	if sh.Top() != nil {
		t.Fatal("cancelled prompt left a native settings page")
	}
	m := glass.Model{Page: "Apps"}
	m.Admin.Enabled = true
	m.Apply("admin")
	sh.OpenSettings(admitted)
	gate.Enter(pin)
	if sh.Top() != admitted {
		t.Fatal("native admission failed or restored the obsolete action")
	}
	for _, action := range []string{"About LANovo", "Device information", "Maintenance", "Confirm simulation", "Device settings"} {
		if m.Apply(action) != "" || m.Page != "admin" || m.Nav != (glass.Navigation{}) {
			t.Fatalf("native success admitted a Glass action %q", action)
		}
	}
}
