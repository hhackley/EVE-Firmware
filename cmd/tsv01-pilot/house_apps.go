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
	request, id, page, route, artKey, thumb string
	catalog                                 string
	extend                                  bool
	option                                  int
	reply                                   *glass.AppReply
	art                                     *image.RGBA
	ok                                      bool
}

type houseItemClient interface {
	HouseItem(context.Context, string, string, string, uint64, int, string) ([]byte, error)
}

type kitchenApps struct {
	pending, artwork      chan appResult
	cancel, cancelArt     context.CancelFunc
	lastMedia             time.Time
	artKey                string
	music, directory      *glass.AppReply
	client                houseItemClient
	nativeMusic           *kitchenMusic
	savePlayer            chan string
	playerSaved           chan playerSave
	player                string
	changed               func()
	mutating              bool
	musicArt, petArt      *image.RGBA
	musicArtKey, petArtID string
	artRetry              time.Time
	covers                [32]struct {
		key   string
		image *image.RGBA
	}
	nextCover int
	catalogs  [4]struct {
		key  string
		list *glass.AppReply
	}
	nextCatalog   int
	noticeUntil   time.Time
	preview       chan glass.ContentPreview
	previewKey    glass.ContentPreview
	cancelPreview context.CancelFunc
	previewRetry  time.Time
}

const playerPath = kitchen.Root + "/music-destination.json"

type playerSave struct {
	id  string
	err error
}

func (a *kitchenApps) persistPlayer(id string) {
	a.player = id
	if a.savePlayer == nil {
		a.savePlayer = make(chan string, 1)
		a.playerSaved = make(chan playerSave, 1)
		queue, result, notify := a.savePlayer, a.playerSaved, a.changed
		go func() {
			for selected := range queue {
				saved := playerSave{selected, kitchen.Save(playerPath, selected)}
				select {
				case <-result:
				default:
				}
				result <- saved
				if notify != nil {
					notify()
				}
			}
		}()
	}
	select {
	case <-a.savePlayer:
	default:
	}
	a.savePlayer <- id
}

func scaledImage(b []byte, size int) *image.RGBA {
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
	if edge > size {
		w, h = max(1, w*size/edge), max(1, h*size/edge)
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
	extend := action == "music-extend"
	if extend {
		action = "music-browse"
	}
	switch action {
	case "memory-list", "memory-edit", "memory-forget":
		var ok bool
		item, ok = m.MemoryRequest(action)
		if !ok {
			return
		}
	case "task-add", "announce":
		item = strings.TrimSpace(m.HouseApps.Draft)
	case "media-control", "music-control":
		var raw string
		item, raw, _ = strings.Cut(item, "/")
		if item == "source" {
			item += ":" + raw
		} else {
			value, _ = strconv.Atoi(raw)
		}
	case "music-queue", "music-browse":
		value = m.HouseApps.MusicPages[m.Nav.Depth]
		if extend {
			value = m.HouseApps.MusicList.NextMusicOffset
		}
	case "music-enqueue":
		var option string
		option, item, _ = strings.Cut(item, "/")
		value, _ = strconv.Atoi(option)
	}
	isArt := action == "media-art" || action == "music-art" || action == "pet-photo"
	if action == "pet-photo" && id == a.petArtID && a.petArt != nil {
		m.HouseApps.Art, m.HouseApps.Photo = a.petArt, id
		return
	}
	if isArt && a.artwork != nil {
		if action == "media-art" || action == "music-art" {
			return
		}
		a.cancelArt()
	}
	if !isArt && a.pending != nil {
		if effect == "app/media" && !a.mutating {
			return
		}
		if a.mutating {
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
		case "media-control", "music-control", "music-enqueue", "music-jump", "music-remove", "task-add", "task-done", "task-remove", "save-content", "remove-content", "announce", "memory-edit", "memory-forget":
			a.mutating = true
		default:
			a.mutating = false
		}
		m.HouseApps.Busy = a.mutating
	}
	h := &m.HouseApps
	catalog := ""
	if !extend && value == 0 && (action == "music-browse" || action == "music-search") {
		catalog = effect
	}
	if !extend && (action == "music-browse" || action == "music-search" || action == "music-queue") {
		h.MusicList = nil
		for _, cached := range a.catalogs {
			if catalog != "" && cached.key == catalog {
				h.MusicList = cached.list
				break
			}
		}
	}
	if !extend && !isArt && action != "media" && action != "agenda" && action != "directory" && !(action == "tasks" && id == "") {
		h.Status = "Loading..."
		if a.mutating {
			h.Status = "Sending..."
		} else if catalog != "" && h.MusicList != nil {
			h.Status = "Refreshing..."
		}
	}
	if action == "agenda" {
		h.Status = "Loading calendars"
		if h.Agenda != nil && h.Agenda.Problem == "" {
			h.Status = "Showing last update while refreshing"
		}
	}
	page, route, key := m.Page, m.HouseAppRoute(), a.artKey
	client, native := a.client, a.nativeMusic
	selected := h.Player
	go func() {
		r := appResult{extend: extend, request: action, id: id, page: page, route: route, artKey: key, option: value, catalog: catalog}
		if action == "memory-list" {
			r.id = item
		}
		if action == "music-art" && strings.Contains(item, ".") {
			r.thumb = item
		}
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
		if action == "media" && native != nil {
			r.reply = mergedMusic(ctx, client, selected, native)
			r.ok = r.reply != nil
			return
		}
		body, err := client.HouseItem(ctx, action, id, "", 0, value, item)
		if err != nil {
			return
		}
		if isArt {
			size := 240
			if action == "music-art" && r.thumb == "" {
				size = 448
			}
			r.art = scaledImage(body, size)
			r.ok = r.art != nil
			return
		}
		var reply glass.AppReply
		if json.Unmarshal(body, &reply) != nil {
			return
		}
		r.ok, r.reply = true, &reply
		if action == "content" && len(reply.Image) > 0 {
			r.art = scaledImage(reply.Image, 704)
		}
		reply.Image = nil
		if action == "media-control" || action == "music-control" || action == "music-enqueue" || action == "music-jump" || action == "music-remove" || action == "announce" || action == "save-content" || action == "remove-content" || strings.HasPrefix(action, "task-") {
			r.ok = reply.Accepted
		}
		if r.ok && strings.HasPrefix(action, "task-") {
			r.reply = nil
			body, err := client.HouseItem(ctx, "tasks", id, "", 0, 0, "")
			var next glass.AppReply
			if err == nil && json.Unmarshal(body, &next) == nil {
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
			a.pending = nil
		}
	}
	if a.artwork != nil {
		a.cancelArt()
		a.artwork = nil
	}
	h.MemoryQuery = ""
	h.Status, h.Draft, h.Reply, h.Detail, h.Art, h.Photo = "", "", nil, nil, nil, ""
	h.Busy, h.CalendarDay, h.MusicList, h.AgendaSelection = a.pending != nil && a.mutating, 0, nil, nil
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
		if h.Reply != nil || m.Page == "reminders" && h.Lists != nil {
			h.Status = "Showing last update while refreshing"
		}
		a.request(ctx, m, effect)
	}
}

func (a *kitchenApps) update(ctx context.Context, m *glass.Model, now time.Time, connected bool) {
	h := &m.HouseApps
	select {
	case saved := <-a.playerSaved:
		if saved.id == a.player && saved.err != nil && m.Page == "media" {
			h.Status = "Destination selected for this session. Could not save it."
		}
	default:
	}
	select {
	case r := <-a.pending:
		a.pending = nil
		a.mutating = false
		h.Busy = false
		if connected {
			if r.page == m.Page && (r.route == m.HouseAppRoute() ||
				r.request == "media" || r.request == "agenda" || r.request == "directory") {
				a.apply(m, r)
			} else if r.request != "media" && r.request != "agenda" && r.request != "directory" {
				if r.ok && r.request == "remove-content" {
					removeInboxEntry(h, r.id)
				}
				a.reload(ctx, m)
			}
		}
	default:
	}
	select {
	case r := <-a.artwork:
		a.artwork = nil
		if connected && r.thumb != "" && m.Page == "media" {
			a.covers[a.nextCover].key = r.thumb
			a.covers[a.nextCover].image = r.art
			a.nextCover = (a.nextCover + 1) % len(a.covers)
		} else if connected && (r.request == "pet-photo" && r.id == m.PetProfile().ID ||
			(r.request == "media-art" || r.request == "music-art") && r.id == h.Player && r.artKey == a.artKey) {
			a.apply(m, r)
		}
	default:
	}
	if !connected {
		a.updateContentPreview(nil, m, now)
		h.Preview = nil
		if a.pending != nil {
			a.cancel()
			a.pending = nil
		}
		h.Busy = false
		if a.artwork != nil {
			a.cancelArt()
			a.artwork = nil
		}
		h.Reply, h.Detail, h.Agenda, h.Lists, h.Art = nil, nil, nil, nil, nil
		h.AgendaSelection = nil
		a.music, a.directory, h.MusicList = nil, nil, nil
		a.artKey = ""
		a.musicArt, a.petArt = nil, nil
		clear(a.covers[:])
		clear(a.catalogs[:])
		a.musicArtKey, a.petArtID = "", ""
		if m.HouseAppLoad() != "" || m.Page == "browser" || m.Page == "recipes" {
			h.Status = "Core disconnected"
		}
		return
	}
	if h.Status == "Core disconnected" {
		h.Status = ""
		a.reload(ctx, m)
	}
	a.updateContentPreview(ctx, m, now)
	if m.Page != "media" {
		return
	}
	if !a.noticeUntil.IsZero() && now.After(a.noticeUntil) {
		if h.Status == "Added to queue" || h.Status == "Playing next" || h.Status == "Starting playback" {
			h.Status = ""
		}
		a.noticeUntil = time.Time{}
	}
	if a.pending == nil && h.MusicList == nil && h.Status == "" && m.MusicLoad() != "" {
		a.request(ctx, m, m.MusicLoad())
	}
	if a.pending == nil && h.MusicList != nil && h.MusicList.MoreMusic && h.MusicList.NextMusicOffset > 0 && h.Status == "" && strings.HasPrefix(m.MusicLoad(), "app/music-browse/") && m.Nav.Offset > 0 {
		_, end := m.MusicWindow()
		if end+3 >= len(h.MusicList.MusicItems) {
			a.request(ctx, m, strings.Replace(m.MusicLoad(), "app/music-browse/", "app/music-extend/", 1))
		}
	}
	if a.pending == nil && now.Sub(a.lastMedia) >= 4*time.Second {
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
		key := p.ID + "/" + p.Title + "/" + p.Album + "/" + p.Artist + "/" + p.ArtKey
		if p.Artwork && (key != a.artKey || h.Art == nil && !now.Before(a.artRetry)) {
			a.artKey = key
			h.Art = nil
			if a.musicArtKey == key {
				h.Art = a.musicArt
			} else {
				a.artRetry = now.Add(30 * time.Second)
				if p.MusicAssistant {
					a.request(ctx, m, "app/music-art/"+p.ID+"/"+p.ArtKey)
				} else {
					a.request(ctx, m, "app/media-art/"+p.ID)
				}
			}
		}
		if !p.Artwork {
			h.Art, a.artKey = nil, ""
		}
		if a.artwork == nil {
			a.thumbnail(ctx, m)
		}
		return
	}
	h.Art = nil
}

// The inbox carries metadata only. Load the featured recipe with the existing
// content endpoint, keeping one preview and at most one background job.
func (a *kitchenApps) updateContentPreview(ctx context.Context, m *glass.Model, now time.Time) {
	entry, ok := m.FeaturedContent()
	want := ctx != nil && ok && entry.Status == "Recipe"
	key := glass.ContentPreview{ID: entry.ID, At: entry.At}
	if a.preview != nil && (!want || key != a.previewKey) && a.cancelPreview != nil {
		a.cancelPreview()
		a.cancelPreview = nil
	}
	select {
	case result := <-a.preview:
		valid := a.cancelPreview != nil
		a.preview, a.cancelPreview = nil, nil
		if want && valid && key == a.previewKey {
			if result.ID != "" {
				m.HouseApps.Preview = &result
			} else {
				a.previewRetry = now.Add(30 * time.Second)
			}
		}
	default:
	}
	if !want || a.preview != nil ||
		m.HouseApps.Preview != nil && m.HouseApps.Preview.ID == key.ID && m.HouseApps.Preview.At == key.At ||
		key == a.previewKey && now.Before(a.previewRetry) {
		return
	}
	ctx, a.cancelPreview = context.WithCancel(ctx)
	a.preview = make(chan glass.ContentPreview, 1)
	a.previewKey, a.previewRetry = key, time.Time{}
	result, client, notify := a.preview, a.client, a.changed
	go func() {
		var photo glass.ContentPreview
		defer func() {
			result <- photo
			if notify != nil {
				notify()
			}
		}()
		if client == nil {
			var err error
			client, err = terminal.OpenHousehold(kitchen.Root, "0.0.13")
			if err != nil {
				return
			}
		}
		body, err := client.HouseItem(ctx, "content", key.ID, "", 0, 0, "")
		var reply glass.AppContent
		if err != nil || ctx.Err() != nil || json.Unmarshal(body, &reply) != nil || reply.ID != key.ID {
			return
		}
		photo = key
		photo.URL = reply.URL
		if len(reply.Image) > 0 {
			photo.Image = scaledImage(reply.Image, 704)
		}
	}()
}

// Publish an immutable replacement so the frame cache observes each cover.
func (a *kitchenApps) thumbnail(ctx context.Context, m *glass.Model) {
	h := &m.HouseApps
	var cover *glass.MusicItem
	if m.HouseAppRoute() == "Music selection" {
		cover = &h.MusicPick
	} else {
		cover = m.MusicCollectionCover()
	}
	if cover != nil && cover.Image == nil && cover.ArtKey != "" {
		found := false
		for _, cached := range a.covers {
			if cached.key == cover.ArtKey {
				cover.Image, found = cached.image, true
				break
			}
		}
		if !found {
			a.request(ctx, m, "app/music-art/"+h.Player+"/"+cover.ArtKey)
			return
		}
	}
	start, end := m.MusicWindow()
	var replacement *glass.AppReply
	replace := func(i int, image *image.RGBA) {
		if replacement == nil {
			next := *h.MusicList
			next.MusicItems = append([]glass.MusicItem(nil), next.MusicItems...)
			replacement = &next
		}
		replacement.MusicItems[i].Image = image
	}
	defer func() {
		if replacement != nil {
			h.MusicList = replacement
		}
	}()
	if list := h.MusicList; list != nil {
		for i, it := range list.MusicItems {
			if it.Image == nil || i >= start-3 && i < end+3 {
				continue
			}
			replace(i, nil)
		}
	}
outer:
	for i := start; i < end; i++ {
		item := h.MusicList.MusicItems[i]
		if item.ArtKey == "" || item.Image != nil {
			continue
		}
		for _, cached := range a.covers {
			if cached.key != item.ArtKey {
				continue
			}
			if cached.image == nil {
				continue outer
			}
			replace(i, cached.image)
			continue outer
		}
		a.request(ctx, m, "app/music-art/"+h.Player+"/"+item.ArtKey)
		return
	}
}

func (a *kitchenApps) reload(ctx context.Context, m *glass.Model) {
	route := m.HouseAppRoute()
	switch {
	case m.MusicLoad() != "":
		a.request(ctx, m, m.MusicLoad())
	case strings.HasPrefix(route, "content/"):
		a.request(ctx, m, "app/"+route)
	case strings.HasPrefix(route, "list/"):
		a.request(ctx, m, "app/tasks/"+strings.TrimPrefix(route, "list/"))
	default:
		if effect := m.HouseAppLoad(); effect != "" {
			a.request(ctx, m, effect)
		}
	}
}

func removeInboxEntry(h *glass.HouseApps, id string) {
	if h.Inbox == nil {
		return
	}
	var rows []glass.AppContent
	for _, row := range *h.Inbox {
		if row.ID != id {
			rows = append(rows, row)
		}
	}
	h.Inbox = &rows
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
	if r.request == "media-art" || r.request == "music-art" {
		h.Art = r.art
		if r.ok {
			a.musicArt, a.musicArtKey = r.art, r.artKey
		}
		return
	}
	if !r.ok {
		h.Status = "Request failed or could not be confirmed"
		if strings.HasPrefix(r.request, "music-") {
			h.Status = "Could not complete request. Try again."
		}
		if r.request == "media" && h.Reply != nil {
			h.Status = "Update failed. Showing last reported state"
		}
		if r.request == "agenda" {
			h.Status = "Could not retrieve calendars"
			if h.Agenda != nil && h.Agenda.Problem == "" {
				h.Status = "Update failed. Showing last retrieved events."
			}
		}
		return
	}
	if r.request != "media" || h.Status == "Showing last update while refreshing" || h.Status == "Request failed or could not be confirmed" || strings.HasPrefix(h.Status, "Update failed") {
		h.Status = ""
	}
	switch r.request {
	case "content":
		h.Detail, h.Art = r.reply, r.art
	case "save-content":
		h.Status = "Recipe saved"
		if h.Detail != nil {
			next := *h.Detail
			next.Saved = true
			h.Detail = &next
		}
	case "remove-content":
		removeInboxEntry(h, r.id)
		h.Detail, h.Art = nil, nil
		m.PopHouseApp()
		h.Status = "Shared page removed"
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
		} else {
			h.Detail.List.ID = r.id
		}
		m.PopHouseApp()
	case "memory-list", "memory-edit", "memory-forget":
		m.FinishMemory(r.request, r.id, r.reply)
	case "announce":
		h.Status, h.Draft = "Announcement queued", ""
		m.PopHouseApp()
	case "media-control":
		h.Status = "Home Assistant accepted the command"
		a.lastMedia = time.Time{}
		if m.HouseAppRoute() == "Playback device" {
			m.PopHouseApp()
		}
	case "music-browse", "music-search", "music-queue":
		if r.extend {
			if h.MusicList == nil || h.MusicList.NextMusicOffset != r.option {
				return
			}
			if r.reply.Problem != "" {
				h.Status = r.reply.Problem
				return
			}
			r.reply.MusicItems = append(append([]glass.MusicItem(nil), h.MusicList.MusicItems...), r.reply.MusicItems...)
		}
		h.MusicList = r.reply
		if r.catalog != "" && r.reply.Problem == "" {
			slot := a.nextCatalog
			for i, cached := range a.catalogs {
				if cached.key == r.catalog {
					slot = i
					break
				}
			}
			a.catalogs[slot].key, a.catalogs[slot].list = r.catalog, r.reply
			if slot == a.nextCatalog {
				a.nextCatalog = (slot + 1) % len(a.catalogs)
			}
		}
		if m.Nav.Offset >= len(r.reply.MusicItems) {
			m.Nav.Offset = 0
		}
	case "music-remove":
		h.MusicList = nil
	case "music-control", "music-enqueue", "music-jump":
		a.lastMedia = time.Time{}
		if r.request == "music-enqueue" || r.request == "music-jump" {
			a.noticeUntil = time.Now().Add(2200 * time.Millisecond)
			h.Status = []string{"Starting playback", "Playing next", "Added to queue"}[r.option]
			if r.option == 0 {
				if m.HouseAppRoute() == "Music selection" {
					m.PopHouseApp()
				}
				m.Apply("Music playing")
				h.Status = "Starting playback"
			} else if m.HouseAppRoute() == "Music selection" {
				m.PopHouseApp()
				h.Status = ""
			}
		}
	case "media":
		if !reflect.DeepEqual(a.music, r.reply) {
			a.music = r.reply
		}
		old := m.MusicOutput()
		h.Reply = a.music
		if m.HouseAppRoute() == "Music queue" && (old.Title != m.MusicOutput().Title || old.Shuffle != m.MusicOutput().Shuffle) {
			h.MusicList = nil
		}
		if m.MusicOutput().ID == "" {
			h.Player = ""
			if len(r.reply.Players) > 0 && r.reply.Players[0].ID == "kitchen" {
				h.Player = "kitchen"
			}
		}
		if h.Player == "" {
			for _, p := range r.reply.Players {
				if !p.Offline {
					h.Player = p.ID
					break
				}
			}
			if h.Player == "" && len(r.reply.Players) > 0 {
				h.Player = r.reply.Players[0].ID
			}
		}
	case "directory":
		if !reflect.DeepEqual(a.directory, r.reply) {
			a.directory = r.reply
		}
		h.Reply = a.directory
	}
}
