package glass

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ygelfand/LANovo/internal/house"
)

// The lab supplies fixed aliases. Keep malformed data out of the renderer.
var cameraAlias = regexp.MustCompile("^[[:alnum:]][[:alnum:] _-]{0,35}$")

const cameraDetailRoute = "Camera detail"
const camerasPerPage = 4

type Viewer struct {
	LastRing                                       uint64
	Freshness, Feedback                            string
	Preset                                         int
	Source                                         house.Video
	List                                           house.Cameras
	Selected, Ring, EventCamera                    uint16
	Token, Frame                                   uint64
	State                                          string
	Enabled, Full, Portrait, Blocked, Disconnected bool
	Stars                                          [8]uint16
}

func (m *Model) StopVideo() {
	v := &m.Viewer
	if v.Token != 0 {
		v.Source.Close(v.Token)
	}
	v.Token, v.Frame = 0, 0
	v.Full = false
	v.Freshness, v.Feedback, v.Preset = "", "", 0
	v.State = ""
}

func (m *Model) forgetCameraEvent() {
	q := &m.Tools.Inbox
	for _, n := range q.items[:q.count] {
		if n.source == "Doorbell" && n.id() == m.Tools.SelectedNotice {
			m.Tools.SelectedNotice = ""
			if m.Page == "Notifications" && m.Nav.route() == "Details" {
				m.Nav.pop()
			}
		}
	}
	m.dropSource("Doorbell", nil)
	m.Viewer.Ring, m.Viewer.EventCamera = 0, 0
}

// InvalidateVideo is the scope/visibility barrier for the lab adapter.
func (m *Model) InvalidateVideo() {
	v := &m.Viewer
	m.StopVideo()
	m.forgetCameraEvent()
	v.Selected, v.LastRing = 0, 0
	v.List, v.Stars = house.Cameras{}, [8]uint16{}
	m.House.Stars = [8]uint16{}
	if m.Page == "cameras" {
		m.Nav = Navigation{}
	}
}

func cameraProjection(src house.Video) house.Cameras {
	var list house.Cameras
	if src == nil {
		return list
	}
	n := 0
	for _, c := range src.DiscoverCameras() {
		if !c.Allowed || !c.Metadata || c.ID == 0 || list.Get(c.ID).ID != 0 {
			continue
		}
		if !cameraAlias.MatchString(c.Name) {
			c.Name = "Camera"
		}
		if !cameraAlias.MatchString(c.Location) {
			c.Location = ""
		}
		list[n] = c
		n++
	}
	return list
}

func (v Viewer) CatalogCurrent() bool { return v.List == cameraProjection(v.Source) }

func (m *Model) SyncVideo(src house.Video, awake bool) {
	m.UpdateVideo(src, awake, true)
}

// UpdateVideo reconciles authority on every build. Only the cadence owner
// asks the source to produce a frame.
func (m *Model) UpdateVideo(src house.Video, awake, sampleFrame bool) {
	v := &m.Viewer
	v.Enabled = true
	if v.Source != src {
		if v.Source != nil {
			m.InvalidateVideo()
		}
		v.Source = src
	}
	if !awake {
		m.InvalidateVideo()
		return
	}
	v.List = cameraProjection(src)
	for i, id := range v.Stars {
		if id != 0 && v.List.Get(id).ID == 0 {
			v.Stars[i] = 0
			m.House.Stars[i] = 0
		}
	}
	ring := v.List.Get(v.EventCamera)
	if v.EventCamera != 0 && (!ring.Doorbell || !ring.Event) {
		m.forgetCameraEvent()
	}
	if m.Page != "cameras" {
		v.Portrait = m.Portrait
		m.StopVideo()
		v.Selected = 0
		return
	}
	c := v.List.Get(v.Selected)
	if v.Selected != 0 && c.ID == 0 {
		m.StopVideo()
		v.Selected = 0
		v.State = "Access restricted"
	}
	busy := m.alerting() || m.Line.busy() || m.Nav.Result != ""
	rotated := v.Portrait != m.Portrait
	v.Portrait = m.Portrait
	if busy || !m.Prefs.Native && (m.Phase != "" || rotated) {
		if v.Token != 0 || v.State == "Opening" {
			m.StopVideo()
			v.State = "Interrupted"
		}
		v.Portrait = m.Portrait
		return
	}
	if !c.CanView() {
		if v.Token != 0 || v.State == "Opening" {
			m.StopVideo()
			v.State = "Interrupted"
		}
		return
	}
	switch v.State {
	case "Opening":
		v.Token = src.Open(c.ID)
		v.State = "Loading"
		if v.Token == 0 {
			v.State = "Access denied"
		}
	case "Loading", "Viewing":
		if !sampleFrame {
			return
		}
		switch src.Poll(v.Token) {
		case "Viewing":
			v.State = "Viewing"
			v.Frame++
		case "Loading":
			v.State = "Loading"
		case "Interrupted":
			m.StopVideo()
			v.State = "Interrupted"
		default:
			m.StopVideo()
			v.State = "Stream failed"
		}
	}
}

func (m *Model) cameraAction(a string) string {
	v := &m.Viewer
	c := v.List.Get(v.Selected)
	switch a {
	case "stop-voice":
		if m.Prefs.Native && m.Phase != "" {
			return "Stop"
		}
	case "last-event", "refresh-camera", "left", "right", "up", "down", "preset", "next-preset":
		if !m.Prefs.Native || v.Token == 0 || v.Full || v.State != "Viewing" || !c.CanView() || !v.CatalogCurrent() || m.alerting() {
			return ""
		}
		if a == "last-event" && c.Event || a == "refresh-camera" || slices.Contains(c.Directions[:], a) {
			return a
		}
		if c.Presets[v.Preset] != "" {
			if a == "preset" {
				return a
			}
			v.Preset = (v.Preset + 1) % len(c.Presets)
			if c.Presets[v.Preset] == "" {
				v.Preset = 0
			}
			v.Feedback = ""
		}
	case "Back":
		if v.Full {
			v.Full = false
			return ""
		}
		m.StopVideo()
		v.Selected = 0
		m.Nav.pop()
	case "Full":
		if v.Token != 0 && v.State == "Viewing" && c.CanView() {
			v.Full = !v.Full
		}
	case "Stop":
		if v.Token != 0 || v.State == "Opening" || v.State == "Loading" {
			m.StopVideo()
			v.State = "Stopped"
		}
	case "watch":
		if m.Nav.route() == cameraDetailRoute && v.Token == 0 && c.CanView() && (m.Prefs.Native || m.Phase == "") && v.CatalogCurrent() {
			v.State = "Opening"
		}
	case "quiet":
		if v.Ring != 0 {
			m.syncEvent(time.Time{}, "Doorbell", "", "", "", banner)
			v.Ring = 0
		}
	case "star":
		if c.ID != 0 {
			toggle(v.Stars[:], c.ID)
			return "house-save"
		}
	case "Previous":
		m.Nav.Offset = max(0, m.Nav.Offset-camerasPerPage)
	case "Next":
		if m.Nav.Offset+camerasPerPage < len(v.List) && v.List[m.Nav.Offset+camerasPerPage].ID != 0 {
			m.Nav.Offset += camerasPerPage
		}
	default:
		key, ok := strings.CutPrefix(a, "camera/")
		id, err := strconv.ParseUint(key, 10, 16)
		if ok && err == nil && m.Nav.Depth == 0 && v.List.Get(uint16(id)).ID != 0 && v.CatalogCurrent() {
			v.Selected = uint16(id)
			m.Nav.push(cameraDetailRoute)
			if m.Prefs.Native && v.List.Get(v.Selected).CanView() {
				v.State = "Opening"
			}
		}
	}
	return ""
}

func toggle[T comparable](slots []T, id T) {
	var zero T
	if i := slices.Index(slots, id); i >= 0 {
		slots[i] = zero
	} else if i := slices.Index(slots, zero); i >= 0 {
		slots[i] = id
	}
}

// The reviewed event contract carries only an ordered occurrence. The local
// inbox receives a generic synthetic summary without a camera ID or image.
type DoorbellEvent struct {
	Camera     uint16
	Occurrence uint64
	Active     bool
}

func (m *Model) Doorbell(e DoorbellEvent, now time.Time) {
	v := &m.Viewer
	c := v.List.Get(e.Camera)
	if !c.Doorbell || !c.Event || e.Occurrence == 0 || !v.CatalogCurrent() {
		return
	}
	if e.Active {
		if e.Occurrence <= v.LastRing {
			return
		}
		m.forgetCameraEvent()
		v.LastRing, v.Ring, v.EventCamera = e.Occurrence, e.Camera, e.Camera
		m.syncEvent(now, "Doorbell", strconv.FormatUint(e.Occurrence, 10), "Synthetic doorbell", "A doorbell event was observed.", banner)
	} else if v.Ring == e.Camera && e.Occurrence == v.LastRing {
		v.Ring = 0
		m.syncEvent(now, "Doorbell", "", "", "", banner)
	}
}
