package glass

import (
	"fmt"
	"github.com/ygelfand/LANovo/internal/house"
	"github.com/ygelfand/libcountertop/pkg/display/cameraview"
	"image"
	"regexp"
	"slices"
	"time"
)

// Only display-safe aliases cross into Glass. Stream failures are fixed labels.
var cameraAlias = regexp.MustCompile("^[[:alnum:]][[:alnum:] _-]{0,35}$")

type Viewer struct {
	LastRing       uint64
	Source         house.Video
	List           house.Cameras
	Selected, Ring uint16
	Token, Frame   uint64
	State          string
	Full, Portrait bool
	Stars          [8]uint16
}

func (m *Model) StopVideo() {
	v := &m.Viewer
	if v.Token != 0 {
		v.Source.Close(v.Token)
	}
	v.Token = 0
	v.Full = false
	v.State = ""
}
func (m *Model) SyncVideo(src house.Video, awake bool) {
	v := &m.Viewer
	if v.Source != src {
		m.StopVideo()
		v.Source = src
	}
	v.List = src.DiscoverCameras()
	for i, c := range v.List {
		if !c.Allowed || c.ID == 0 {
			v.List[i] = house.Camera{}
			continue
		}
		if !cameraAlias.MatchString(c.Name) {
			v.List[i].Name = "Camera"
		}
	}
	if v.Ring != 0 && !v.List.Get(v.Ring).Doorbell {
		m.syncEvent(time.Time{}, "Doorbell", "", "", "", banner)
		v.Ring = 0
	}
	if !awake || m.Page != "cameras" || m.alerting() || m.Line.busy() || m.Nav.Result != "" || m.Phase != "" || v.Portrait != m.Portrait {
		m.StopVideo()
		v.Portrait = m.Portrait
		return
	}
	if !v.List.Get(v.Selected).Available {
		m.StopVideo()
		return
	}
	switch v.State {
	case "Opening":
		v.Token = src.Open(v.Selected)
		v.State = "Loading"
		if v.Token == 0 {
			v.State = "Access denied"
		}
	case "Loading", "Viewing":
		v.State = src.Poll(v.Token)
		v.Frame++
		if v.State != "Viewing" && v.State != "Loading" {
			v.State = "Stream failed"
			src.Close(v.Token)
			v.Token = 0
			v.Full = false
		}
	}
}
func (m Model) cameraCards() (string, []homeCard) {
	v := m.Viewer
	var list []homeCard
	if m.Nav.route() == "" {
		for _, fav := range []bool{true, false} {
			for _, c := range v.List {
				if !c.Allowed || slices.Contains(v.Stars[:], c.ID) != fav {
					continue
				}
				label := choose(c.Available, "Available", "Unavailable")
				if fav {
					label = "Favorite  /  " + label
				}
				if v.Ring == c.ID {
					label = "Doorbell ringing"
				}
				list = append(list, homeCard{c.Name, label, fmt.Sprintf("camera/%d", c.ID), "lens"})
			}
		}
		if len(list) == 0 {
			return "No authorized cameras", nil
		}
		return "Cameras", list
	}
	c := v.List.Get(v.Selected)
	if !c.Allowed {
		return "Access restricted", nil
	}
	if !c.Available {
		return c.Name, []homeCard{{"Unavailable", "Camera offline", "", "cloud"}}
	}
	if v.Ring == c.ID {
		list = append(list, homeCard{"Doorbell ringing", "Dismiss event", "quiet", "bell"})
	}
	label := fallback(v.State, "Ready")
	return c.Name, append(list, homeCard{label, choose(v.Token != 0, "Cancel", "Start viewing"), "watch", "lens"}, homeCard{"Favorite", choose(slices.Contains(v.Stars[:], c.ID), "Remove", "Add"), "star", "bell"})
}
func (m *Model) cameraAction(a string) string {
	v := &m.Viewer
	switch a {
	case "Back":
		if v.Full {
			v.Full = false
			return ""
		}
		m.StopVideo()
		m.Nav.pop()
	case "Full":
		v.Full = !v.Full
	case "Stop":
		m.StopVideo()
	case "watch":
		if v.Token != 0 {
			m.StopVideo()
		} else if v.List.Get(v.Selected).Available {
			v.State = "Opening"
		}
	case "quiet":
		m.syncEvent(time.Time{}, "Doorbell", "", "", "", banner)
		v.Ring = 0
	case "star":
		if v.List.Get(v.Selected).Allowed {
			toggle(v.Stars[:], v.Selected)
			return "house-save"
		}
	default:
		_, cards := m.cameraCards()
		for _, c := range cards {
			if a != "" && a == c.action {
				fmt.Sscanf(a, "camera/%d", &v.Selected)
				m.Nav.push(a)
				break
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
func (v *View) video(m Model) bool {
	c := m.Viewer
	if c.State != "Viewing" || c.Token == 0 {
		return false
	}
	w, h := v.Rect.Dx(), v.Rect.Dy()
	x := min(w-60, 896)
	if c.Full {
		x = w
	}
	rect := cameraview.Collage([]float64{16.0 / 9}, float64(w), float64(h), float64(x)*9/16, 0)[0][0]
	if !c.Source.Present(c.Token, v.RGBA, image.Rect(rect.X, rect.Y, rect.X+rect.W, rect.Y+rect.H)) {
		return false
	}
	v.panel(w/2-218, 22, 436, 65, 28)
	v.text(w/2, 54, 22, ink, 412, true, c.List.Get(c.Selected).Name+"  /  Synthetic video")
	v.button(w/2-200, h-92, 190, "Stop", "Stop")
	v.button(w/2+10, h-92, 190, choose(c.Full, "Fit", "Full screen"), "Full")
	return true
}

// Ring events have no URL or action payload and never start a view.
type DoorbellEvent struct {
	Camera     uint16
	Occurrence uint64
	Active     bool
}

func (m *Model) Doorbell(e DoorbellEvent, now time.Time) {
	c := m.Viewer.List.Get(e.Camera)
	if !c.Doorbell || !c.Allowed || e.Occurrence == 0 {
		return
	}
	if e.Active {
		if e.Occurrence <= m.Viewer.LastRing {
			return
		}
		m.Viewer.LastRing = e.Occurrence
		m.Viewer.Ring = e.Camera
		m.syncEvent(now, "Doorbell", fmt.Sprint(e.Camera, "/", e.Occurrence), "Simulation / Doorbell", "Open Cameras to choose a view.", banner)
	} else if m.Viewer.Ring == e.Camera && e.Occurrence == m.Viewer.LastRing {
		m.Viewer.Ring = 0
		m.syncEvent(now, "Doorbell", "", "", "", banner)
	}
}
