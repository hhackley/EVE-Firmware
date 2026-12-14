package main

import (
	"github.com/ygelfand/LANovo/internal/announcement"
	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/house"
	"image"
	"time"
)

func housePreview() {
	now := time.Date(2026, 12, 13, 10, 24, 0, 0, time.UTC)
	manifest := collection{Fixture: "Glass host renderer. Synthetic authorized projections, mock requests, visual notices and video calibration pattern. No household connections or hardware.", Animations: map[string][]string{}}
	thumbs := map[string]*image.RGBA{}
	var files []string
	type group struct {
		name        string
		first, last int
	}
	var groups []group
	start := 0
	finish := func(name string) { groups = append(groups, group{name, start, len(files)}); start = len(files) }
	snap := func(id, label string, m glass.Model) {
		img := glass.Render(m, now).RGBA
		save(id, img)
		files = append(files, id+".png")
		manifest.Screens = append(manifest.Screens, capture{id + ".png", label, m.Page, "internal/glass/{household,control,cameras,customize,view,widgets,dayview}.go", img.Rect.Dx(), img.Rect.Dy()})
		thumbs[id] = scale(img, img.Rect.Dx()/2, img.Rect.Dy()/2)
	}
	l := house.Fixture()
	s := house.VideoFixture()
	base := glass.Model{Voice: true, Known: true, Demo: glass.Fixtures(now, 3), Media: glass.Playback{Enabled: true}, Line: glass.Line{Enabled: true}, Prefs: glass.Preferences{Enabled: true}}
	base.Management.Config.Name = "Display 01"
	base.Management.Config.Room = "Studio"
	base.Management.State = "Connected"
	base.ObserveDay(&glass.Daily{ClockValid: true, Connected: true, Weather: glass.Conditions{Temperature: "68 F", Title: "Clear"}}, now)
	base.House.Catalog = l.Discover()
	base.House.Layout = glass.Layout{Version: 1, Widgets: [6]string{"This room", "Favorites", "Availability"}, Favorites: [8]string{"light.desk", "sensor.air"}}
	base.SyncVideo(s, true)
	route := func(m glass.Model, actions ...string) glass.Model {
		for _, a := range actions {
			m.Apply(a)
		}
		return m
	}
	board := func(actions ...string) glass.Model { return route(route(base, "house"), actions...) }
	snap("Home", "Room summary", base)
	snap("Launcher", "Applications", route(base, "Apps"))
	m := base
	m.House.Widgets[0] = "device/light.desk"
	snap("Pinned", "Favorite device widget", m)
	m = base
	m.HouseholdEvents(now)
	m.Apply("Notifications")
	snap("Alerts", "Household alerts", m)
	m.Apply("View/1.1")
	snap("Notice", "Device alert details", m)
	disconnected := house.Fixture()
	disconnected.Status = "Disconnected"
	m = base
	m.House.Catalog = disconnected.Discover()
	snap("NoLink", "Home without integration", m)
	finish("Home")
	snap("Dashboard", "Shared dashboard", board())
	for _, p := range [][2]string{{"All", "All devices"}, {"Rooms", "Rooms"}, {"Room", "This room"}, {"Favorites", "Favorites"}, {"Usage", "Frequently used"}, {"Lights", "Lighting"}, {"Climate", "Climate"}, {"Sensors", "Sensors"}, {"Offline", "Availability"}} {
		snap(p[0], p[1], board(p[1]))
	}
	snap("Area", "Studio devices", board("Rooms", "area/studio"))
	for _, status := range []string{"Loading", "Disconnected", "Empty"} {
		src := house.Fixture()
		src.Status = status
		if status == "Empty" {
			src.Status = "Connected"
			src.Rows = nil
		}
		m = board()
		m.House.Catalog = src.Discover()
		snap(status, status, m)
	}
	finish("Dashboard")
	light := board("Lighting", "device/light.desk")
	snap("Light", "Desk lamp on", light)
	snap("Brightness", "Brightness request", route(light, "set/1/65"))
	snap("Tone", "White temperature request", route(light, "set/2/3400"))
	snap("Color", "Color request", route(light, "set/3/1"))
	climate := board("Climate", "device/climate.hall")
	snap("Thermostat", "Climate and fan modes", climate)
	snap("Target", "Setpoint request", route(climate, "set/4/23"))
	snap("Fan", "Ceiling fan", board("All devices", "device/fan.loft"))
	snap("Switch", "Switch", board("All devices", "device/switch.plug"))
	snap("Sensor", "Read-only air quality", board("Sensors", "device/sensor.air"))
	snap("Unavailable", "Offline light", board("Lighting", "device/light.hall"))
	m = route(light, "set/0/0")
	snap("Request", "Confirm power off", m)
	m.Apply("submit")
	snap("Pending", "Pending request", m)
	for _, result := range []house.Result{house.Failed, house.Unknown, house.Denied} {
		src := house.Fixture()
		src.Outcome = result
		if result == house.Denied {
			src.Rows[0].Device.Writable = false
		}
		a := m
		a.Advance(src)
		a.House.Catalog = src.Discover()
		snap(map[house.Result]string{house.Failed: "Failed", house.Unknown: "Unknown", house.Denied: "Denied"}[result], string(result), a)
	}
	m.Advance(l)
	snap("Accepted", "Accepted, still on", m)
	l.Observe(m.House.Request)
	m.House.Catalog = l.Discover()
	m.Advance(l)
	snap("Confirmed", "Confirmed off", m)
	finish("Controls")
	cameras := route(base, "Apps", "cameras")
	snap("Cameras", "Camera overview", cameras)
	snap("CameraOffline", "Camera unavailable", route(cameras, "camera/3"))
	m = route(cameras, "camera/1")
	snap("Selection", "Selected camera", m)
	m.Doorbell(glass.DoorbellEvent{Camera: 1, Occurrence: 1, Active: true}, now)
	snap("Doorbell", "Ring without auto-play", m)
	m.Apply("quiet")
	m.Apply("watch")
	m.SyncVideo(s, true)
	snap("Starting", "Loading stream", m)
	m.SyncVideo(s, true)
	snap("Viewing", "Synthetic video", m)
	m.Apply("Full")
	m.SyncVideo(s, true)
	snap("Full", "Full screen", m)
	overlay := m
	b := glass.Bulletin{View: announcement.View{Health: "Current"}}
	b.History[0] = announcement.Record{ID: "local-test", Priority: 3, Title: "Visual test", State: "Notification"}
	overlay.ObserveBulletins(b, now)
	snap("Overlay", "Visual notification", overlay)
	m.Portrait = true
	m.SyncVideo(s, true)
	m.Apply("watch")
	m.SyncVideo(s, true)
	m.SyncVideo(s, true)
	portraitVideo := glass.Render(m, now).RGBA
	m.Portrait = false
	m.SyncVideo(s, true)
	m.Apply("watch")
	m.SyncVideo(s, true)
	s.Close(m.Viewer.Token)
	m.SyncVideo(s, true)
	snap("StreamError", "Stream failure", m)
	s.Revoke(1)
	m.SyncVideo(s, true)
	snap("Restricted", "Permission revoked", m)
	finish("Cameras")
	custom := board("Customize")
	snap("Customize", "Customize dashboard", custom)
	snap("Widgets", "Widget selection", route(custom, "Widgets"))
	m = route(custom, "Edit 1")
	snap("Move", "Move or remove", m)
	m.Apply("up")
	snap("Order", "New widget order", m)
	snap("Pin", "Favorite devices", route(custom, "Pin devices"))
	snap("Apps", "Favorite applications", route(custom, "Pin apps", "app/media"))
	snap("Panels", "Mapped and missing integrations", board("Household apps"))
	snap("Energy", "Energy panel", board("Household apps", "device/sensor.power"))
	snap("Litter", "Litter-Robot source unavailable", route(base, "Apps", "litter"))
	finish("Customization")
	for _, p := range []struct {
		name string
		m    glass.Model
	}{{"Launcher", route(base, "Apps")}, {"Dashboard", board()}, {"Light", light}, {"Climate", climate}, {"Customize", custom}, {"Rooms", board("Rooms")}} {
		p.m.Portrait = true
		snap("Portrait"+p.name, p.name, p.m)
	}
	save("PortraitVideo", portraitVideo)
	files = append(files, "PortraitVideo.png")
	manifest.Screens = append(manifest.Screens, capture{"PortraitVideo.png", "Portrait camera", "cameras", "internal/glass/cameras.go", 800, 1280})
	thumbs["PortraitVideo"] = scale(portraitVideo, 400, 640)
	finish("Portrait")
	bundle("EVE-P2.5.zip", files, manifest, thumbs, func(sheet sheetWriter, animate gifWriter) {
		for _, g := range groups {
			if g.name == "Portrait" {
				sheet("Contact"+g.name, g.first, g.last, 3, 424, 700)
			} else {
				sheet("Contact"+g.name, g.first, g.last, 3, 664, 460)
			}
		}
		animate("DashboardTour", "Home", "Launcher", "Dashboard", "Rooms", "Area", "Dashboard", "Favorites", "Light")
		animate("ControlTour", "Lights", "Light", "Request", "Pending", "Accepted", "Confirmed")
		animate("CameraTour", "Cameras", "Selection", "Starting", "Viewing", "Full", "Overlay", "Cameras")
		animate("CustomizeTour", "Dashboard", "Customize", "Widgets", "Customize", "Move", "Order", "Pin")
	})
}
