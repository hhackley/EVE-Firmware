//go:build linux && tsv01_pilot && payload && eve_native && !eve_glass_primary

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"reflect"
	"strconv"
	"strings"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/kitchen"
	"github.com/ygelfand/LANovo/internal/terminal"
)

type appResult struct {
	request, id, route, artKey string
	reply                      *glass.AppReply
	art                        *image.RGBA
	ok                         bool
}

type kitchenApps struct {
	pending, artwork      chan appResult
	cancel, cancelArt     context.CancelFunc
	lastMedia             time.Time
	artKey                string
	music, directory      *glass.AppReply
	client                *terminal.Client
	savePlayer            chan string
	player                string
	changed               func()
	mutating              bool
	musicArt, petArt      *image.RGBA
	musicArtKey, petArtID string
}

const playerPath = kitchen.Root + "/music-destination.json"

func (a *kitchenApps) persistPlayer(id string) {
	a.player = id
	if a.savePlayer == nil {
		a.savePlayer = make(chan string, 1)
		queue := a.savePlayer
		go func() {
			for selected := range queue {
				_ = kitchen.Save(playerPath, selected)
			}
		}()
	}
	select {
	case <-a.savePlayer:
	default:
	}
	a.savePlayer <- id
}

func appImage(b []byte) *image.RGBA {
	config, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || config.Width < 1 || config.Height < 1 || int64(config.Width)*int64(config.Height) > 4_000_000 {
		return nil
	}
	src, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	edge := max(w, h)
	if edge > 240 {
		w, h = max(1, w*240/edge), max(1, h*240/edge)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	return dst
}

func (a *kitchenApps) request(ctx context.Context, m *glass.Model, effect string) {
	if ctx == nil || m.Management.State != terminal.Connected {
		m.HouseApps.Status = "Request unavailable"
		return
	}
	const prefix = "app/"
	parts := strings.SplitN(strings.TrimPrefix(effect, prefix), "/", 3)
	action, id, item, value := parts[0], "", "", 0
	if len(parts) >= 2 {
		id = parts[1]
	}
	if len(parts) == 3 {
		item = parts[2]
	}
	switch action {
	case "task-add", "announce":
		item = strings.TrimSpace(m.HouseApps.Draft)
	case "media-control":
		var raw string
		item, raw, _ = strings.Cut(item, "/")
		if item == "source" {
			item += ":" + raw
		} else {
			value, _ = strconv.Atoi(raw)
		}
	}
	isArt := action == "media-art" || action == "pet-photo"
	if action == "pet-photo" && id == a.petArtID && a.petArt != nil {
		m.HouseApps.Art, m.HouseApps.Photo = a.petArt, id
		return
	}
	if isArt && a.artwork != nil {
		if action == "media-art" {
			return
		}
		a.cancelArt()
	}
	if !isArt && a.pending != nil {
		if action == "media" {
			return
		}
		if m.HouseApps.Busy {
			return
		}
		// A transport command takes priority over a background player poll.
		a.cancel()
	}
	ctx, cancel := context.WithCancel(ctx)
	result := make(chan appResult, 1)
	if isArt {
		a.artwork, a.cancelArt = result, cancel
	} else {
		a.pending, a.cancel = result, cancel
		switch action {
		case "media-control", "task-add", "task-done", "task-remove", "save-content", "announce":
			a.mutating = true
		default:
			a.mutating = false
		}
		m.HouseApps.Busy = a.mutating
	}
	h := &m.HouseApps
	if !isArt && action != "media" && action != "agenda" && action != "directory" && !(action == "tasks" && id == "") {
		h.Status = "Loading..."
		if a.mutating {
			h.Status = "Sending..."
		}
	}
	route, key := m.HouseAppRoute(), a.artKey
	client := a.client
	go func() {
		r := appResult{request: action, id: id, route: route, artKey: key}
		defer cancel()
		defer func() {
			result <- r
			if a.changed != nil {
				a.changed()
			}
		}()
		if client == nil {
			var err error
			client, err = terminal.OpenHousehold(kitchen.Root, "0.0.13")
			if err != nil {
				return
			}
		}
		body, err := client.HouseItem(ctx, action, id, "", 0, value, item)
		if err != nil {
			return
		}
		if isArt {
			r.art = appImage(body)
			r.ok = r.art != nil
			return
		}
		var reply glass.AppReply
		if json.Unmarshal(body, &reply) != nil {
			return
		}
		r.ok, r.reply = true, &reply
		if action == "content" && len(reply.Image) > 0 {
			r.art = appImage(reply.Image)
			reply.Image = nil
		}
		if strings.HasPrefix(action, "task-") || action == "save-content" {
			replyAction := "tasks"
			if action == "save-content" {
				replyAction = "content"
			}
			r.ok = reply.Accepted
			r.reply = nil
			body, err := client.HouseItem(ctx, replyAction, id, "", 0, 0, "")
			var next glass.AppReply
			if err == nil && json.Unmarshal(body, &next) == nil {
				if replyAction == "content" {
					next.Image = nil
				}
				r.reply = &next
			}
		}
	}()
}

func (a *kitchenApps) open(ctx context.Context, m *glass.Model) {
	h := &m.HouseApps
	if a.pending != nil {
		if !a.mutating {
			a.cancel()
		}
		a.pending = nil
	}
	if a.artwork != nil {
		a.cancelArt()
		a.artwork = nil
	}
	h.Status, h.Draft, h.Reply, h.Detail, h.Art, h.Photo = "", "", nil, nil, nil, ""
	h.Busy, h.CalendarDay = false, 0
	a.artKey = ""
	a.lastMedia = time.Now()
	switch m.Page {
	case "media":
		if h.Player == "" {
			h.Player = a.player
		}
		h.Reply = a.music
	case "intercom":
		h.Reply = a.directory
	case "reminders":
		m.Apply("Tasks")
	}
	if effect := m.HouseAppLoad(); effect != "" {
		if h.Reply != nil || m.Page == "reminders" && h.Lists != nil || (m.Page == "calendar" || m.Page == "calendar-view") && h.Agenda != nil {
			h.Status = "Showing last update while refreshing"
		}
		a.request(ctx, m, effect)
	}
}

func (a *kitchenApps) update(ctx context.Context, m *glass.Model, now time.Time, connected bool) {
	h := &m.HouseApps
	select {
	case r := <-a.pending:
		a.pending = nil
		h.Busy = false
		if connected {
			switch r.request {
			case "media", "agenda", "directory":
				a.apply(m, r)
			default:
				if r.route == m.HouseAppRoute() {
					a.apply(m, r)
				}
			}
		}
	default:
	}
	select {
	case r := <-a.artwork:
		a.artwork = nil
		if connected && (r.request == "pet-photo" && r.id == m.PetProfile().ID ||
			r.request == "media-art" && r.id == h.Player && r.artKey == a.artKey) {
			a.apply(m, r)
		}
	default:
	}
	if !connected {
		if h.Reply != nil || h.Detail != nil || h.Agenda != nil || h.Lists != nil {
			if a.pending != nil {
				a.cancel()
				a.pending = nil
			}
			h.Busy = false
			h.Reply, h.Detail, h.Agenda, h.Lists, h.Art = nil, nil, nil, nil, nil
			a.music, a.directory = nil, nil
			a.artKey = ""
			a.musicArt, a.petArt = nil, nil
			a.musicArtKey, a.petArtID = "", ""
		}
		if m.HouseAppLoad() != "" {
			h.Status = "Core disconnected"
		}
		return
	}
	if h.Status == "Core disconnected" && m.HouseAppLoad() != "" {
		a.open(ctx, m)
	}
	if m.Page != "media" {
		return
	}
	if a.pending == nil && now.Sub(a.lastMedia) >= 8*time.Second {
		a.lastMedia = now
		a.request(ctx, m, "app/media")
	}
	if h.Reply == nil || a.artwork != nil {
		return
	}
	for _, p := range h.Reply.Players {
		if p.ID != h.Player {
			continue
		}
		key := p.ID + "/" + p.Title + "/" + p.Album
		if p.Artwork && key != a.artKey {
			a.artKey = key
			h.Art = nil
			if a.musicArtKey == key {
				h.Art = a.musicArt
			} else {
				a.request(ctx, m, "app/media-art/"+p.ID)
			}
		}
		if !p.Artwork {
			h.Art, a.artKey = nil, ""
		}
		return
	}
	h.Art = nil
}

func (a *kitchenApps) apply(m *glass.Model, r appResult) {
	h := &m.HouseApps
	if r.request == "pet-photo" {
		h.Art, h.Photo = r.art, r.id
		if r.ok {
			a.petArt, a.petArtID = r.art, r.id
		}
		h.Status = ""
		if !r.ok {
			h.Status = "Reference photo unavailable"
		}
		return
	}
	if r.request == "media-art" {
		h.Art = r.art
		if r.ok {
			a.musicArt, a.musicArtKey = r.art, r.artKey
		}
		return
	}
	if !r.ok {
		h.Status = "Request failed or could not be confirmed"
		if r.request == "media" && h.Reply != nil {
			h.Status = "Update failed. Showing last reported state"
		}
		return
	}
	if r.request != "media" || h.Status != "Home Assistant accepted the command" {
		h.Status = ""
	}
	switch r.request {
	case "content":
		h.Detail, h.Art = r.reply, r.art
	case "save-content":
		h.Status = "Recipe saved"
		if r.reply != nil {
			h.Detail = r.reply
		}
	case "agenda":
		h.Agenda = r.reply
	case "tasks":
		if r.id == "" {
			h.Lists = r.reply
		} else {
			r.reply.List.ID = r.id
			h.Detail = r.reply
		}
	case "task-add", "task-done", "task-remove":
		h.Status, h.Draft = "Home Assistant accepted the change", ""
		h.Detail = r.reply
		if r.reply == nil {
			h.Detail = &glass.AppReply{List: glass.AppSource{ID: r.id}, Problem: "Change accepted. Refresh to reload the list."}
		}
		m.PopHouseApp()
	case "announce":
		h.Status, h.Draft = "Announcement queued", ""
		m.PopHouseApp()
	case "media-control":
		h.Status = "Home Assistant accepted the command"
		a.lastMedia = time.Time{}
		if m.HouseAppRoute() == "Playback device" {
			m.PopHouseApp()
		}
	case "media":
		if !reflect.DeepEqual(a.music, r.reply) {
			a.music = r.reply
		}
		h.Reply = a.music
		if h.Player == "" {
			for _, p := range r.reply.Players {
				if !p.Offline {
					h.Player = p.ID
					break
				}
			}
		}
	case "directory":
		if !reflect.DeepEqual(a.directory, r.reply) {
			a.directory = r.reply
		}
		h.Reply = a.directory
	}
}
