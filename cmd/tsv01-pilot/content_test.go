//go:build linux && payload && eve_native && tsv01_pilot && !eve_glass_primary

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/terminal"
)

func TestSoftformContentInteraction(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		t.Run(fmt.Sprint(portrait), func(t *testing.T) {
			now := time.Now()
			p := &page{wall: func() time.Time { return now }}
			m := &p.model
			m.Portrait, m.Prefs.Native = portrait, true
			paint := func() *screen {
				v := glass.PilotDrawLayered(*m, now, nil, new(atomic.Bool), nil)
				if !v.Soft || len(v.Pix) != 0 {
					t.Fatal("content did not use the layered renderer")
				}
				f := &screen{frameKey: keyFor(*m, v.Rect.Dx(), v.Rect.Dy(), now), view: v}
				p.current = f
				p.updateViewport(f)
				return f
			}

			m.OpenHouseApp("browser")
			var rows []glass.AppContent
			for i := range 23 {
				rows = append(rows, glass.AppContent{ID: fmt.Sprint(i), Name: "Synthetic shared article", Status: "Article text"})
			}
			m.HouseApps.Inbox = &rows
			library := paint()
			v := &p.viewport
			_, end := v.source.VisibleBands(0)
			sink := new(nativeSink)
			sub := submission{Sink: sink}
			draw := func() {
				t.Helper()
				if _, _, err := sub.composeViewport(v, library.width, library.height, library.view.Rect.Size(), nil, nil); err != nil {
					t.Fatal(err)
				}
			}
			for i := 0; i <= end; i++ {
				v.ready = viewportBand{tile: glass.PilotViewportBand(v.source, i), index: i, key: v.source.BandKey(i)}
				draw()
			}
			before := sink.uploaded
			if !p.canScrollViewport() || !v.move(147, now) {
				t.Fatal("could not drag the Reader library")
			}
			draw()
			if sink.uploaded != before {
				t.Fatal("cached Reader movement uploaded texture data")
			}
			v.displayed = v.offset
			id, bounds := v.hit(v.source.Bounds.Min.Add(image.Pt(28, 3)))
			if id != "content/2" || bounds.Min.Y != v.source.Bounds.Min.Y {
				t.Fatalf("clipped Reader row %q at %v", id, bounds)
			}
			if effect := m.Apply(id); effect != "app/content/2" {
				t.Fatal(effect)
			}
			paint()
			m.Apply("Back")
			paint()
			if v.offset != 147 {
				t.Fatal("Back lost library scroll position")
			}

			m.Apply(id)
			m.HouseApps.Detail = &glass.AppReply{AppContent: rows[2]}
			for range 25 {
				m.HouseApps.Detail.Paragraphs = append(m.HouseApps.Detail.Paragraphs, strings.Repeat("A long paragraph of synthetic sample text, including café and punctuation. ", 4))
			}
			pages := 0
			for range 80 {
				f := paint()
				a := releaseAction(f, "", image.Pt(460, 542), image.Pt(460, 428))
				if a == "" {
					break
				}
				if a != fmt.Sprintf("reader-page/%d", pages+1) {
					t.Fatal(a)
				}
				m.Apply(a)
				pages++
			}
			last := paint().view
			if pages < 2 || last.ContentSwipe(-1) != "" || last.ContentSwipe(1) == "" {
				t.Fatal("Reader did not stop at the last page")
			}
			m.Portrait = !portrait
			paint()
			if m.HouseApps.StepPage != pages {
				t.Fatal("rotation erased the session page number")
			}
			m.Apply("Remove shared page")
			paint()
			if len(v.source.Overlays) != 1 {
				t.Fatal("removal sheet left background controls active")
			}
			m.Apply("Back")
			if m.Nav.Sheet != "" || m.HouseApps.Detail == nil {
				t.Fatal("Keep changed the article")
			}
			m.Apply("Remove shared page")
			if effect := m.Apply("Confirm removal"); effect != "app/remove-content/2" {
				t.Fatal(effect)
			}
			new(kitchenApps).apply(m, appResult{request: "remove-content", id: "2", ok: true})
			if m.HouseAppRoute() != "" || m.HouseApps.Detail != nil || len(*m.HouseApps.Inbox) != len(rows)-1 {
				t.Fatal("accepted removal did not restore the updated library")
			}

			m.OpenHouseApp("recipes")
			m.Apply("content/stew")
			m.HouseApps.Detail = &glass.AppReply{AppContent: glass.AppContent{
				ID: "stew", Status: "Recipe", Name: "Synthetic stew",
				Ingredients: []string{"1½ cups lentils", "1/4 tsp salt"},
				Steps:       []string{strings.Repeat("Stir gently and leave the lid partly open. ", 80), "Serve warm."},
			}}
			m.Apply("Scale more")
			if m.HouseApps.Scale != 3 {
				t.Fatal("ingredient scaling not retained")
			}
			m.Apply("Cooking")
			f := paint()
			if !p.canScrollViewport() || f.view.Viewport().MaxOffset == 0 {
				t.Fatal("the long cooking instruction cannot scroll")
			}
			timer := image.Pt(1098, 310)
			if m.Portrait {
				timer = image.Pt(178, 996)
			}
			if action, _ := v.hit(timer); action != "Recipe timer" {
				t.Fatalf("timer target at %v = %q", timer, action)
			}
			panel := &nativePanel{clockFile: t.TempDir() + "/clock.json"}
			panel.apply(p, "Recipe timer")
			if len(panel.clocks) != 1 || panel.clocks[0].item.Total != 300 || m.HouseApps.Status != "5 minute timer started" {
				t.Fatal("cooking timer failed")
			}
			m.Apply("Next step")
			paint()
			if v.offset != 0 || m.ApplyDisplayVoice("recipe-next") {
				t.Fatal("last cooking step did not stop")
			}
			m.Apply("Finish cooking")
			if m.HouseAppRoute() != "content/stew" || m.HouseApps.Scale != 3 {
				t.Fatal("finishing did not restore the recipe and its scale")
			}
		})
	}
}

func TestContentNavigationCancelsSlowFetch(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	started, cancelled := make(chan struct{}, 2), make(chan struct{}, 2)
	n := &nativePanel{}
	n.home.ctx = ctx
	n.apps.client = appFixture(func(ctx context.Context, action, id, item string, value int) ([]byte, error) {
		if action != "content" {
			return nil, terminal.Invalid
		}
		started <- struct{}{}
		<-ctx.Done()
		cancelled <- struct{}{}
		return nil, ctx.Err()
	})
	p := &page{}
	p.model.Prefs.Native = true
	p.model.Management.State = terminal.Connected
	p.model.OpenHouseApp("browser")
	for _, exit := range []string{"Back", "Home"} {
		n.apply(p, "content/test")
		select {
		case <-started:
		case <-ctx.Done():
			t.Fatal("mock content request did not start")
		}
		n.apply(p, exit)
		if p.model.HouseAppRoute() != "" || n.apps.pending != nil {
			t.Fatalf("%s was blocked by an outstanding content request", exit)
		}
		select {
		case <-cancelled:
		case <-ctx.Done():
			t.Fatal("obsolete content request was not cancelled")
		}
	}
}

func TestFeaturedRecipePhotoLoadsInBackground(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 1200, 800))); err != nil {
		t.Fatal(err)
	}
	started, release, ready := make(chan struct{}), make(chan struct{}), make(chan struct{})
	apps := kitchenApps{
		client: appFixture(func(ctx context.Context, action, id, item string, value int) ([]byte, error) {
			if action != "content" || id != "soup" {
				return nil, terminal.Invalid
			}
			close(started)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-release:
				return json.Marshal(glass.AppContent{ID: id, Status: "Recipe", Image: pngData.Bytes()})
			}
		}),
		changed: func() { close(ready) },
	}
	m := glass.Model{Prefs: glass.Preferences{Native: true}}
	m.OpenHouseApp("recipes")
	m.HouseApps.Inbox = &[]glass.AppContent{{ID: "soup", Name: "Synthetic soup", Status: "Recipe"}}
	apps.updateContentPreview(ctx, &m, time.Now())
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("preview request did not start")
	}
	if m.HouseApps.Preview != nil || apps.pending != nil {
		t.Fatal("background preview blocked the app request channel")
	}
	close(release)
	select {
	case <-ready:
	case <-ctx.Done():
		t.Fatal("preview was not prepared")
	}
	apps.updateContentPreview(ctx, &m, time.Now())
	if photo := m.HouseApps.Preview; photo == nil || photo.Image == nil || photo.Image.Bounds().Dx() != 704 {
		t.Fatal("resized preview was not published")
	}
	if apps.preview != nil {
		t.Fatal("a cached image was requested again")
	}
}
