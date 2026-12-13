package glass

import (
	"github.com/ygelfand/LANovo/internal/house"
	"image"
	"testing"
	"time"
)

func TestHouseCamera(t *testing.T) {
	for _, cause := range []string{"sleep", "call", "timer", "alarm", "rotate", "listen", "speak", "leave", "revoke", "failure", "cancel", "overlay"} {
		t.Run(cause, func(t *testing.T) {
			s := house.VideoFixture()
			var m Model
			m.House.Catalog = house.Fixture().Discover()
			m.SyncVideo(s, true)
			if s.Open(4) != 0 || s.Open(3) != 0 || m.Viewer.List[3].Name != "" {
				t.Fatal("disclosure")
			}
			m.Apply("Apps")
			m.Apply("cameras")
			m.Apply("camera/1")
			m.SyncVideo(s, true)
			if m.Viewer.Token != 0 {
				t.Fatal("auto started")
			}
			m.Apply("watch")
			m.SyncVideo(s, true)
			token := m.Viewer.Token
			if token == 0 || m.Viewer.State != "Loading" {
				t.Fatal(m.Viewer)
			}
			if cause == "cancel" {
				m.Apply("Back")
			} else {
				m.Media.Active = true
				m.SyncVideo(s, true)
				m.Apply("Full")
				if !m.Viewer.Full || m.Viewer.State != "Viewing" {
					t.Fatal("stream")
				}
				Render(m, time.Now())
			}
			switch cause {
			case "call":
				m.Line.State = "ringing"
			case "timer":
				m.Day = &Daily{TimerRinging: true}
			case "alarm":
				m.Day = &Daily{AlarmRinging: true}
			case "rotate":
				m.Portrait = true
			case "listen", "speak":
				m.Phase = cause
			case "leave":
				m.Apply("Home")
			case "revoke":
				s.Revoke(1)
			case "failure":
				s.Close(token)
			case "overlay":
				m.Bulletins.Health = "Test"
				m.Bulletins.Active = "Visual test"
				if Render(m, time.Now()).Tap(640, 44) != "Notifications" {
					t.Fatal("overlay")
				}
				m.Day = &Daily{}
				m.Apply("Notifications")
			}
			m.SyncVideo(s, cause != "sleep")
			if m.Viewer.Token != 0 || s.Present(token, image.NewRGBA(image.Rect(0, 0, 2, 2)), image.Rect(0, 0, 2, 2)) {
				t.Fatal("leak")
			}
			if cause == "failure" {
				m.Apply("watch")
				m.SyncVideo(s, true)
				s.Close(token)
				m.SyncVideo(s, true)
				if m.Viewer.State != "Viewing" {
					t.Fatal("retry")
				}
				m.StopVideo()
			}
		})
	}
}
func TestHouseDoorbell(t *testing.T) {
	var m Model
	m.SyncVideo(house.VideoFixture(), true)
	for _, id := range []uint16{4, 2, 1, 1} {
		m.Doorbell(DoorbellEvent{id, 42, true}, time.Time{})
	}
	if m.Tools.Inbox.count != 1 || m.Viewer.Ring != 1 || m.Viewer.Token != 0 {
		t.Fatal("event")
	}
	m.Doorbell(DoorbellEvent{1, 42, false}, time.Time{})
	if !m.Tools.Inbox.items[0].resolved {
		t.Fatal("unresolved")
	}
}

type unsafeCamera struct{ *house.Pattern }

func (s *unsafeCamera) DiscoverCameras() house.Cameras {
	c := s.Pattern.DiscoverCameras()
	c[0].Name = "rtsp://user:secret@fixture.invalid/"
	return c
}
func (s *unsafeCamera) Poll(uint64) string { return "https://fixture.invalid/?token=secret" }
func TestHouseRedaction(t *testing.T) {
	s := &unsafeCamera{house.VideoFixture()}
	var m Model
	m.SyncVideo(s, true)
	for _, a := range []string{"Apps", "cameras", "camera/1", "watch"} {
		m.Apply(a)
	}
	m.SyncVideo(s, true)
	m.SyncVideo(s, true)
	if m.Viewer.List[0].Name != "Camera" || m.Viewer.State != "Stream failed" || m.Viewer.Token != 0 {
		t.Fatal("raw metadata")
	}
}
