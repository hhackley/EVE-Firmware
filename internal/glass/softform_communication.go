//go:build linux && tsv01_pilot && payload && (eve_synthetic || eve_native) && !eve_glass_primary

package glass

import (
	"image"
	"strconv"
	"strings"
	"time"

	"github.com/ygelfand/LANovo/internal/house"
)

func (s *softScene) appHeading(r image.Rectangle, title, detail, button, action string) {
	s.layer(r, [4]string{title, detail, button, action}, func(v *View) {
		reserve := choose(button == "", 0, 171)
		label(v, r.Min.X, r.Min.Y+22, 43, r.Dx()-reserve, true, false, softInk, title)
		label(v, r.Min.X+2, r.Min.Y+59, 21, r.Dx()-reserve-2, false, false, softNav, detail)
		if button != "" {
			softChip(v, rect(r.Max.X-155, r.Min.Y+7, 155, 53), button, action, 21, false)
		}
	})
}

func softStatusCard(v *View, r image.Rectangle, icon, title, detail string, tone int) {
	softSolidCard(v, r, tone)
	x, y := r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2
	softArt(v, icon, x, y-56, 118)
	label(v, x, y+31, 34, r.Dx()-48, true, true, softInk, title)
	centeredSoftParagraph(v, rect(r.Min.X+24, y+57, r.Dx()-48, max(0, r.Max.Y-y-65)), 22, softNav, detail)
}

func centeredSoftParagraph(v *View, r image.Rectangle, size, color int, detail string) {
	for y := r.Min.Y + size/2; detail != "" && y+size/2 <= r.Max.Y; y += size + 7 {
		line, rest := softWrap(detail, size, r.Dx(), false)
		label(v, r.Min.X+r.Dx()/2, y, size, r.Dx(), false, true, color, line)
		detail = rest
	}
}

func (s *softScene) camerasSoft() {
	m, c := s.m, s.m.Viewer
	detail := m.Nav.route() == cameraDetailRoute
	full := detail && c.Full && c.State == "Viewing" && c.Token != 0
	heading, media, side := cameraSoftRects(m.Portrait, detail, full)
	preview := media.Inset(10)
	device := c.List.Get(c.Selected)
	title, status := "Cameras", "Shared through Home Assistant"
	if detail {
		title = fallback(device.Name, "Camera unavailable")
		status = device.Location
	}
	button, action := "", ""
	if m.Phase != "" {
		button, action = "Stop voice", "stop-voice"
	}
	s.appHeading(heading, title, status, button, action)

	message, description := "", ""
	tone := softSkyBlue
	viewing := detail && c.State == "Viewing" && c.Token != 0 && device.CanView()
	if viewing {
		s.layer(media, "camera frame", func(v *View) {
			softSolidCard(v, media, softSkyBlue)
			v.box(preview.Min.X, preview.Min.Y, preview.Dx(), preview.Dy(), 4, 0x211c31, 1, false)
		})
		s.layer(preview, struct {
			source       house.Video
			token, frame uint64
		}{c.Source, c.Token, c.Frame}, func(v *View) {
			if !c.Source.Present(c.Token, v.RGBA, preview) {
				softStatusCard(v, preview, "cameras", "Image unavailable", "Waiting for a camera image.", softSkyBlue)
			}
		})
	} else {
		switch {
		case c.Blocked || c.State == "Access restricted" || c.State == "Access denied":
			message, description, tone = "Access restricted", "Viewing permission is unavailable on this terminal.", softRose
		case c.Disconnected:
			message, description, tone = "Disconnected", "Reconnect to EVE Core to view shared cameras.", softPeach
		case !detail && c.Source == nil:
			message, description, tone = "Camera service unavailable", "The camera directory could not be reached.", softPeach
		case !detail && c.List[0].ID == 0:
			message, description = "No shared cameras", "Cameras shared through Home Assistant will appear here."
		case !detail:
			message, description = "Choose a camera", "Select a camera to open its preview."
		case device.ID == 0 || !device.Available:
			message, description, tone = "Camera offline", "Select another camera or try again when it reconnects.", softPeach
		case !device.CanView():
			message, description, tone = "Viewing restricted", "This camera has no viewing permission.", softRose
		case c.State == "Loading" || c.State == "Opening":
			message, description = "Connecting", fallback(c.Freshness, "Waiting for the first camera image.")
		case c.State == "Stopped":
			message, description = "Viewing stopped", "Start viewing to reopen this camera."
		case c.State == "Stream failed" || c.State == "Interrupted":
			message, description, tone = "Image unavailable", "Start viewing to retry the camera connection.", softPeach
		default:
			message, description = "Ready to view", "Start viewing to open the camera."
		}
		s.layer(media, [2]string{message, description}, func(v *View) {
			softStatusCard(v, media, "cameras", message, description, tone)
		})
	}
	if detail {
		s.cameraSoftControls(side, device, viewing, full)
	} else {
		s.cameraSoftCatalog(side)
	}
}

func (s *softScene) cameraSoftCatalog(r image.Rectangle) {
	c, n := s.m.Viewer, s.m.Nav
	key := struct {
		list   house.Cameras
		offset int
	}{c.List, n.Offset}
	s.layer(r, key, func(v *View) {
		softSolidCard(v, r, 0xfff9f3)
		x, w, y := r.Min.X+16, r.Dx()-37, r.Min.Y
		label(v, x+3, y+30, 26, w, true, false, softInk, "Shared cameras")
		if c.List[0].ID == 0 {
			label(v, x+3, y+69, 21, w, false, false, softNav, "No cameras to display")
		}
		start := n.Offset
		if start < 0 || start >= len(c.List) || c.List[start].ID == 0 {
			start = 0
		}
		for i, cam := range c.List[start:min(start+camerasPerPage, len(c.List))] {
			if cam.ID == 0 {
				break
			}
			row := rect(x, y+56+i*86, w, 79)
			status, _ := cameraStatus(cam)
			softDeviceRow(v, row, "cameras", cam.Name, strings.Trim(strings.Join([]string{cam.Location, status}, " · "), " ·"), "camera/"+strconv.Itoa(int(cam.ID)), calendarPastel(i))
		}
		if start > 0 {
			softChip(v, rect(x, r.Max.Y-63, 118, 49), "Previous", "Previous", 19, false)
		}
		if start+camerasPerPage < len(c.List) && c.List[start+camerasPerPage].ID != 0 {
			softChip(v, rect(x+w-118, r.Max.Y-63, 118, 49), "Next", "Next", 19, false)
		}
	})
}

func softDeviceRow(v *View, r image.Rectangle, icon, title, detail, action string, color int) {
	softSolidCard(v, r, color)
	x, y := r.Min.X, r.Min.Y
	softArt(v, icon, x+40, y+r.Dy()/2-3, 61)
	label(v, x+80, y+23, 24, r.Dx()-120, true, false, softInk, title)
	label(v, x+81, y+51, 19, r.Dx()-121, false, false, softNav, detail)
	label(v, r.Max.X-23, y+r.Dy()/2-3, 29, 26, true, true, softInk, "›")
	v.hit(x, y, r.Dx()-5, r.Dy()-6, action)
}

func (s *softScene) cameraSoftControls(r image.Rectangle, cam house.Camera, viewing, full bool) {
	c := s.m.Viewer
	key := struct {
		cam                        house.Camera
		state, freshness, feedback string
		preset                     int
		viewing, full              bool
	}{cam, c.State, c.Freshness, c.Feedback, c.Preset, viewing, full}
	s.layer(r, key, func(v *View) {
		x, y, w := r.Min.X+16, r.Min.Y+12, r.Dx()-37
		if full {
			label(v, x, y+25, 22, w-367, true, false, softInk, c.Freshness)
			softChip(v, rect(r.Max.X-351, r.Min.Y, 167, 56), "Stop viewing", "Stop", 21, false)
			softChip(v, rect(r.Max.X-173, r.Min.Y, 168, 56), "Exit full screen", "Full", 20, true)
			return
		}
		softSolidCard(v, r, 0xfff9f3)
		status := fallback(c.Freshness, c.State)
		if !cam.CanView() {
			status, _ = cameraStatus(cam)
		}
		softParagraph(v, rect(x, y+2, w, 53), 23, softInk, true, fallback(status, "Camera controls"))
		if cam.ID == 0 {
			return
		}
		sensor := func(status string) string {
			if status == "on" || status == "off" {
				return status
			}
			return "—"
		}
		label(v, x, y+62, 18, w, false, false, softNav, "Motion "+sensor(cam.Motion)+"   ·   Person "+sensor(cam.Person))
		y += 81
		step := (w + 8) / 2
		control := func(i int, text, action string, selected bool) {
			softChip(v, rect(x+i%2*step, y+i/2*66, step-8, 58), text, action, 21, selected)
		}
		if !viewing {
			if cam.CanView() {
				opening := c.State == "Opening" || c.State == "Loading" || c.Token != 0
				softChip(v, rect(x, y, min(w, 235), 58), choose(opening, "Cancel", "Start viewing"), choose(opening, "Stop", "watch"), 22, !opening)
			}
			return
		}
		control(0, choose(s.m.Portrait, "Stop viewing", "Stop"), "Stop", false)
		control(1, "Full screen", "Full", true)
		control(2, "Snapshot", "refresh-camera", false)
		if cam.Event {
			control(3, "Last event", "last-event", false)
		}
		i := 4
		for _, d := range cam.Directions {
			if text := map[string]string{"left": "Pan left", "right": "Pan right", "up": "Tilt up", "down": "Tilt down"}[d]; text != "" {
				control(i, text, d, false)
				i++
			}
		}
		y += (i+1)/2*66 + 5
		if preset := cam.Presets[c.Preset]; preset != "" {
			if cam.Presets[1] != "" {
				softChip(v, rect(x, y, w-76, 58), preset+" ›", "next-preset", 21, false)
			} else {
				label(v, x, y+24, 20, w-68, true, false, softInk, preset)
			}
			softChip(v, rect(x+w-67, y, 67, 58), "Go", "preset", 21, true)
			y += 70
		}
		softParagraph(v, image.Rect(x, y, x+w, r.Max.Y-15), 18, softNav, false, c.Feedback)
	})
}

func (s *softScene) intercomSoft() {
	m, h := s.m, s.m.HouseApps
	w, x, bottom := 1216, 32, 680
	if m.Portrait {
		w, x, bottom = 744, 28, 1146
	}
	route := m.Nav.route()
	room := m.announcementRoom()
	heading := rect(x, 108, w, 75)
	if route == "Announcement" {
		status := h.Status
		if h.Busy {
			status = "Submitting announcement…"
		}
		if room.ID == "" && status == "" {
			status = "Recipient unavailable"
		}
		s.appHeading(heading, "Announcement", fallback(room.Area, room.Name), "", "")
		fieldHeight := choose(m.Portrait, 212, 108)
		field := rect(x, 200, w, fieldHeight)
		s.layer(field, h.Draft, func(v *View) {
			softSolidCard(v, field, softSkyBlue)
			softParagraph(v, field.Inset(21), 25, softInk, false, fallback(h.Draft, "Write a message to this room"))
		})
		keyboardTop := field.Max.Y + 16
		s.softKeyboard(rect(x, keyboardTop, w, bottom-70-keyboardTop), "", false)
		controls := rect(x, bottom-59, w, 59)
		canSend := !h.Busy && room.ID != "" && strings.TrimSpace(h.Draft) != ""
		s.layer(controls, struct {
			status     string
			send, busy bool
		}{status, canSend, h.Busy}, func(v *View) {
			softChip(v, rect(x, controls.Min.Y, 110, 53), "Cancel", "Back", 20, false)
			softChip(v, rect(controls.Max.X-148, controls.Min.Y, 148, 53), "Send", choose(canSend, "Send", ""), 21, canSend)
			label(v, x+126, controls.Min.Y+27, 20, w-292, true, false, softNav, status)
		})
		return
	}
	s.appHeading(heading, "Intercom", fallback(h.Status, "Room announcements"), "Refresh", "Reload")
	left, right := rect(x, 200, 760, 480), rect(812, 200, 436, 480)
	if m.Portrait {
		left, right = rect(x, 200, w, 540), rect(x, 760, w, 386)
	}
	if route != "" {
		title := fallback(room.Area, fallback(room.Name, "Recipient unavailable"))
		message := choose(room.Offline, "Terminal last reported offline", "Terminal recently seen")
		if room.ID == "" {
			message = "Return to the directory to select an available recipient."
		}
		if h.Status == "Announcement queued" {
			message = "EVE Core confirmed the announcement was queued."
		}
		s.layer(left, [2]string{title, message}, func(v *View) {
			softStatusCard(v, left, "intercom", title, message, choose(h.Status == "Announcement queued", softMint, softLavender))
		})
		s.layer(right, room, func(v *View) {
			softSolidCard(v, right, softPeach)
			x, y, w := right.Min.X+20, right.Min.Y+20, right.Dx()-45
			label(v, x, y+20, 28, w, true, false, softInk, "Text announcement")
			softParagraph(v, rect(x, y+57, w, 87), 21, softNav, false, "Send a written message to this room.")
			if room.ID != "" {
				softChip(v, rect(x, y+150, min(w, 238), 55), "Write announcement", "Announcement", 21, true)
			}
		})
		return
	}
	var rows []AppSource
	if h.Reply != nil {
		rows = h.Reply.Terminals
	}
	if len(rows) == 0 {
		title, detail := "No other enrolled terminals", "Other enrolled EVE terminals will appear here."
		if h.Reply == nil {
			title, detail = choose(h.Status == "", "Loading rooms", "Directory unavailable"), fallback(h.Status, "Retrieving enrolled rooms…")
		} else if h.Reply.Problem != "" {
			title, detail = "Directory unavailable", h.Reply.Problem
		}
		s.layer(left, [2]string{title, detail}, func(v *View) { softStatusCard(v, left, "intercom", title, detail, softLavender) })
	} else {
		start, end := everydayRows(len(rows), m.Nav.Offset)
		s.layer(left, struct {
			reply  *AppReply
			offset int
		}{h.Reply, start}, func(v *View) {
			softSolidCard(v, left, 0xfff9f3)
			for i, r := range rows[start:end] {
				softDeviceRow(v, rect(left.Min.X+17, left.Min.Y+16+i*96, left.Dx()-40, 87), "intercom", fallback(r.Area, r.Name),
					choose(r.Offline, "Terminal last reported offline", "Terminal recently seen"), "room/"+r.ID, calendarPastel(i))
			}
			if start > 0 {
				softChip(v, rect(left.Min.X+17, left.Max.Y-61, 113, 47), "Previous", "Earlier", 19, false)
			}
			if end < len(rows) {
				softChip(v, rect(left.Max.X-133, left.Max.Y-61, 113, 47), "Next", "More", 19, false)
			}
		})
	}
	s.layer(right, nil, func(v *View) {
		softStatusCard(v, right, "intercom", "Room announcements", "Choose an enrolled room to write an announcement.", softPeach)
	})
}

func (s *softScene) receivedAnnouncement(now time.Time) {
	n := s.m.intercomNotice()
	_, stamp := n.stamp(now, s.m.Day)
	heading, message, actions := appRegions(s.m.Portrait)
	s.appHeading(heading, "Received announcement", stamp, "", "")
	s.layer(message, [2]string{n.title, n.body}, func(v *View) {
		softSolidCard(v, message, softSkyBlue)
		x, y, w := message.Min.X+24, message.Min.Y+25, message.Dx()-53
		softArt(v, "intercom", x+48, y+45, 93)
		softParagraph(v, rect(x+110, y+11, w-110, 80), 36, softInk, true, n.title)
		softParagraph(v, rect(x, y+113, w, message.Dy()-165), 26, softNav, false, n.body)
	})
	s.layer(actions, n, func(v *View) {
		softSolidCard(v, actions, softLavender)
		x, y, w := actions.Min.X+22, actions.Min.Y+21, actions.Dx()-49
		label(v, x, y+22, 31, w, true, false, softInk, n.state())
		if n.pending() {
			if !n.acknowledged {
				softChip(v, rect(x, y+69, w, 58), "Acknowledge", "Ack/"+n.id(), 23, true)
			}
			softChip(v, rect(x, y+140, w, 58), "Dismiss", "Dismiss/"+n.id(), 23, false)
		}
	})
}
