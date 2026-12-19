//go:build linux && tsv01_pilot && payload && eve_native && !eve_glass_primary

package main

import (
	"context"
	"fmt"
	"image"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
)

type appFixture func(context.Context, string, string, string, int) ([]byte, error)

func (f appFixture) HouseItem(ctx context.Context, action, id, _ string, _ uint64, value int, item string) ([]byte, error) {
	return f(ctx, action, id, item, value)
}

func TestNativeMusicAndIntercomDispatch(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		t.Run(fmt.Sprint(portrait), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
			defer cancel()
			p := new(page)
			n := projection()
			n.home.ctx = ctx
			polled, sent, done := make(chan struct{}), make(chan string, 4), make(chan struct{})
			n.apps.player = "speaker"
			n.apps.music = &glass.AppReply{Players: []glass.AppPlayer{{
				AppSource: glass.AppSource{ID: "speaker", Name: "Living room player"},
				State:     "paused", Controls: []string{"play"}, Volume: -1, Position: -1,
			}}}
			n.apps.client = appFixture(func(ctx context.Context, action, id, item string, value int) ([]byte, error) {
				switch action {
				case "media":
					close(polled)
					<-ctx.Done()
					return nil, ctx.Err()
				case "media-control":
					sent <- id + "/" + item
					select {
					case <-ctx.Done():
						return nil, ctx.Err()
					case <-done:
						return []byte(`{"Accepted":true}`), nil
					}
				case "directory":
					return []byte(`{"Terminals":[{"ID":"den","Name":"Den"}]}`), nil
				case "announce":
					sent <- id + "/" + item
					return []byte(`{"Accepted":true}`), nil
				default:
					return nil, fmt.Errorf("unexpected operation %s with value %d", action, value)
				}
			})
			n.refresh(p, time.Now())
			p.model.Portrait = portrait
			n.apply(p, "Apps")
			n.apply(p, "media")
			select {
			case <-polled:
			case <-ctx.Done():
				t.Fatal("media polling never started")
			}
			w, h := glass.W, glass.H
			if portrait {
				w, h = h, w
			}
			draw := func() *screen {
				key := keyFor(p.model, w, h, time.Now())
				return &screen{frameKey: key, view: glass.PilotDraw(key.model, time.Now(), nil, new(atomic.Bool), nil)}
			}
			tap := func(f *screen, x, y int, want string) {
				t.Helper()
				at := image.Pt(x, y)
				action := releaseAction(f, f.view.Tap(x, y), at, at)
				if action != want || !p.accept(f, action) {
					t.Fatalf("touch %v got %q, want %q for %s", at, action, want, p.model.Page)
				}
				n.apply(p, action)
			}
			expect := func(want string) {
				t.Helper()
				select {
				case got := <-sent:
					if got != want {
						t.Fatalf("sent %q, want %q", got, want)
					}
				case <-ctx.Done():
					t.Fatal("touch never reached Core fixture")
				}
			}
			wait := func(ready func() bool) {
				t.Helper()
				for !ready() {
					if ctx.Err() != nil {
						t.Fatal("result never reached the rendered state")
					}
					time.Sleep(time.Millisecond)
					n.refresh(p, time.Now())
				}
			}
			y := 151 + (h-glass.H)/5
			tap(draw(), w/2+12, y+370, "app/media-control/speaker/play/0")
			expect("speaker/play")
			f := draw()
			day := *p.model.Day
			day.Weather.Title = "changed during touch"
			p.model.Day = &day
			tap(f, w-100, 64, "Home")
			if p.model.Page != "" {
				t.Fatal("Home blocked by pending media write")
			}
			n.apply(p, "Apps")
			n.apply(p, "intercom")
			close(done)
			wait(func() bool { return p.model.HouseApps.Reply != nil })
			if p.model.HouseApps.Busy || len(p.model.HouseApps.Reply.Terminals) != 1 {
				t.Fatal("media reply affected Intercom")
			}
			tap(draw(), w/2, y+163, "room/den")
			tap(draw(), w/2, y+268, "Announcement")
			size := min(66, (w-171)/10)
			tap(draw(), w/2-5*size+5, y+155, "key/1")
			tap(draw(), w/2+160, y+453, "Send")
			expect("den/1")
			wait(func() bool { return p.model.HouseApps.Status == "Announcement queued" })
			if p.model.HouseAppRoute() != "room/den" {
				t.Fatal("queued announcement did not return to the room")
			}
		})
	}
}
