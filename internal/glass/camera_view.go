package glass

import (
	"image"
	"slices"
	"strconv"

	"github.com/ygelfand/LANovo/internal/house"
)

const cameraAccent = 0x46488e

type cameraLayout struct {
	primary, events, catalog image.Rectangle
}

func cameraGeometry(portrait, detail bool) cameraLayout {
	if detail && portrait {
		return cameraLayout{primary: rect(36, 128, 728, 804), events: rect(36, 950, 728, 176)}
	}
	if detail {
		return cameraLayout{primary: rect(36, 126, 827, 638), events: rect(883, 126, 361, 414)}
	}
	if portrait {
		return cameraLayout{rect(36, 128, 728, 608), rect(36, 754, 728, 152), rect(36, 924, 728, 318)}
	}
	return cameraLayout{rect(36, 126, 827, 414), rect(883, 126, 361, 414), rect(36, 558, 1208, 206)}
}

func (c canvas) cameraBase(portrait, detail bool) {
	l := cameraGeometry(portrait, detail)
	c.veil(l.primary, 29)
	c.veil(l.events, 27)
	media := l.primary.Inset(18)
	if detail {
		media = cameraMedia(l.primary)
	} else {
		c.veil(l.catalog, 27)
	}
	c.box(media.Min.X, media.Min.Y, media.Dx(), media.Dy(), 22, 0xd8e0f9, .86, false)
}

func (v *View) cameraView(m Model) {
	c := m.Viewer
	if projected := cameraProjection(c.Source); projected != c.List {
		c.List = projected
		c.Token, c.Ring = 0, 0
		m.Viewer = c
	}
	detail := m.Nav.route() == cameraDetailRoute
	l := cameraGeometry(m.Portrait, detail)
	layout := choose(detail, cameraDetailShell, cameraShell)
	layers.Lock()
	copy(v.Pix, layers.load(layerKey{layout: layout, field: cameraField, portrait: m.Portrait}).Pix)
	layers.Unlock()

	w := v.Rect.Dx()
	subtitle := "Home Assistant  /  Cameras"
	if m.Prefs.Native && m.Phase != "" {
		subtitle = m.Phase + "  /  Cameras"
		c.Freshness = m.Phase + "  /  " + c.Freshness
	}
	if c.Full && c.State == "Viewing" && c.Token != 0 && (m.Phase == "" || m.Prefs.Native) {
		area := rect(35, 138, w-70, v.Rect.Dy()-244)
		if v.cameraFrame(c, area) {
			v.cameraHeader(w, c.List.Get(c.Selected).Name, choose(m.Prefs.Native, c.Freshness, "Synthetic video"))
			v.cameraKey(36, v.Rect.Dy()-93, 152, "Stop viewing", "Stop", true)
			if m.Prefs.Native && m.Phase != "" {
				v.cameraKey(w/2-71, v.Rect.Dy()-93, 142, "Stop voice", "stop-voice", false)
			}
			v.cameraKey(w-188, v.Rect.Dy()-93, 152, "Exit full screen", "Full", false)
			return
		}
	}
	v.cameraHeader(w, choose(m.Prefs.Native, "Cameras", "Cameras & Doorbells"), choose(m.Prefs.Native, subtitle, "Synthetic sources"))
	if m.Prefs.Native && m.Phase != "" {
		v.cameraKey(w-326, 30, 142, "Stop voice", "stop-voice", false)
	}
	if detail {
		v.cameraDetail(l, m)
	} else {
		v.cameraOverview(l, c)
		v.cameraCatalog(l.catalog, m)
	}
	if m.Prefs.Native {
		if m.Portrait && detail {
			v.box(l.events.Min.X, l.events.Min.Y, l.events.Dx(), 260, 27, 0xeef1ff, .84, false)
		}
		v.cameraControls(l.events, c, m.Portrait)
	} else {
		v.cameraEvents(l.events, c, m.Portrait)
	}
}

func (v *View) cameraHeader(w int, title, subtitle string) {
	v.cameraKey(36, 30, 100, "Back", "Back", false)
	v.aligned(160, 52, 34, ink, w-370, true, title, true)
	v.aligned(161, 88, 18, cameraAccent, w-300, false, subtitle, true)
	v.cameraKey(w-168, 30, 62, "Home", "Home", false)
	v.cameraKey(w-98, 30, 62, "Apps", "Apps", false)
}

func (v *View) cameraKey(x, y, w int, name, action string, primary bool) {
	fill, label := 0xeef1ff, cameraAccent
	if primary {
		fill, label = cameraAccent, white
	}
	v.box(x, y, w, 62, 15, fill, .96, false)
	if name == "Home" || name == "Apps" {
		v.icon(x+w/2, y+31, label, name)
	} else {
		v.text(x+w/2, y+31, 18, label, w-16, true, name)
	}
	v.hit(x, y, w, 62, action)
}

func (v *View) cameraOverview(l cameraLayout, c Viewer) {
	title, body, icon := "Choose a camera", "Choose a shared camera below.", "camera"
	switch {
	case c.Blocked:
		title, body, icon = "Camera access restricted", "Camera presentation is blocked on this terminal.", "lock"
	case c.Source == nil:
		title, body, icon = "Camera service unavailable", "A camera catalog is currently unavailable.", "cloud"
	case c.List[0].ID == 0:
		title, body, icon = "No shared cameras", "Share a camera in Home Assistant to see it here.", "lock"
	}
	r := l.primary.Inset(18)
	v.cameraPlaceholder(r, icon, title, body)
}

func (v *View) cameraPlaceholder(r image.Rectangle, icon, title, body string) {
	x, y := r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2
	v.cameraGlyph(x, y-46, icon)
	v.text(x, y+23, 29, ink, r.Dx()-28, true, title)
	v.text(x, y+60, 18, secondary, r.Dx()-28, false, body)
}

func (v *View) cameraGlyph(x, y int, kind string) {
	v.box(x-33, y-33, 66, 66, 19, 0xeef1ff, .94, false)
	switch kind {
	case "camera":
		v.box(x-18, y-12, 28, 24, 5, cameraAccent, 1, false)
		v.box(x-15, y-9, 22, 18, 3, 0xeef1ff, 1, false)
		v.line(x+9, y-4, x+20, y-11, 3, cameraAccent)
		v.line(x+9, y+4, x+20, y+11, 3, cameraAccent)
		v.line(x+20, y-11, x+20, y+11, 3, cameraAccent)
	case "lock":
		v.box(x-9, y-17, 18, 25, 8, cameraAccent, 1, false)
		v.box(x-6, y-14, 12, 17, 6, 0xeef1ff, 1, false)
		v.box(x-14, y-2, 28, 19, 5, cameraAccent, 1, false)
		v.box(x-2, y+5, 4, 6, 2, white, 1, false)
	default:
		v.mark(x, y, kind, cameraAccent)
	}
}

func cameraKind(c house.Camera) (string, string) {
	return choose(c.Doorbell, "Doorbell", "Camera"), choose(c.Doorbell, "bell", "camera")
}

func cameraStatus(c house.Camera) (string, int) {
	if !c.View || !c.Receive || !c.Display {
		return "Viewing restricted", cameraAccent
	}
	if !c.Available {
		return "Unavailable", secondary
	}
	return "Available", 0x28604c
}

func cameraMedia(r image.Rectangle) image.Rectangle {
	return rect(r.Min.X+18, r.Min.Y+92, r.Dx()-36, r.Dy()-181)
}

func (v *View) cameraDetail(l cameraLayout, m Model) {
	r, c := l.primary, m.Viewer
	device := c.List.Get(c.Selected)
	if device.ID == 0 {
		v.cameraPlaceholder(cameraMedia(r), "lock", "Access restricted", "Choose a currently shared camera.")
		return
	}
	kind, icon := cameraKind(device)
	status, tone := cameraStatus(device)
	titleWidth := r.Dx() - 220
	if m.Prefs.Native && device.Event && c.State == "Viewing" {
		titleWidth -= 160
		v.cameraKey(r.Max.X-313, r.Min.Y+16, 150, "Last event", "last-event", false)
	}
	v.aligned(r.Min.X+24, r.Min.Y+36, 27, ink, titleWidth, true, device.Name, true)
	v.aligned(r.Min.X+25, r.Min.Y+67, 17, secondary, titleWidth, false, kind+choose(device.Location != "", "  /  "+device.Location, ""), true)
	if m.Prefs.Native && c.State == "Viewing" {
		v.cameraKey(r.Max.X-153, r.Min.Y+16, 129, "Refresh", "refresh-camera", false)
	} else if !m.Prefs.Native {
		v.cameraKey(r.Max.X-153, r.Min.Y+16, 129, choose(slices.Contains(c.Stars[:], device.ID), "Unfavorite", "Favorite"), "star", false)
	}

	media := cameraMedia(r)
	viewing := (m.Prefs.Native || m.Phase == "") && c.State == "Viewing" && device.CanView() && v.cameraFrame(c, media)
	action, button, body := "", "", ""
	if viewing {
		status, tone, button, action = choose(m.Prefs.Native, c.Freshness, "Synthetic viewing"), 0x28604c, "Stop viewing", "Stop"
		v.cameraKey(r.Max.X-326, r.Max.Y-73, 144, "Full screen", "Full", false)
	} else if device.CanView() && (m.Phase == "" || m.Prefs.Native) {
		button, action = "Start viewing", "watch"
		switch c.State {
		case "Opening", "Loading":
			status, body, button, action = "Connecting", choose(m.Prefs.Native, "Requesting a camera image.", "Waiting for the first synthetic frame."), "Cancel", "Stop"
			if m.Prefs.Native && c.Freshness != "" {
				status = c.Freshness
			}
			tone = cameraAccent
		case "Viewing", "Interrupted":
			status, body = "Viewing interrupted", "The most recent frame is unavailable."
			tone = 0x77511e
			if c.Token != 0 {
				button, action = "Stop viewing", "Stop"
			}
		case "Stopped":
			status, body = "Viewing stopped", "Start viewing to open a new session."
			tone = secondary
		case "Stream failed", "Access denied":
			status, body = choose(m.Prefs.Native, "Snapshot unavailable", "Stream unavailable"), "The request did not establish viewing."
			tone = 0x77511e
		default:
			status, body = "Ready to view", choose(m.Prefs.Native, "Snapshots refresh every five seconds.", "Start viewing to open a synthetic stream.")
		}
	} else {
		switch {
		case !m.Prefs.Native && m.Phase != "":
			status, body = "Viewing interrupted", "The assistant has priority."
			if c.State == "Opening" {
				status, body = "Opening camera", "Waiting for speech to finish."
			}
			tone = 0x77511e
		case !device.Available:
			body, icon = "The camera is offline.", "cloud"
		default:
			body, icon = "This camera has no viewing permission.", "lock"
		}
	}
	if !viewing {
		v.cameraPlaceholder(media, icon, status, body)
	}
	v.aligned(r.Min.X+25, r.Max.Y-42, 18, tone, r.Dx()-355, true, status, true)
	if action != "" {
		v.cameraKey(r.Max.X-172, r.Max.Y-73, 150, button, action, true)
	}
}

func (v *View) cameraFrame(c Viewer, area image.Rectangle) bool {
	if c.Token == 0 {
		return false
	}
	// Fit the complete calibration frame. Integer multiples preserve 16:9
	// without temporary scaled surfaces or cropping.
	unit := min(area.Dx()/16, area.Dy()/9)
	frame := rect(area.Min.X+(area.Dx()-unit*16)/2, area.Min.Y+(area.Dy()-unit*9)/2, unit*16, unit*9)
	return c.Source.Present(c.Token, v.RGBA, frame)
}

func (v *View) cameraEvents(r image.Rectangle, c Viewer, portrait bool) {
	v.aligned(r.Min.X+20, r.Min.Y+33, 24, ink, r.Dx()-40, true, "Doorbell events", true)
	event := c.List.Get(c.Ring)
	if event.ID == 0 || !event.Event {
		v.aligned(r.Min.X+21, r.Min.Y+77, 18, secondary, r.Dx()-42, false, "No active doorbell events", true)
		return
	}
	x, y := r.Min.X+22, r.Min.Y+64
	v.cameraGlyph(x+33, y+35, "bell")
	v.aligned(x+82, y+20, 21, ink, r.Dx()-125, true, event.Name, true)
	v.aligned(x+82, y+52, 17, secondary, r.Dx()-118, false, choose(portrait && !event.CanView(), "Viewing permission unavailable", "Synthetic ring observed"), true)
	if portrait {
		v.cameraKey(r.Max.X-138, y+2, 116, "Dismiss", "quiet", false)
		return
	}
	detail := choose(event.CanView(), "Select the camera to request viewing.", "Viewing permission unavailable.")
	v.aligned(x, y+120, 17, cameraAccent, r.Dx()-43, false, detail, true)
	v.cameraKey(x, y+149, 122, "Dismiss", "quiet", false)
}

func (v *View) cameraCatalog(r image.Rectangle, m Model) {
	c := m.Viewer
	v.aligned(r.Min.X+22, r.Min.Y+33, 24, ink, r.Dx()-48, true, "Shared cameras", true)
	if c.List[0].ID == 0 {
		v.aligned(r.Min.X+22, r.Min.Y+78, 18, secondary, r.Dx()-48, false, choose(c.Source == nil, "Catalog unavailable", "No cameras to display"), true)
		return
	}
	start := 0
	if m.Nav.Depth == 0 && m.Nav.Offset < len(c.List) && c.List[m.Nav.Offset].ID != 0 {
		start = m.Nav.Offset
	}
	if m.Nav.Depth == 0 {
		if start > 0 {
			v.cameraKey(r.Max.X-270, r.Min.Y+5, 117, "Previous", "Previous", false)
		}
		if start+camerasPerPage < len(c.List) && c.List[start+camerasPerPage].ID != 0 {
			v.cameraKey(r.Max.X-141, r.Min.Y+5, 117, "Next", "Next", false)
		}
	}
	cols := choose(m.Portrait, 2, 4)
	gap := 12
	width := (r.Dx() - 44 - (cols-1)*gap) / cols
	for i, device := range c.List[start:min(start+camerasPerPage, len(c.List))] {
		if device.ID == 0 {
			break
		}
		x := r.Min.X + 22 + i%cols*(width+gap)
		y := r.Min.Y + 74 + i/cols*116
		selected := device.ID == c.Selected
		v.box(x, y, width, 106, 19, choose(selected, 0xcbd0f8, 0xeef1ff), .94, false)
		kind, icon := cameraKind(device)
		v.cameraGlyph(x+44, y+53, icon)
		label, tone := cameraStatus(device)
		v.aligned(x+86, y+26, 20, ink, width-95, true, device.Name, true)
		v.aligned(x+86, y+54, 15, secondary, width-95, false, kind+choose(device.Location != "", "  /  "+device.Location, ""), true)
		v.aligned(x+86, y+81, 16, tone, width-95, true, label, true)
		if m.Nav.Depth == 0 {
			v.hit(x, y, width, 106, "camera/"+strconv.Itoa(int(device.ID)))
		}
	}
}

func (v *View) cameraControls(r image.Rectangle, c Viewer, portrait bool) {
	x, y, w := r.Min.X+18, r.Min.Y+28, r.Dx()-36
	cam := c.List.Get(c.Selected)
	if cam.ID == 0 {
		v.aligned(x, y, 20, ink, w, true, "Camera viewer", true)
		v.aligned(x, y+40, 17, secondary, w, false, "Choose a room below to view.", true)
		v.aligned(x, y+73, 17, secondary, w, false, "Images may be retained by HA.", true)
		return
	}
	sensor := func(s string) string {
		if s == "on" || s == "off" {
			return s
		}
		return "-"
	}
	v.aligned(x, y, 18, ink, w, true, "Motion "+sensor(cam.Motion)+"    /    Person "+sensor(cam.Person), true)
	if c.State != "Viewing" {
		v.aligned(x, y+42, 17, secondary, w, false, "Controls available while viewing.", true)
		return
	}
	y += 24
	cols := choose(portrait, 4, 2)
	width := (w+8)/cols - 8
	for i, d := range cam.Directions {
		if d != "" {
			v.cameraKey(x+i%cols*(width+8), y+i/cols*72, width, map[string]string{"left": "Pan left", "right": "Pan right", "up": "Tilt up", "down": "Tilt down"}[d], d, false)
		}
	}
	y += choose(portrait, 72, 144)
	if preset := cam.Presets[c.Preset]; preset != "" {
		if cam.Presets[1] != "" {
			v.cameraKey(x, y, w-105, preset+"  >", "next-preset", false)
		} else {
			v.aligned(x, y+30, 18, ink, w-110, false, preset, true)
		}
		v.cameraKey(x+w-96, y, 96, "Go", "preset", true)
		y += 72
	}
	v.aligned(x, y+22, 18, cameraAccent, w, false, c.Feedback, true)
}

func cameraSoftRects(portrait, detail, full bool) (heading, media, side image.Rectangle) {
	if portrait {
		if full {
			return rect(28, 108, 744, 74), rect(28, 200, 744, 846), rect(28, 1066, 744, 80)
		}
		if detail {
			return rect(28, 108, 744, 74), rect(28, 200, 744, 420), rect(28, 640, 744, 506)
		}
		return rect(28, 108, 744, 74), rect(28, 200, 744, 440), rect(28, 660, 744, 486)
	}
	if full {
		return rect(32, 108, 1216, 74), rect(32, 194, 1216, 414), rect(32, 622, 1216, 58)
	}
	if detail {
		return rect(32, 108, 880, 74), rect(32, 196, 880, 484), rect(932, 108, 316, 572)
	}
	return rect(32, 108, 1216, 74), rect(32, 200, 800, 480), rect(852, 200, 396, 480)
}

// CameraViewport is the same logical region reserved by cameraDetail.
// The hardware surface fits the source aspect ratio inside it.
func (m *Model) CameraViewport() image.Rectangle {
	if m.Page != "cameras" || m.Viewer.State != "Viewing" || m.Viewer.Token == 0 || !m.Viewer.List.Get(m.Viewer.Selected).CanView() {
		return image.Rectangle{}
	}
	if pilotBuild && m.Prefs.Native {
		_, media, _ := cameraSoftRects(m.Portrait, true, m.Viewer.Full)
		return media.Inset(10)
	}
	if m.Viewer.Full {
		w, h := 1280, 800
		if m.Portrait {
			w, h = h, w
		}
		return rect(35, 138, w-70, h-244)
	}
	return cameraMedia(cameraGeometry(m.Portrait, true).primary)
}
