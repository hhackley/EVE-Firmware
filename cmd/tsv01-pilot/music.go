//go:build linux && tsv01_pilot && payload && eve_native && !eve_glass_primary

package main

import (
	"context"
	"encoding/json"
	"net/netip"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/hardware/speaker"
	"github.com/ygelfand/LANovo/internal/kitchen/sendspin"
	"github.com/ygelfand/libcountertop/pkg/audio/background"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

type kitchenMusic struct {
	joined  atomic.Bool
	playing atomic.Bool
}

type musicSink struct{ sp *speaker.Speaker }

func (s musicSink) Attach(r sendspin.Renderer) { s.sp.Attach(r) }
func (s musicSink) FrameAt(t time.Time) uint64 { return s.sp.Engine().FrameAt(t) }

type musicVolume struct {
	sp    *speaker.Speaker
	level int
}

func (v *musicVolume) Level() int { return v.level }
func (v *musicVolume) Set(level int) {
	v.level = level
	v.sp.SetLevel(schema.StreamMedia, level)
}
func (v *musicVolume) Mute(on bool) { v.sp.Mute(schema.StreamMedia, on) }

func (m *kitchenMusic) run(ctx context.Context, sp *speaker.Speaker, core houseItemClient) {
	if core == nil {
		return
	}
	level := &musicVolume{sp: sp, level: 100}
	out := sendspin.NewOutput(musicSink{sp}, sendspin.Controls{Volume: level, Media: level})
	arbiter := speaker.Sound().Backgrounds()
	for ctx.Err() == nil {
		data, err := core.HouseItem(ctx, "music-setup", "", "", 0, 0, "")
		var setup struct{ Address, Identity string }
		addr := netip.AddrPort{}
		if err == nil && json.Unmarshal(data, &setup) == nil {
			addr, _ = netip.ParseAddrPort(setup.Address)
		}
		// Only the administrator-configured private IPv4 endpoint is dialed.
		if addr.Addr().Is4() && addr.Addr().IsPrivate() && addr.Port() != 0 &&
			strings.HasPrefix(setup.Identity, "eve-kitchen-") {
			identity := sendspin.Identity{
				ID: setup.Identity, Model: "ThinkSmart View", Manufacturer: "Lenovo",
				Version: version, ArtworkSize: 240,
			}
			_ = sendspin.Dial(ctx, addr.String(), "EVE Kitchen", identity, out, arbiter,
				sendspin.Callbacks{State: func(state string) {
					m.joined.Store(state == sendspin.StateJoined || state == sendspin.StatePlaying)
					m.playing.Store(state == sendspin.StatePlaying)
				}})
			m.joined.Store(false)
			m.playing.Store(false)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(10 * time.Second):
		}
	}
}

// Music is held locally during speech. Releasing the hold changes mixer
// ownership only. The Music Assistant queue retains its own play/pause state.
func holdMusic() func() {
	arbiter := speaker.Sound().Backgrounds()
	arbiter.Hold(background.Exclusive)
	return func() { arbiter.Hold(background.Free) }
}

func (n *nativePanel) captureSounding(sp *speaker.Speaker) bool {
	if n.music.playing.Load() {
		return sp.Lane(schema.StreamVoice).Queued() > 0 ||
			sp.Heard(schema.StreamVoice, 300*time.Millisecond) ||
			sp.Heard(schema.StreamFeedback, 300*time.Millisecond) || n.chat.echoPending()
	}
	return sp.Queued() > 0 || sp.Sounding() || n.chat.echoPending()
}

func mergedMusic(ctx context.Context, client houseItemClient, selected string, native *kitchenMusic) *glass.AppReply {
	fetch := func(action, id string) *glass.AppReply {
		raw, err := client.HouseItem(ctx, action, id, "", 0, 0, "")
		var reply glass.AppReply
		if err != nil || json.Unmarshal(raw, &reply) != nil {
			return nil
		}
		return &reply
	}
	ha := make(chan *glass.AppReply, 1)
	go func() { ha <- fetch("media", "") }()
	music := fetch("music-state", selected)
	reply := <-ha
	if reply == nil {
		reply = &glass.AppReply{Problem: "Home Assistant media players unavailable"}
	}
	var players []glass.AppPlayer
	kitchen := glass.AppPlayer{AppSource: glass.AppSource{ID: "kitchen", Name: "Kitchen", Offline: true}, MusicAssistant: true}
	switch {
	case music == nil:
		reply.MusicProblem = "Music Assistant disconnected"
	case music.Problem != "":
		reply.MusicProblem = music.Problem
	default:
		foundKitchen := false
		for _, row := range music.Players {
			if row.ID == kitchen.ID {
				kitchen, foundKitchen = row, true
				continue
			}
			players = append(players, row)
		}
		if !native.joined.Load() {
			kitchen.Offline = true
			reply.MusicProblem = "Kitchen speaker disconnected"
		} else if !foundKitchen {
			reply.MusicProblem = "Waiting for Music Assistant to register Kitchen"
		}
	}
	reply.Players = append(append([]glass.AppPlayer{kitchen}, players...), reply.Players...)
	return reply
}
