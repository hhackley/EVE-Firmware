//go:build linux && tsv01_pilot && payload && eve_native && !eve_glass_primary

package main

import (
	"context"
	"fmt"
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

func TestPlaylistDragWindow(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		m := glass.Model{Page: "media", Portrait: portrait}
		m.Prefs.Native = true
		h := &m.HouseApps
		h.Player = "kitchen"
		h.Reply = &glass.AppReply{Players: []glass.AppPlayer{{AppSource: glass.AppSource{ID: "kitchen", Name: "Kitchen"}, MusicAssistant: true}}}
		m.Apply("shelf/4")
		list := &glass.AppReply{}
		for i := 0; i < 60; i++ {
			list.MusicItems = append(list.MusicItems, glass.MusicItem{Kind: "track", Name: "Playlist track", Detail: "Artist"})
		}
		h.MusicList = list
		var previous *glass.View
		var total time.Duration
		for i := 0; i < 10; i++ {
			if !m.ScrollMusic(7) {
				t.Fatal("scroll ignored")
			}
			if i == 0 && (m.Nav.Offset != 0 || m.Nav.MusicRemainder != 7) {
				t.Fatal("sub-row drag lost")
			}
			times := map[string]time.Duration{}
			start := time.Now()
			v := glass.PilotDraw(m, start, previous, new(atomic.Bool), times)
			previous = v
			if i > 0 {
				total += time.Since(start)
			}
			x, y := 400, 179
			if portrait {
				x, y = 100, 325
			}
			first, _ := m.MusicWindow()
			if got := v.Tap(x, y); got != "music-item/"+strconv.Itoa(first) {
				t.Fatalf("hit %q at first visible row %d", got, first)
			}
		}
		t.Logf("portrait=%t warm mean frame preparation %v", portrait, total/9)
		m.ScrollMusic(999999)
		first, end := m.MusicWindow()
		if end != 60 || first < 48 || m.Nav.MusicRemainder != 0 {
			t.Fatal("bottom clamp")
		}
	}
}

func TestPlaylistContinuationKeepsScroll(t *testing.T) {
	m := glass.Model{}
	h := &m.HouseApps
	m.Nav.Offset, m.Nav.MusicRemainder = 53, 12
	h.MusicList = &glass.AppReply{NextMusicOffset: 60, MoreMusic: true, MusicItems: make([]glass.MusicItem, 60)}
	a := new(kitchenApps)
	r := appResult{request: "music-browse", extend: true, ok: true, option: 60, reply: &glass.AppReply{MusicItems: []glass.MusicItem{{Name: "Next page"}}}}
	a.apply(&m, r)
	if len(h.MusicList.MusicItems) != 61 || h.MusicList.MusicItems[60].Name != "Next page" || m.Nav.Offset != 53 || m.Nav.MusicRemainder != 12 {
		t.Fatal("continuation replaced viewport")
	}
	a.apply(&m, r)
	if len(h.MusicList.MusicItems) != 61 {
		t.Fatal("duplicate continuation")
	}
}
