package glass

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"
)

type AppMemory struct {
	ID, Version, Category, Content, Source, Updated string
	Importance                                      int
}

func (m Model) KitchenMemory() bool { return m.Prefs.Native && m.Page == "memory" }

func (m Model) MemoryKeyboard() bool {
	return m.KitchenMemory() && (m.Nav.route() == "Memory search" || m.Nav.route() == "Memory edit")
}

func (m Model) SameMemoryKey(old Model, action string) bool {
	if !m.MemoryKeyboard() || !old.MemoryKeyboard() || m.Nav != old.Nav || m.Portrait != old.Portrait ||
		m.HouseApps.Busy || m.alerting() || m.Line.busy() {
		return false
	}
	switch action {
	case "Erase", "Shift", "Send", "Clear":
		return true
	}
	return strings.HasPrefix(action, "key/")
}

func (m Model) selectedMemory() AppMemory {
	if m.HouseApps.Reply != nil {
		for _, row := range m.HouseApps.Reply.MemoryItems {
			if row.ID == m.Nav.Selected {
				return row
			}
		}
	}
	return AppMemory{}
}

func (m Model) memoryControl(action string) bool {
	return m.HouseApps.Reply != nil && !m.HouseApps.Busy && slices.Contains(m.HouseApps.Reply.Controls, action)
}

// HouseItem carries a versioned mutation without changing the wire protocol
// or letting a stale label stand in for the selected memory.
func (m Model) MemoryRequest(action string) (string, bool) {
	switch action {
	case "memory-list":
		if m.Nav.route() == "Memory search" {
			return strings.TrimSpace(m.HouseApps.Draft), true
		}
		return m.HouseApps.MemoryQuery, true
	case "memory-edit", "memory-forget":
		row := m.selectedMemory()
		if row.ID == "" || row.Version == "" || !m.memoryControl(action) {
			return "", false
		}
		body := struct {
			ID      string `json:"id"`
			Version string `json:"version"`
			Content string `json:"content,omitempty"`
		}{ID: row.ID, Version: row.Version}
		if action == "memory-edit" {
			body.Content = strings.TrimSpace(m.HouseApps.Draft)
			if body.Content == "" {
				return "", false
			}
		}
		encoded, err := json.Marshal(body)
		return string(encoded), err == nil
	}
	return "", false
}

func (m *Model) memoryAction(a string) string {
	h, n := &m.HouseApps, &m.Nav
	if a == "Back" {
		if n.Sheet != "" {
			n.Sheet = ""
			return ""
		}
		n.pop()
		h.Draft, h.Shift = "", false
		if n.Depth == 0 {
			n.Selected = ""
		}
		h.Status = ""
		return ""
	}
	if h.Busy {
		return ""
	}
	if n.Sheet == "Forget saved memory" {
		if a == "Forget memory" && m.memoryControl("memory-forget") && m.selectedMemory().ID != "" {
			n.Sheet = ""
			return "app/memory-forget"
		}
		return ""
	}
	if m.MemoryKeyboard() {
		switch a {
		case "Clear":
			h.Draft = ""
		case "Erase":
			_, size := utf8.DecodeLastRuneInString(h.Draft)
			h.Draft = h.Draft[:len(h.Draft)-size]
		case "Shift":
			h.Shift = !h.Shift
		case "Send":
			if n.route() == "Memory search" {
				return "app/memory-list"
			}
			if m.memoryControl("memory-edit") && strings.TrimSpace(h.Draft) != "" {
				return "app/memory-edit"
			}
		default:
			if c, ok := strings.CutPrefix(a, "key/"); ok && len(c) == 1 {
				limit := choose(n.route() == "Memory edit", 300, 128)
				if len(h.Draft) < limit {
					h.Draft += choose(h.Shift, strings.ToUpper(c), c)
				}
			}
		}
		return ""
	}
	switch a {
	case "Memory search":
		n.push(a)
		h.Draft, h.Shift = h.MemoryQuery, false
	case "Reload":
		return "app/memory-list"
	case "Memory edit":
		if row := m.selectedMemory(); row.ID != "" && m.memoryControl("memory-edit") {
			h.Draft, h.Shift = row.Content, false
			n.push(a)
		}
	case "Memory forget":
		if m.selectedMemory().ID != "" && m.memoryControl("memory-forget") {
			n.Sheet = "Forget saved memory"
		}
	default:
		if id, ok := strings.CutPrefix(a, "memory/"); ok && n.Depth == 0 && h.Reply != nil && slices.ContainsFunc(h.Reply.MemoryItems, func(row AppMemory) bool { return row.ID == id }) {
			n.Selected = id
			n.push("Memory detail")
		}
	}
	return ""
}

// A completed request replaces the current projection. Corrections change the
// record identity, so return to search results instead of retaining an old ID.
func (m *Model) FinishMemory(action, query string, reply *AppReply) {
	h := &m.HouseApps
	h.Reply, h.Status = reply, ""
	switch action {
	case "memory-list":
		h.MemoryQuery = query
		if m.Nav.route() == "Memory search" {
			m.Nav = Navigation{}
		}
	case "memory-edit", "memory-forget":
		h.MemoryQuery = ""
		m.Nav = Navigation{}
		h.Status = choose(action == "memory-edit", "Memory corrected", "Memory forgotten")
	}
	h.Draft, h.Shift = "", false
}
