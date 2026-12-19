//go:build linux && tsv01_pilot && payload && eve_native && !eve_glass_primary

package main

import (
	"context"
	"fmt"
	"image"
	"os"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/terminal"
)

func TestKitchenMusicPortraitLandscape(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		t.Run(fmt.Sprint(portrait), func(t *testing.T) {
			m := glass.Model{Portrait: portrait}
			m.Prefs.Native = true
			m.OpenHouseApp("media")
			m.HouseApps.Player = "kitchen"
			m.HouseApps.Reply = &glass.AppReply{Players: []glass.AppPlayer{
				{AppSource: glass.AppSource{ID: "kitchen", Name: "Kitchen"}, MusicAssistant: true,
					State: "playing", Title: "Fixture track", Artist: "Fixture artist",
					Album: "Fixture album", Position: 25, Duration: 210, Volume: 42,
					Controls: []string{"browse", "queue", "pause", "volume", "seek", "repeat", "shuffle"}},
				{AppSource: glass.AppSource{ID: "ha-player", Name: "Den"}, State: "paused",
					Controls: []string{"play"}, Volume: -1},
			}}
			w, h := glass.W, glass.H
			if portrait {
				w, h = h, w
			}
			y := 151 + (h-glass.H)/5
			tap := func(x, y int, want string) {
				t.Helper()
				view := glass.PilotDraw(m, time.Now(), nil, new(atomic.Bool), nil)
				if got := view.Tap(x, y); got != want {
					t.Fatalf("tap %d,%d on %q returned %q, want %q", x, y, m.HouseAppRoute(), got, want)
				}
			}
			apply := func(action, want string) {
				t.Helper()
				if got := m.Apply(action); got != want {
					t.Fatalf("%q dispatched %q, want %q", action, got, want)
				}
			}
			x, top, c, baseline := 269, 100, 979, 191
			if portrait {
				x, top, c, baseline = 24, 246, 400, 730
			}
			prefix := "app/music-control/kitchen/"
			tap(w-180, h-67, prefix+"pause/0")
			tap(95, h-70, "Music playing")
			apply("Music playing", "")
			tap(c, baseline+318, prefix+"pause/0")
			tap(c, baseline+208, prefix+"seek/105")
			tap(c-11, baseline+422, prefix+"volume/50")
			tap(c-204, baseline+318, prefix+"shuffle/1")
			tap(c+204, baseline+318, prefix+"repeat/1")
			apply("shelf/1", "app/music-browse/kitchen/shelf://playlists")
			m.HouseApps.MusicList = &glass.AppReply{MusicItems: []glass.MusicItem{{ID: "library://playlist/2", Name: "Mix", Kind: "playlist"}}}
			tap(x+110, top+120, "music-item/0")
			apply("music-item/0", "app/music-browse/kitchen/library://playlist/2")
			tracks := &glass.AppReply{MusicItems: []glass.MusicItem{{ID: "library://track/1", Name: "Fixture track", Kind: "track"}}}
			m.HouseApps.MusicList = tracks
			tap(w-310, top+40, "app/music-enqueue/kitchen/0/library://playlist/2")
			tap(w-72, top+110, "app/music-enqueue/kitchen/2/library://track/1")
			tap(w-480, 52, "Music search")
			apply("Music search", "")
			apply("key/a", "")
			apply("Send", "app/music-search/kitchen/a")
			m.HouseApps.MusicList = tracks
			tap(x+180, top+113, "music-item/0")
			apply("music-item/0", "")
			pickX, pickY := 971, 346
			if portrait {
				pickX, pickY = 400, 862
			}
			for i := range 3 {
				tap(pickX, pickY+i*79, fmt.Sprintf("app/music-enqueue/kitchen/%d/library://track/1", i))
			}
			apply("Back", "app/music-search/kitchen/a")
			tap(w-335, 52, "Music queue")
			apply("Music queue", "app/music-queue/kitchen")
			m.HouseApps.MusicList = &glass.AppReply{MusicItems: []glass.MusicItem{{Kind: "queue", ID: "abc", Name: "Song"}}}
			tap(w-72, top+114, "app/music-remove/kitchen/abc")
			apply("music-item/0", "app/music-jump/kitchen/abc")
			apply("shelf/6", "app/music-browse/kitchen/radio")
			apply("Home", "")
			if m.Page != "" {
				t.Fatal("Home could not leave Music")
			}
			m.OpenHouseApp("media")
			apply("Destinations", "")
			apply("player/ha-player", "")
			tap(w/2+8, y+365, "app/media-control/ha-player/play/0")
		})
	}
}

func TestKitchenMusicCommandsPreemptPollingWithoutMicrophone(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	polling, canceled := make(chan struct{}), make(chan struct{})
	command := make(chan string, 1)
	native := &kitchenMusic{}
	native.joined.Store(true)
	client := appFixture(func(ctx context.Context, action, id, item string, value int) ([]byte, error) {
		switch action {
		case "media":
			return []byte(`{"Players":[{"ID":"ha","Name":"HA media player"}]}`), nil
		case "music-state":
			close(polling)
			<-ctx.Done()
			close(canceled)
			return nil, ctx.Err()
		case "music-control":
			command <- fmt.Sprintf("%s/%s/%d", id, item, value)
			return []byte(`{"Accepted":true}`), nil
		}
		return nil, fmt.Errorf("unexpected %s", action)
	})
	apps := &kitchenApps{client: client, nativeMusic: native}
	m := &glass.Model{Muted: true}
	m.Prefs.Native = true
	m.Management.State = terminal.Connected
	m.OpenHouseApp("media")
	m.HouseApps.Player = "kitchen"
	apps.request(ctx, m, "app/media")
	select {
	case <-ctx.Done():
		t.Fatal("player poll did not start")
	case <-polling:
	}
	apps.request(ctx, m, "app/music-control/kitchen/pause/0")
	select {
	case <-ctx.Done():
		t.Fatal("the command did not interrupt polling")
	case <-canceled:
	}
	select {
	case got := <-command:
		if got != "kitchen/pause/0" {
			t.Fatal(got)
		}
	case <-ctx.Done():
		t.Fatal("playback command was blocked with the microphone muted")
	}
}

func TestIdleKitchenToQueue(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	m := &glass.Model{}
	m.Prefs.Native = true
	m.Management.State = terminal.Connected
	m.OpenHouseApp("media")
	apps := kitchenApps{nativeMusic: &kitchenMusic{}}
	apps.nativeMusic.joined.Store(true)
	var playing atomic.Bool
	commands := make(chan string, 8)
	apps.client = appFixture(func(ctx context.Context, op, id, item string, value int) ([]byte, error) {
		switch op {
		case "media":
			return []byte("{}"), nil
		case "music-state":
			title := ""
			if playing.Load() {
				title = "Song"
			}
			return []byte(fmt.Sprintf(`{"Players":[{"ID":"kitchen","Name":"Kitchen","MusicAssistant":true,"Title":"%s","Controls":["browse","queue","pause"]}]}`, title)), nil
		case "music-browse", "music-search":
			if item == "home" || item == "shelf://playlists" {
				return []byte(`{"MusicItems":[{"Kind":"playlist","ID":"library://playlist/42","Name":"Evening","ArtKey":"thumb.signed"}]}`), nil
			}
			return []byte(`{"MusicItems":[{"Kind":"track","ID":"library://track/1","Name":"Song"}]}`), nil
		case "music-art":
			return os.ReadFile("../../internal/ui/visual/thumbs/aurora.jpg")
		case "music-queue":
			return []byte(`{"MusicItems":[{"Kind":"queue","ID":"one","Current":true},{"Kind":"queue","ID":"two"}]}`), nil
		case "music-enqueue", "music-remove", "music-control":
			commands <- fmt.Sprintf("%s/%s/%d", op, item, value)
			if op == "music-enqueue" && value == 0 {
				playing.Store(true)
			}
			return []byte(`{"Accepted":true}`), nil
		}
		return nil, fmt.Errorf("unexpected %s", op)
	})
	apps.open(ctx, m)
	drain := func() {
		t.Helper()
		for ctx.Err() == nil {
			apps.update(ctx, m, time.Now(), true)
			if apps.pending == nil && apps.artwork == nil {
				return
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatal("request timed out")
	}
	act := func(action string) {
		t.Helper()
		if effect := m.Apply(action); effect != "" {
			apps.request(ctx, m, effect)
		}
		drain()
	}
	drain()
	if m.HouseApps.MusicList == nil || m.HouseApps.MusicList.MusicItems[0].Image == nil {
		t.Fatal("idle catalog artwork")
	}
	act("shelf/1")
	act("music-item/0")
	act("app/music-enqueue/kitchen/0/library://playlist/42")
	if m.HouseAppRoute() != "Music playing" || m.MusicOutput().Title != "Song" {
		t.Fatal("did not open player")
	}
	act("Music search")
	act("key/s")
	act("Send")
	act("music-item/0")
	act("app/music-enqueue/kitchen/0/library://track/1")
	act("Back")
	act("app/music-enqueue/kitchen/2/library://track/1")
	if m.HouseAppRoute() != "Music results/s" || m.HouseApps.MusicList == nil {
		t.Fatal("add lost search")
	}
	act("Music queue")
	act("app/music-remove/kitchen/two")
	act("Home")
	apps.open(ctx, m)
	for _, want := range []string{"music-enqueue/library://playlist/42/0", "music-enqueue/library://track/1/0", "music-enqueue/library://track/1/2", "music-remove/two/0"} {
		if len(commands) == 0 || <-commands != want {
			t.Fatal(want)
		}
	}
	if len(commands) != 0 || m.Page != "" {
		t.Fatal("unexpected transport on exit")
	}
}

func playlistFixture(portrait bool) glass.Model {
	m := glass.Model{Page: "media", Portrait: portrait}
	m.Prefs.Native = true
	h := &m.HouseApps
	h.Player = "kitchen"
	h.Reply = &glass.AppReply{Players: []glass.AppPlayer{{AppSource: glass.AppSource{ID: "kitchen", Name: "Kitchen"}, MusicAssistant: true,
		Controls: []string{"browse", "queue"}}}}
	m.Apply("shelf/4")
	h.MusicList = &glass.AppReply{}
	for i := 0; i < 60; i++ {
		h.MusicList.MusicItems = append(h.MusicList.MusicItems,
			glass.MusicItem{ID: strconv.Itoa(i), Kind: "track", Name: "Playlist track", Detail: "Artist"})
	}
	return m
}

func TestPlaylistViewportHitsAndAppearance(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		t.Run(fmt.Sprint(portrait), func(t *testing.T) {
			m := playlistFixture(portrait)
			now := time.Now()
			shell := glass.PilotDrawLayered(m, now, nil, new(atomic.Bool), nil)
			src := shell.Viewport()
			if src == nil {
				t.Fatal("missing viewport")
			}
			v := nativeViewport{source: src}
			if !shell.Soft || len(shell.Pix) != 0 {
				t.Fatal("Music chrome was promoted to a full-screen texture")
			}
			for i := range 6 {
				tile := glass.PilotViewportBand(src, i)
				v.slots[i] = viewportBand{tile: tile, index: i, key: src.BandKey(i)}
			}

			k := keyFor(m, shell.Rect.Dx(), shell.Rect.Dy(), now)
			for range 23 {
				m.ScrollMusic(7)
				v.move(m.MusicPosition(), time.Time{})
				v.displayed = v.offset
				first, _ := m.MusicWindow()
				top := src.Bounds.Min
				bottom := src.Bounds.Max
				item, add := "music-item/"+strconv.Itoa(first), "app/music-enqueue/kitchen/2/"+strconv.Itoa(first)
				if row := src.BandHeight / 2; v.offset%row >= row-7 {
					item, add = "", "" // The offset exposes the gap between cards.
				}
				for _, test := range []struct {
					pt   image.Point
					want string
				}{
					{top.Add(image.Pt(40, 0)), item},
					{image.Pt(bottom.X-49, top.Y), add},
					{top.Add(image.Pt(40, -1)), ""},
					{image.Pt(top.X+40, bottom.Y), ""},
				} {
					a, r := v.hit(test.pt)
					if a != test.want || !r.Empty() && !r.In(src.Bounds) {
						t.Fatalf("hit %v at offset %d = %q %v, want %q", test.pt, v.offset, a, r, test.want)
					}
				}
				if keyFor(m, shell.Rect.Dx(), shell.Rect.Dy(), now) != k {
					t.Fatal("scroll changed the stationary key")
				}
			}
			m.ScrollMusic(999999)
			first, end := m.MusicWindow()
			if end != 60 || first < 48 || m.Nav.MusicRemainder != 0 {
				t.Fatal("bottom clamp")
			}
		})
	}
}

func TestMusicViewportInvalidationAndBudget(t *testing.T) {
	m := playlistFixture(false)
	now := time.Now()
	view := glass.PilotDrawLayered(m, now, nil, new(atomic.Bool), nil)
	src := view.Viewport()
	v := nativeViewport{source: src}
	sink := new(nativeSink)
	s := &submission{Sink: sink}
	// Visit more bands than fit in the helper's reserved pool.
	for i := 0; i < src.Bands; i++ {
		v.offset = min(i*src.BandHeight, src.MaxOffset)
		v.ready = viewportBand{tile: glass.PilotViewportBand(src, i), index: i, key: src.BandKey(i)}
		if _, _, err := s.composeViewport(&v, glass.W, glass.H, view.Rect.Size(), nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	count := 0
	for _, b := range v.slots {
		if b.tile != nil {
			count++
			if len(b.tile.Pix) != 0 {
				t.Fatal("resident GPU band retained its pixel buffer")
			}
		}
	}
	if count != viewportSlots || src.BandBounds(0).Dx()*src.BandHeight*4*count > 9<<20 {
		t.Fatalf("viewport exceeded track texture budget, %d bands", count)
	}
	idx := src.Bands - 1
	last := v.slot(idx)
	if last < 0 {
		t.Fatal("latest band evicted")
	}
	k := keyFor(m, glass.W, glass.H, now)
	updated := *m.HouseApps.MusicList
	updated.MusicItems = append([]glass.MusicItem(nil), updated.MusicItems...)
	updated.MusicItems[len(updated.MusicItems)-1].Image = image.NewRGBA(image.Rect(0, 0, 20, 20))
	m.HouseApps.MusicList = &updated
	v.setSource(m.MusicViewportContent(src))
	if keyFor(m, glass.W, glass.H, now) != k || v.slot(idx) != last || !v.slots[last].stale {
		t.Fatal("artwork invalidated chrome or removed the currently displayed item")
	}
	updated = *m.HouseApps.MusicList
	updated.MusicItems = append([]glass.MusicItem(nil), updated.MusicItems...)
	updated.MusicItems[len(updated.MusicItems)-1].ID = "different"
	m.HouseApps.MusicList = &updated
	v.setSource(m.MusicViewportContent(src))
	if v.slot(idx) >= 0 {
		t.Fatal("stale action remained resident after item changed")
	}
}

func TestMusicViewportLibraryPaging(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		m := playlistFixture(portrait)
		list := m.HouseApps.MusicList
		m.Apply("shelf/1")
		m.HouseApps.MusicList = list
		view := glass.PilotDrawLayered(m, time.Now(), nil, new(atomic.Bool), nil)
		src := view.Viewport()
		columns := 4
		if portrait {
			columns = 2
		}
		v := nativeViewport{source: src}
		v.ready = viewportBand{tile: glass.PilotViewportBand(src, 1), index: 1, key: src.BandKey(1)}
		band := v.ready.tile
		v.slots[0], v.ready = v.ready, viewportBand{}
		// Move into the next artwork row, and leave it partially visible.
		m.ScrollMusic(src.BandHeight + 20)
		v.displayed = m.MusicPosition()
		pt := band.Rect.Min.Sub(image.Pt(0, v.displayed)).Add(image.Pt(80, 30))
		if got, _ := v.hit(pt); got != "music-item/"+strconv.Itoa(columns) {
			t.Fatalf("portrait=%t grid hit %q", portrait, got)
		}
		if !src.Overlays[0].Visible(v.displayed) || !src.Overlays[1].Visible(v.displayed) {
			t.Fatal("pagination controls missing in the middle of the catalog")
		}
		m.ScrollMusic(src.MaxOffset)
		if m.MusicPosition() != src.MaxOffset || src.Overlays[1].Visible(m.MusicPosition()) {
			t.Fatal("last local page is not clamped")
		}
	}
}

func TestPlaylistContinuationKeepsScroll(t *testing.T) {
	m := playlistFixture(false)
	h := &m.HouseApps
	m.Nav.Offset, m.Nav.MusicRemainder = 53, 12
	h.MusicList.NextMusicOffset, h.MusicList.MoreMusic = 60, true
	now := time.Now()
	before := keyFor(m, glass.W, glass.H, now)
	position := m.MusicPosition()
	drawn := glass.PilotDrawLayered(m, now, nil, new(atomic.Bool), nil).Viewport()
	a := new(kitchenApps)
	r := appResult{request: "music-browse", extend: true, ok: true, option: 60, reply: &glass.AppReply{MusicItems: []glass.MusicItem{{Name: "Next page"}}}}
	a.apply(&m, r)
	if len(h.MusicList.MusicItems) != 61 || h.MusicList.MusicItems[60].Name != "Next page" || m.Nav.Offset != 53 || m.Nav.MusicRemainder != 12 {
		t.Fatal("continuation replaced viewport")
	}
	next := m.MusicViewportContent(drawn)
	if keyFor(m, glass.W, glass.H, now) != before || position != m.MusicPosition() ||
		drawn.BandKey(27) != next.BandKey(27) || next.MaxOffset <= drawn.MaxOffset {
		t.Fatal("continuation invalidated chrome or jumped past resident content")
	}
	a.apply(&m, r)
	if len(h.MusicList.MusicItems) != 61 {
		t.Fatal("duplicate continuation")
	}
}

func TestSoftformMusicControls(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		m := playlistFixture(portrait)
		p := &m.HouseApps.Reply.Players[0]
		p.Title, p.Name, p.State, p.Duration, p.Volume = "Fixture Track", "Kitchen", "playing", 200, 42
		p.Controls = []string{"browse", "queue", "pause", "seek", "volume", "shuffle", "repeat"}
		m.HouseApps.Reply.Players = append(m.HouseApps.Reply.Players, glass.AppPlayer{
			AppSource: glass.AppSource{ID: "ha", Name: "Long destination name for the secondary fixture"},
			State:     "paused", Title: "Fixture station", Sources: []string{"Aux"}, Volume: 50, Duration: 150,
			Controls: []string{"play", "stop", "volume", "seek", "source"},
		})
		draw := func() *glass.View {
			return glass.PilotDrawLayered(m, time.Now(), nil, new(atomic.Bool), nil)
		}
		tap := func(x, y int) string {
			t.Helper()
			f := draw()
			source := f.Viewport()
			v := nativeViewport{source: source}
			for i := 0; i < min(viewportSlots, source.Bands); i++ {
				tile := glass.PilotViewportBand(source, i)
				v.slots[i] = viewportBand{index: i, tile: tile}
			}
			if action, _ := v.hit(image.Pt(x, y)); action != "" {
				return action
			}
			return f.Tap(x, y)
		}
		check := func(x, y int, want string) {
			t.Helper()
			if action := tap(x, y); action != want {
				t.Fatalf("portrait=%t at %d,%d got %q, want %q", portrait, x, y, action, want)
			}
		}
		m.Apply("Music playing")
		if portrait {
			check(400, 907, "app/music-control/kitchen/pause/0")
			check(392, 825, "app/music-control/kitchen/seek/100")
			check(710, 120, "Destinations")
			check(428, 994, "app/music-control/kitchen/volume/50")
		} else {
			check(874, 421, "app/music-control/kitchen/pause/0")
			check(866, 337, "app/music-control/kitchen/seek/100")
			check(1180, 120, "Destinations")
			check(902, 520, "app/music-control/kitchen/volume/50")
		}
		m.Apply("Destinations")
		check(150, 360, "player/ha")
		m.Apply("player/ha")
		if portrait {
			check(400, 907, "app/media-control/ha/play/0")
			check(650, 994, "Playback device")
		} else {
			check(874, 421, "app/media-control/ha/play/0")
			check(1160, 520, "Playback device")
		}
		m.Apply("Playback device")
		check(150, 280, "app/media-control/ha/source/Aux")
	}
}

func TestSoftformMusicProgressLayer(t *testing.T) {
	now := time.Date(2026, 12, 19, 15, 0, 0, 0, time.UTC)
	m := playlistFixture(false)
	m.Apply("Music playing")
	p := &m.HouseApps.Reply.Players[0]
	p.State, p.At, p.Title, p.Duration = "playing", now.Format(time.RFC3339), "Fixture track", 300
	first := glass.PilotDrawLayered(m, now, nil, new(atomic.Bool), nil)
	second := glass.PilotDrawLayered(m, now.Add(time.Second), nil, new(atomic.Bool), nil)
	changed := 0
	for i, layer := range first.Viewport().Overlays {
		if layer.ViewportTile != second.Viewport().Overlays[i].ViewportTile {
			changed++
		}
	}
	if changed != 1 || len(second.Pix) != 0 {
		t.Fatalf("one progress tick replaced %d layers or created a full-screen image", changed)
	}
}

func TestMusicKeyboardAndControlsSurviveUpdates(t *testing.T) {
	m := playlistFixture(false)
	m.Apply("Music search")
	at := time.Now()
	f := &screen{frameKey: keyFor(m, 1280, 800, at), view: glass.PilotDrawLayered(m, at, nil, new(atomic.Bool), nil)}
	page := &page{model: m}
	page.model.Apply("key/a")
	updated := *m.HouseApps.Reply
	updated.Players = append([]glass.AppPlayer(nil), updated.Players...)
	updated.Players[0].Position = 15
	page.model.HouseApps.Reply = &updated
	if !page.accept(f, "key/b") || !page.accept(f, "Send") {
		t.Fatal("a draft or output poll rejected a stationary keyboard action")
	}
	m = page.model
	m.Apply("key/b")
	if effect := m.Apply("Send"); effect != "app/music-search/kitchen/ab" || m.MusicKeyboard() {
		t.Fatalf("search submitted incorrectly: %q", effect)
	}
	list := &glass.AppReply{MusicItems: []glass.MusicItem{{ID: "library://track/3", Kind: "track", Name: "Fixture track"}}}
	m.HouseApps.MusicList = list
	m.Apply("Music edit")
	if !m.MusicKeyboard() || m.HouseApps.MusicList != list || m.HouseApps.Draft != "ab" {
		t.Fatal("opening the keyboard cleared the last search results")
	}
	m.Apply("Music dismiss")
	if m.MusicKeyboard() || m.HouseApps.MusicList != list {
		t.Fatal("dismissing the keyboard cleared the last search results")
	}
	m.Apply("Music edit")
	if effect := m.Apply("Send"); effect != "" || m.MusicKeyboard() || m.HouseApps.MusicList != list {
		t.Fatal("submitting the same search restarted it")
	}
	m.Apply("Music edit")
	m.Apply("Music clear")
	if m.HouseApps.Draft != "" || !m.MusicKeyboard() || m.HouseApps.MusicList != list {
		t.Fatal("Clear did not reset the draft while retaining the last submitted results")
	}
	m.Apply("Music playing")
	p := &updated.Players[0]
	p.State, p.Title, p.Duration, p.Volume = "playing", "Fixture track", 200, 30
	p.Controls = []string{"pause", "seek", "volume"}
	f = &screen{frameKey: keyFor(m, 1280, 800, at), view: glass.PilotDrawLayered(m, at, nil, new(atomic.Bool), nil)}
	page.model = m
	poll := updated
	poll.Players = append([]glass.AppPlayer(nil), updated.Players...)
	poll.Players[0].Position++
	page.model.HouseApps.Reply = &poll
	if !page.accept(f, "app/music-control/kitchen/pause/0") || !page.accept(f, "app/music-control/kitchen/seek/80") {
		t.Fatal("position poll rejected a current playback control")
	}
	poll.Players[0].Title = "Different track"
	if page.accept(f, "app/music-control/kitchen/seek/80") {
		t.Fatal("seek applied to a different track")
	}
}

func TestMusicNavigationDuringProviderLoad(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	started, cancelled := make(chan struct{}), make(chan struct{})
	n := projection()
	n.home.ctx = ctx
	n.apps.client = appFixture(func(ctx context.Context, action, id, item string, value int) ([]byte, error) {
		if action != "music-browse" || id != "kitchen" || item != "shelf://albums" {
			return nil, terminal.Invalid
		}
		close(started)
		<-ctx.Done()
		close(cancelled)
		return nil, ctx.Err()
	})
	p := &page{model: playlistFixture(false)}
	p.model.Management.State = terminal.Connected
	p.model.FPS = n.settings.FPS
	list := &glass.AppReply{Heading: "Cached albums", MusicItems: []glass.MusicItem{{Kind: "album", Name: "Previously fetched"}}}
	n.apps.catalogs[0].key, n.apps.catalogs[0].list = "app/music-browse/kitchen/shelf://albums", list
	n.apply(p, "shelf/2")
	if p.model.HouseApps.MusicList != list || p.model.HouseApps.Status != "Refreshing..." {
		t.Fatal("the cached catalog did not appear while the provider refreshed")
	}
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("mock provider did not start")
	}
	n.apply(p, "Music playing")
	if p.model.HouseAppRoute() != "Music playing" || n.apps.pending != nil {
		t.Fatalf("Now Playing route = %q, request pending = %t", p.model.HouseAppRoute(), n.apps.pending != nil)
	}
	select {
	case <-cancelled:
	case <-ctx.Done():
		t.Fatal("obsolete browse was not cancelled")
	}
	n.apply(p, "Home")
	if p.model.Page != "" {
		t.Fatal("Home did not leave Music")
	}
}
