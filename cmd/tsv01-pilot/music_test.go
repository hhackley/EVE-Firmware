//go:build linux && tsv01_pilot && payload && eve_native && !eve_glass_primary

package main

import (
	"context"
	"fmt"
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
			tap(w/2+8, y+365, "app/music-control/kitchen/pause/0")
			tap(w/2+90, y+365, "")
			tap(110, y+80, "Music library")
			apply("Music library", "app/music-browse/kitchen")
			m.HouseApps.MusicList = &glass.AppReply{MusicItems: []glass.MusicItem{
				{ID: "library://track/1", Name: "Fixture track", Kind: "track"},
			}}
			tap(w/2, y+140, "music-item/0")
			apply("music-item/0", "")
			tap(w/2, y+220, "app/music-enqueue/kitchen/0/library://track/1")
			tap(w/2, y+290, "app/music-enqueue/kitchen/1/library://track/1")
			tap(w/2, y+365, "app/music-enqueue/kitchen/2/library://track/1")
			apply("Back", "app/music-browse/kitchen")
			apply("Back", "")
			tap(w/2-198, y+480, "Music queue")
			apply("Music queue", "app/music-queue/kitchen")
			apply("Back", "")
			tap(245, y+80, "Music search")
			apply("Music search", "")
			apply("key/a", "")
			apply("Send", "app/music-search/kitchen/a")
			apply("Back", "")
			apply("Back", "")
			tap(349, y+80, "Music radio")
			apply("Music radio", "app/music-browse/kitchen/radio")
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
