//go:build linux && tsv01_pilot && payload && (eve_synthetic || eve_native) && !eve_glass_primary

package glass

import (
	"image"
	"strings"
)

func memoryCategory(category string) string {
	return map[string]string{"fact": "Household fact", "preference": "Preference", "episode": "Conversation memory", "routine": "Learned procedure"}[category]
}

func (s *softScene) memory() {
	m, h := s.m, s.m.HouseApps
	x, w, bottom := choose(m.Portrait, 28, 32), choose(m.Portrait, 744, 1216), choose(m.Portrait, 1146, 680)
	heading := rect(x, 108, w, 74)
	if m.MemoryKeyboard() {
		search := m.Nav.route() == "Memory search"
		s.appHeading(heading, choose(search, "Search memories", "Correct memory"), h.Status, "", "")
		field := rect(x, 196, w, choose(m.Portrait, 194, 109))
		s.layer(field, h.Draft, func(v *View) {
			softSolidCard(v, field, softSkyBlue)
			softParagraph(v, field.Inset(18), 25, softInk, false, fallback(h.Draft, choose(search, "Search shared memory", "Type the corrected fact")))
		})
		top := field.Max.Y + 13
		keys := rect(x, top, w, choose(m.Portrait, 423, 275))
		s.textKeyboard(keys, "", "zxcvbnm,.-", !h.Busy, false)
		actions := rect(x, keys.Max.Y+13, w, 62)
		valid := !h.Busy && (search || strings.TrimSpace(h.Draft) != "")
		s.layer(actions, [2]bool{search, valid}, func(v *View) {
			softChip(v, rect(x, actions.Min.Y, 134, 57), "Cancel", "Back", 23, false)
			softChip(v, rect(x+151, actions.Min.Y, 126, 57), "Clear", "Clear", 23, false)
			softChip(v, rect(actions.Max.X-211, actions.Min.Y, 211, 57), choose(search, "Search", "Save correction"), choose(valid, "Send", ""), 23, valid)
		})
		return
	}
	if m.Nav.route() == "Memory detail" {
		row := m.selectedMemory()
		if row.ID == "" {
			s.appHeading(heading, "Memory unavailable", h.Status, "Refresh", "Reload")
			return
		}
		s.appHeading(heading, memoryCategory(row.Category), h.Status, "", "")
		_, body, side := appRegions(m.Portrait)
		s.layer(body, row, func(v *View) {
			softSolidCard(v, body, softSkyBlue)
			softArt(v, "memory", body.Min.X+72, body.Min.Y+71, 108)
			label(v, body.Min.X+145, body.Min.Y+48, 22, body.Dx()-173, true, false, softNav, "Saved detail")
			softParagraph(v, rect(body.Min.X+29, body.Min.Y+132, body.Dx()-61, body.Dy()-166), 33, softInk, true, row.Content)
		})
		edit, forget := m.memoryControl("memory-edit"), m.memoryControl("memory-forget")
		s.layer(side, struct {
			row          AppMemory
			edit, forget bool
		}{row, edit, forget}, func(v *View) {
			softSolidCard(v, side, softLavender)
			x, y, w := side.Min.X+22, side.Min.Y+24, side.Dx()-49
			label(v, x, y+25, 30, w, true, false, softInk, "Provenance")
			softParagraph(v, rect(x, y+58, w, 92), 24, softNav, false, row.Source)
			label(v, x, y+160, 22, w, false, false, softNav, "Updated "+row.Updated)
			if edit {
				softChip(v, rect(x, y+212, w, 57), "Correct", "Memory edit", 24, true)
			}
			if forget {
				softChip(v, rect(x, y+278, w, 57), "Forget", "Memory forget", 24, false)
			}
		})
		return
	}
	s.appHeading(heading, "Memory", fallback(h.Status, choose(h.MemoryQuery != "", "Results for "+h.MemoryQuery, "Shared household memories")), "Search", "Memory search")
	r := image.Rect(x, 198, x+w, bottom)
	if h.Reply == nil || len(h.Reply.MemoryItems) == 0 {
		title := choose(h.Reply == nil, "Memory unavailable", "No matching memories")
		if h.Status == "Loading..." {
			title = "Loading memories"
		}
		retry := rect(r.Min.X, r.Min.Y, r.Dx(), min(281, r.Dy()))
		s.layer(retry, [2]string{title, h.Status}, func(v *View) {
			softStatusCard(v, retry, "memory", title, h.Status, softLavender)
			if h.Reply == nil && h.Status != "Loading..." {
				softChip(v, rect(retry.Min.X+20, retry.Max.Y-66, 152, 52), "Refresh", "Reload", 21, false)
			}
		})
		return
	}
	rows := h.Reply.MemoryItems
	pitch := choose(m.Portrait, 125, 108)
	r.Min.Y += 64
	s.layer(rect(x, 198, w, 55), nil, func(v *View) {
		softChip(v, rect(x, 198, 148, 52), "Refresh", "Reload", 21, false)
	})
	vp := s.vp
	vp.Bounds, vp.BandHeight, vp.Bands = r, pitch, len(rows)
	vp.MaxOffset = max(0, len(rows)*pitch-r.Dy())
	vp.key = func(i int) any { return rows[i] }
	vp.identity = func(i int) any { return rows[i].ID }
	vp.paint = func(v *View, i int) {
		row := rows[i]
		softDeviceRow(v, rect(v.Rect.Min.X, v.Rect.Min.Y, v.Rect.Dx(), pitch-8), "memory", row.Content,
			memoryCategory(row.Category)+" · "+strings.TrimSpace(row.Source), "memory/"+row.ID, calendarPastel(i))
	}
}
