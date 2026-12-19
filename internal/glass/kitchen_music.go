package glass

import (
	"slices"
	"strconv"
	"strings"
)

func (m Model) MusicLoad() string {
	id := m.HouseApps.Player
	switch route := m.Nav.route(); route {
	case "Music library":
		return "app/music-browse/" + id
	case "Music radio":
		return "app/music-browse/" + id + "/radio"
	case "Music queue":
		return "app/music-queue/" + id
	default:
		if path, ok := strings.CutPrefix(route, "Music folder/"); ok {
			return "app/music-browse/" + id + "/" + path
		}
		if query, ok := strings.CutPrefix(route, "Music results/"); ok {
			return "app/music-search/" + id + "/" + query
		}
	}
	return ""
}

func (m *Model) musicAction(action string) (string, bool) {
	h, n := &m.HouseApps, &m.Nav
	switch action {
	case "Music library", "Music radio", "Music queue", "Music search":
		if len(n.Stack) == n.Depth {
			return "", true
		}
		n.push(action)
		h.MusicList, h.Status, h.Draft, h.Shift = nil, "", "", false
		return m.MusicLoad(), true
	}
	if n.route() == "Music search" {
		if k, ok := strings.CutPrefix(action, "key/"); ok && len(k) == 1 && len(h.Draft) < 64 {
			h.Draft += choose(h.Shift, strings.ToUpper(k), k)
		}
		if action == "Send" && !h.Busy && strings.TrimSpace(h.Draft) != "" {
			n.push("Music results/" + strings.TrimSpace(h.Draft))
			h.MusicList = nil
			return m.MusicLoad(), true
		}
		return "", true
	}
	if strings.HasPrefix(action, "music-item/") && h.MusicList != nil && !h.Busy {
		index, ok := everydayIndex(action, "music-item/", 0, len(h.MusicList.MusicItems))
		if !ok || len(n.Stack) == n.Depth {
			return "", true
		}
		item := h.MusicList.MusicItems[index]
		switch item.Kind {
		case "folder":
			n.push("Music folder/" + item.ID)
			h.MusicList = nil
			return m.MusicLoad(), true
		case "queue":
			return "app/music-jump/" + h.Player + "/" + item.ID, true
		default:
			h.MusicPick = item
			n.push("Music selection")
			return "", true
		}
	}
	if action == "Reload" && m.MusicLoad() != "" {
		return m.MusicLoad(), true
	}
	return "", false
}

func (l dayLayout) musicPages(m Model, player AppPlayer) bool {
	h, n := m.HouseApps, m.Nav
	switch n.route() {
	case "Music search":
		l.appKeyboard(h, "Search Music Assistant")
		return true
	case "Music selection":
		l.text(l.c, l.y+132, 30, ink, l.w-36, true, h.MusicPick.Name)
		if !h.Busy && !player.Offline && slices.Contains(player.Controls, "browse") {
			labels := []string{"Play now", "Play next", "Add to queue"}
			for i, label := range labels {
				l.key(l.c-120, l.y+205+i*73, 240, label,
					"app/music-enqueue/"+player.ID+"/"+strconv.Itoa(i)+"/"+h.MusicPick.ID, violet)
			}
		}
		return true
	}
	if m.MusicLoad() == "" {
		return false
	}
	title := "Library"
	switch {
	case n.route() == "Music queue":
		title = "Queue"
	case n.route() == "Music radio":
		title = "Radio stations"
	case strings.HasPrefix(n.route(), "Music results/"):
		title = strings.TrimPrefix(n.route(), "Music results/")
	}
	l.label(80, 27, ink, true, title)
	if h.MusicList == nil {
		l.label(165, 23, secondary, false, fallback(h.Status, "Loading…"))
		l.key(l.c-70, l.y+226, 140, "Refresh", "Reload", violet)
		return true
	}
	items := h.MusicList.MusicItems
	start, end := everydayRows(len(items), n.Offset)
	if start == end {
		l.label(165, 23, secondary, false, fallback(h.MusicList.Problem, "No items available"))
		l.key(l.c-70, l.y+226, 140, "Refresh", "Reload", violet)
		return true
	}
	for i, item := range items[start:end] {
		detail := item.Kind
		if item.Kind == "folder" {
			detail = "Browse"
		} else if item.Kind == "queue" {
			detail = choose(item.Current, "Current", "Play")
		}
		action := choose(!player.Offline && !h.Busy, "music-item/"+strconv.Itoa(start+i), "")
		l.everydayRow(i, 120, item.Name, detail, action)
	}
	l.everydayPages(start, end, len(items))
	return true
}
