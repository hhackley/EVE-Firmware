package glass

import (
	"bytes"
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/ygelfand/LANovo/internal/house"
)

func findSliderTap(v *View, action string) bool {
	for _, s := range v.sliders[:v.sliderCount] {
		for x := s.Min.X; x < s.Max.X; x++ {
			if v.Tap(x, s.Min.Y) == action {
				return true
			}
		}
	}
	return false
}

func houseRoute(src *house.Lab, actions ...string) Model {
	m := Model{}
	m.ObserveHouse(src.Discover(), false)
	m.Apply("house")
	for _, a := range actions {
		m.Apply(a)
	}
	return m
}

func TestSmartHomeProjectionEquality(t *testing.T) {
	src := house.Fixture()
	full := src.Discover()
	hidden := src.Rows[10]
	hidden.Entity.Area, hidden.Entity.AreaID = "Private room", "private"
	src.Rows = append(src.Rows, hidden)
	withHidden := src.Discover()
	if *full != *withHidden {
		t.Fatal("unauthorized row changed the projection")
	}
	for _, p := range []bool{false, true} {
		for _, route := range [][]string{nil, {"Rooms"}, {"Favorites"}, {"All devices"}, {"Sensors"}, {"Lighting", "device/light.desk"}} {
			m := houseRoute(src, route...)
			m.Portrait = p
			m.House.Favorites = [8]string{"sensor.air", hidden.Entity.ID}
			var a, b View
			m.House.Catalog = full
			a.Draw(m, instant)
			m.House.Catalog = withHidden
			b.Draw(m, instant)
			if !bytes.Equal(a.Pix, b.Pix) || !slices.Equal(a.targets, b.targets) || a.sliders != b.sliders {
				t.Fatal("unauthorized row changed pixels or touch geometry", route, p)
			}
		}
	}
}

func TestSmartHomeTouchBoundsAndCapabilities(t *testing.T) {
	for _, portrait := range []bool{false, true} {
		src := house.Fixture()
		m := houseRoute(src, "Lighting", "device/light.desk")
		m.Portrait = portrait
		var v View
		v.Draw(m, instant)
		if v.sliderCount != 2 || !findSliderTap(&v, "set/1/5") || !findSliderTap(&v, "set/1/100") {
			t.Fatal("slider bounds", portrait)
		}
		for i, a := range v.targets {
			if !a.Rectangle.In(v.Rect) {
				t.Fatal("offscreen target", a)
			}
			for _, b := range v.targets[i+1:] {
				if a.Rectangle.Overlaps(b.Rectangle) {
					t.Fatal("overlapping targets", a, b)
				}
			}
			for _, b := range v.sliders[:v.sliderCount] {
				if a.Rectangle.Overlaps(b.Rectangle) {
					t.Fatal("overlapping slider", a, b)
				}
			}
		}
		slider := v.sliders[0]
		m.Apply(v.Tap(slider.Max.X-1, slider.Min.Y))
		if m.House.Request.Value != 100 || m.House.Result != house.Requested {
			t.Fatal(m.House.Command)
		}
		src.Change(func(l *house.Lab) {
			l.Rows[0].Device.Controls[house.Brightness] = house.Capability{}
			l.Rows[0].Device.Controls[house.Kelvin] = house.Capability{}
			l.Rows[0].Device.Controls[house.Color] = house.Capability{}
		})
		m.ObserveHouse(src.Discover(), false)
		m.Apply("Back")
		m.Apply("house")
		m.Apply("Lighting")
		m.Apply("device/light.desk")
		v.Draw(m, instant)
		if v.sliderCount != 0 || findTap(&v, "submit") || !findTap(&v, "set/0/0") {
			t.Fatal("power-only light")
		}

		m = houseRoute(house.Fixture(), "Sensors", "device/sensor.air")
		m.Portrait = portrait
		v.Draw(m, instant)
		for _, t0 := range v.targets {
			if strings.HasPrefix(t0.action, "set/") {
				t.Fatal("sensor gained control")
			}
		}
		if v.sliderCount != 0 {
			t.Fatal("old slider survived route change")
		}
	}
}

func TestSmartHomeLifecycleAndPrivacy(t *testing.T) {
	src := house.Fixture()
	m := houseRoute(src, "Climate", "device/climate.hall")
	for _, a := range []string{"set/4/100", "set/5/4", "set/260/22", "set/4/23tail"} {
		m.Apply(a)
	}
	if m.House.Result != "" {
		t.Fatal("invalid setpoint or mode passed")
	}
	m.Apply("set/4/23")
	m.Apply("submit")
	q := m.House.Request
	for range 20 {
		m.Apply("set/4/24")
		m.Apply("submit")
	}
	if m.House.Request != q {
		t.Fatal("input replaced in-flight request")
	}
	m.Advance(src)
	if m.House.Result != house.Accepted || m.House.Catalog.Devices[1].Controls[house.Target].Current != 22 {
		t.Fatal("acceptance changed observed value")
	}
	if !src.UpdateReading(q.ID, q.Epoch, q.Revision, "20 C / Idle") {
		t.Fatal("external update rejected")
	}
	m.ObserveHouse(src.Discover(), false)
	src.Observe(q)
	m.Advance(src)
	if m.House.Result != house.Accepted {
		t.Fatal("unrelated observation confirmed request")
	}
	for range 5 {
		m.Advance(src)
	}
	if m.House.Result != house.Unknown {
		t.Fatal("missing uncertainty")
	}
	m.Apply("Back")
	m.Apply("device/climate.hall")
	if m.House.Request.ID != "" {
		t.Fatal("navigation retained request")
	}
	m.Apply("set/4/24")
	m.Apply("submit")
	m.House.Favorites[0] = q.ID
	m.House.Widgets[0] = "device/" + q.ID
	m.House.Widgets[1] = "area/hall"
	src.Change(func(l *house.Lab) { l.Status = "Disconnected" })
	m.ObserveHouse(src.Discover(), false)
	src.Change(func(l *house.Lab) { l.Status = "Connected"; l.Rows[1].Visible = false })
	m.ObserveHouse(src.Discover(), false)
	for _, a := range []string{"device/" + q.ID, "set/4/24", "submit"} {
		m.Apply(a)
	}
	m.Advance(src)
	if m.House.Command != (Command{}) || m.Nav.Depth != 0 || m.House.Favorites[0] != "" || m.House.Widgets[0] != "" || m.House.Widgets[1] != "" || src.Authorize(q) {
		t.Fatal("lost scope retained actions or protected history")
	}
}

func TestSmartHomeDropsWithdrawnNotice(t *testing.T) {
	src := house.Fixture()
	m := houseRoute(src)
	m.Day = &Daily{ClockValid: true}
	m.HouseholdEvents(instant)
	m.Apply("Notifications")
	m.Apply("View/1.1")
	if m.Tools.SelectedNotice == "" {
		t.Fatal("expected a synthetic offline notice")
	}
	src.Change(func(l *house.Lab) { l.Rows[9].Visible = false })
	m.ObserveHouse(src.Discover(), false)
	if m.Tools.Inbox.count != 0 || m.Tools.SelectedNotice != "" || m.Nav.route() == "Details" {
		t.Fatal("withdrawn notice retained history")
	}
}

func TestSmartHomeReducedMotionAndInterrupt(t *testing.T) {
	src := house.Fixture()
	m := houseRoute(src, "Lighting", "device/light.desk")
	m.Apply("set/0/0")
	m.Apply("submit")
	var a, b View
	a.Draw(m, instant)
	m.Reduced = true
	b.Draw(m, instant)
	if !bytes.Equal(a.Pix, b.Pix) || !slices.Equal(a.targets, b.targets) {
		t.Fatal("static layout changed under reduced motion")
	}
	m.Observe(Line{State: "ringing"})
	b.Draw(m, instant)
	if b.sliderCount != 0 || b.Tap(0, 0) != "" || slices.ContainsFunc(b.targets, func(t target) bool {
		return strings.HasPrefix(t.action, "set/") || t.action == "submit" || t.Rectangle.Empty() || !t.Rectangle.In(image.Rect(0, 0, W, H))
	}) {
		t.Fatal("interruption retained household targets")
	}
	m.Advance(src)
	if m.House.Result != house.Denied {
		t.Fatal("interrupted action dispatched")
	}
}

func TestSmartHomeAreaIdentityAndPaging(t *testing.T) {
	src := house.Fixture()
	src.Change(func(l *house.Lab) {
		l.Rows[1].Entity.Area = "Studio"
	})
	m := houseRoute(src, "Rooms")
	_, cards := m.cards()
	if !slices.ContainsFunc(cards, func(c homeCard) bool { return c.action == "area/studio" && c.title == "Studio" }) ||
		!slices.ContainsFunc(cards, func(c homeCard) bool { return c.action == "area/hall" && c.title == "Studio" }) {
		t.Fatal("explicit area IDs merged under the same alias")
	}
	m.Apply("area/hall")
	if _, cards = m.cards(); len(cards) != 5 || slices.ContainsFunc(cards, func(c homeCard) bool { return c.action == "device/light.desk" }) {
		t.Fatal("area includes a device outside its assigned ID")
	}

	for _, portrait := range []bool{false, true} {
		m := houseRoute(src, "All devices")
		m.Portrait = portrait
		var v View
		count := func() int {
			n := 0
			for _, hit := range v.targets {
				if strings.HasPrefix(hit.action, "device/") {
					n++
				}
			}
			return n
		}
		v.Draw(m, instant)
		if !findTap(&v, "Next") || count() != 9 {
			t.Fatal("first page is unbounded or missing its link")
		}
		m.Apply("Next")
		v.Draw(m, instant)
		if !findTap(&v, "Previous") || findTap(&v, "Next") || count() != src.Discover().Count-9 {
			t.Fatal("last page bounds")
		}
	}
}
