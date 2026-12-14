package glass

import (
	"github.com/ygelfand/LANovo/internal/house"
	slot "github.com/ygelfand/libcountertop/pkg/runtime/remember"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestHouseLayout(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.json")
	open := func() slot.Slot[Layout] {
		s, e := slot.Open(path)
		if e != nil {
			t.Fatal(e)
		}
		return slot.NewSlot[Layout](s, "lab")
	}
	var m Model
	m.LoadLayout(open())
	m.House.Catalog = house.Fixture().Discover()
	for _, a := range []string{"Apps", "house", "Customize", "Widgets", "add/device/light.desk", "Edit 3", "up", "Edit 1", "remove", "Pin devices", "pin/sensor.air", "Back", "Pin apps", "app/house"} {
		m.Apply(a)
	}
	m.SaveLayout(open())
	var next Model
	next.LoadLayout(open())
	if next.House.Layout != m.House.Layout || next.House.Widgets[1] != "device/light.desk" || next.House.Favorites[0] != "sensor.air" || next.House.Apps[0] != "house" {
		t.Fatal(next.House.Layout)
	}
	m.Apply("Household apps")
	_, list := m.cards()
	if list[0].value != "420 W" || list[2].action != "" {
		t.Fatal(list)
	}
	m.Day = &Daily{}
	m.HouseholdEvents(time.Time{})
	m.HouseholdEvents(time.Time{})
	m.Apply("Notifications")
	n := &m.Tools.Inbox.items[0]
	for _, op := range []string{"View/", "Ack/", "Dismiss/"} {
		m.Apply(op + n.id())
	}
	l := house.Fixture()
	l.Rows[9].Device.Offline = false
	m.House.Catalog = l.Discover()
	m.HouseholdEvents(time.Time{})
	if m.Tools.Inbox.count != 1 || !n.resolved || !n.dismissed || !n.acknowledged || !n.viewed {
		t.Fatal(*n)
	}
}
func TestHouseConcurrent(t *testing.T) {
	l := house.Fixture()
	var wg sync.WaitGroup
	stop := l.Subscribe(func(c *house.Catalog) {
		if c.Count > house.Limit {
			t.Error("limit")
		}
	})
	for range 8 {
		wg.Add(1)
		go func() { defer wg.Done(); l.Change(func(l *house.Lab) { l.Rows[0].Device.Revision++ }); l.Discover() }()
	}
	wg.Wait()
	stop()
	if l.Discover().Epoch != 9 {
		t.Fatal("lost update")
	}
}
func BenchmarkHouse(b *testing.B) {
	l := house.Fixture()
	var m Model
	m.House.Catalog = l.Discover()
	m.House.Widgets[0] = "This room"
	m.Apply("house")
	var v View
	now := time.Unix(10, 0)
	v.Draw(m, now)
	bench := func(name string, fn func()) {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				fn()
			}
		})
	}
	bench("Dashboard", func() { v.Draw(m, now) })
	stop := l.Subscribe(func(c *house.Catalog) { m.House.Catalog = c })
	defer stop()
	bench("Update", func() { l.Change(func(l *house.Lab) { l.Rows[1].Device.Revision++ }) })
	bench("Widget", func() { m.widget("This room") })
	bench("Navigation", func() { m.Apply("Rooms"); m.Apply("Back"); m.Apply("Home"); m.Apply("house") })
	m.Media.Active = true
	m.Day = &Daily{}
	bench("MediaAndNotice", func() { m.HouseholdEvents(now); v.Draw(m, now) })
	s := house.VideoFixture()
	m.SyncVideo(s, true)
	m.Apply("Apps")
	m.Apply("cameras")
	m.Apply("camera/1")
	bench("VideoLifecycle", func() { m.Apply("watch"); m.SyncVideo(s, true); m.SyncVideo(s, true); v.Draw(m, now); m.StopVideo() })
	m.Apply("watch")
	m.SyncVideo(s, true)
	m.SyncVideo(s, true)
	defer m.StopVideo()
	bench("VideoFrame", func() { m.SyncVideo(s, true); v.Draw(m, now) })
}

func TestHouseTouch(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		var m Model
		m.Portrait = portrait
		m.House.Catalog = house.Fixture().Discover()
		m.House.Widgets = [6]string{"This room", "Favorites", "Availability"}
		s := house.VideoFixture()
		m.SyncVideo(s, true)
		var v View
		for _, a := range []string{"house", "Rooms", "area/studio", "device/light.desk", "set/1/65", "submit", "Home", "Apps", "cameras", "camera/1", "watch", "Full", "Stop", "Back"} {
			if !(portrait && m.Page == "") {
				v.Draw(m, time.Unix(1, 0))
				if !findTap(&v, a) && !findSliderTap(&v, a) {
					t.Fatalf("portrait=%v page=%s missing %q", portrait, m.Page, a)
				}
			}
			m.Apply(a)
			m.SyncVideo(s, true)
			m.SyncVideo(s, true)
		}
	}
}
