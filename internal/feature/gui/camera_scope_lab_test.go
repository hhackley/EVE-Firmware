//go:build eve_synthetic

package gui

import (
	"bytes"
	"testing"
	"time"

	gg "github.com/go-gui-org/go-gui/gui"
	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/terminal"
)

func TestCameraScopeWithdrawalAndImmutablePublication(t *testing.T) {
	var p glassPage
	defer releaseGlass()
	defer labVideo.Close(0)
	m := glass.Model{Page: "cameras", Management: terminal.Snapshot{State: terminal.Connected, Config: terminal.Config{Room: "Entry"}}}
	m.SyncVideo(labVideo, true)
	m.Apply("camera/1")
	m.Apply("watch")
	m.SyncVideo(labVideo, true)
	m.SyncVideo(labVideo, true)
	if m.Viewer.Token == 0 {
		t.Fatal("fixture failed to open")
	}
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
	if p.view != nil || gg.HasImage(baseKey) || !p.videoInvalidated.Load() || p.generation.Load() != 1 ||
		!bytes.Equal(published.Pix, saved) || !bytes.Equal(mutable, make([]byte, len(mutable))) ||
		labVideo.Poll(m.Viewer.Token) == "Viewing" {
		t.Fatal("scope change failed to clear or fence protected presentation")
	}
	before := m.Viewer
	m.InvalidateVideo()
	if cameraTouchCurrent(before, m.Viewer) {
		t.Fatal("obsolete touch callback admitted")
	}
	m.SyncVideo(labVideo, true)
	if m.Viewer.Token != 0 || m.Nav.Depth != 0 {
		t.Fatal("reconnected without an explicit choice")
	}
}

func TestCameraHiddenPresentation(t *testing.T) {
	var m glass.Model
	m.Page = "Apps"
	m.SyncVideo(labVideo, true)
	updated := m
	updated.Viewer.List[0].Available = false
	updated.Viewer.Frame++
	if !samePresentation(m, updated) {
		t.Fatal("hidden camera update caused publication")
	}
	m.Page, updated.Page = "cameras", "cameras"
	if samePresentation(m, updated) {
		t.Fatal("camera route missed a state update")
	}
}
