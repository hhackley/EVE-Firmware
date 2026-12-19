//go:build linux && tsv01_pilot && payload && eve_native && !eve_glass_primary

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"golang.org/x/image/draw"
	"image"
	"strconv"
	"strings"
	"time"

	_ "golang.org/x/image/webp"

	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/kitchen"
	"github.com/ygelfand/LANovo/internal/terminal"
)

type appResult struct {
	request, page, id, route string
	reply                    *glass.AppReply
	art                      *image.RGBA
	ok                       bool
}

type kitchenApps struct {
	pending   chan appResult
	lastMedia time.Time
	artKey    string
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
	dst := image.NewRGBA(image.Rect(0, 0, min(240, src.Bounds().Dx()), min(240, src.Bounds().Dy())))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	return dst
}

func (a *kitchenApps) request(ctx context.Context, m *glass.Model, effect string) {
	if a.pending != nil || ctx == nil || m.Management.State != terminal.Connected {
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
		value, _ = strconv.Atoi(raw)
	}
	result := make(chan appResult, 1)
	a.pending = result
	if action != "media" && action != "media-art" {
		m.HouseApps.Busy = true
	}
	if action != "media-art" && (action != "media" || m.HouseApps.Reply == nil) {
		m.HouseApps.Status = "Loading..."
	}
	page, route := m.Page, m.HouseAppRoute()
	go func() {
		r := appResult{request: action, page: page, id: id, route: route}
		defer func() { result <- r }()
		client, err := terminal.OpenHousehold(kitchen.Root, "0.0.13")
		if err != nil {
			return
		}
		body, err := client.HouseItem(ctx, action, id, "", 0, value, item)
		if err != nil {
			return
		}
		if action == "media-art" || action == "pet-photo" {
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
				r.reply = &next
			}
		}
	}()
}

func (a *kitchenApps) open(ctx context.Context, m *glass.Model) {
	h := &m.HouseApps
	h.Status, h.Draft, h.Reply, h.Detail, h.Art = "", "", nil, nil, nil
	a.artKey = ""
	a.lastMedia = time.Now()
	effect := map[string]string{"calendar": "app/agenda", "media": "app/media", "intercom": "app/directory"}[m.Page]
	if effect != "" && a.pending == nil {
		a.request(ctx, m, effect)
	}
}

func (a *kitchenApps) update(ctx context.Context, m *glass.Model, now time.Time, connected bool) {
	h := &m.HouseApps
	select {
	case r := <-a.pending:
		a.pending = nil
		h.Busy = false
		if connected && r.page == m.Page {
			if r.route != m.HouseAppRoute() && (r.request == "content" || r.request == "tasks" || r.request == "announce" || strings.HasPrefix(r.request, "task-")) {
				return
			}
			a.apply(m, r)
		} else if connected {
			a.open(ctx, m)
		}
	default:
	}
	if !connected {
		h.Reply, h.Detail, h.Agenda, h.Lists, h.Art = nil, nil, nil, nil, nil
		a.artKey = ""
		return
	}
	if m.Page != "media" || a.pending != nil {
		return
	}
	if now.Sub(a.lastMedia) >= 5*time.Second {
		a.lastMedia = now
		a.request(ctx, m, "app/media")
		return
	}
	if h.Reply == nil {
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
			a.request(ctx, m, "app/media-art/"+p.ID)
		}
		if !p.Artwork {
			h.Art = nil
		}
		break
	}
}

func (a *kitchenApps) apply(m *glass.Model, r appResult) {
	h := &m.HouseApps
	if r.request == "pet-photo" {
		h.Art, h.Photo = r.art, r.id
		h.Status = ""
		return
	}
	if r.request == "media-art" {
		h.Art = r.art
		return
	}
	if !r.ok {
		h.Status = "Request failed or could not be confirmed"
		return
	}
	if r.request != "media" || h.Status == "Loading..." {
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
		if r.reply.List.ID == "" {
			h.Lists = r.reply
		} else {
			h.Detail = r.reply
		}
	case "task-add", "task-done", "task-remove":
		h.Status, h.Draft = "Home Assistant accepted the change", ""
		h.Detail = r.reply
		m.PopHouseApp()
	case "announce":
		h.Status, h.Draft = "Announcement queued", ""
		m.PopHouseApp()
	case "media-control":
		h.Status = "Home Assistant accepted the command"
		a.lastMedia = time.Time{}
	case "media":
		h.Reply = r.reply
		if len(r.reply.Players) > 0 {
			for _, p := range r.reply.Players {
				if p.ID == h.Player {
					return
				}
			}
			h.Player = r.reply.Players[0].ID
		}
	case "directory":
		h.Reply = r.reply
	}
}
