package main

import (
	"archive/zip"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"os"
	"sort"
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
)

type capture struct {
	File, Scenario, Page, Implementation string
	Width, Height                        int
}
type collection struct {
	Fixture    string
	Screens    []capture
	Animations map[string][]string
	Sheets     []string
}

func scale(src *image.RGBA, w, h int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			dst.SetRGBA(x, y, src.RGBAAt(x*src.Rect.Dx()/w, y*src.Rect.Dy()/h))
		}
	}
	return dst
}
func solid(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Rect, image.NewUniform(c), image.Point{}, draw.Src)
	return img
}

// Stand-in for the separate native video layer. Never load a feed.
func testCard(src *image.RGBA) *image.RGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	dst := solid(w, h, color.RGBA{184, 204, 242, 255})
	for i, n := range []color.RGBA{{210, 211, 255, 255}, {170, 221, 240, 255}, {175, 228, 217, 255}, {252, 224, 183, 255}, {251, 201, 216, 255}, {221, 192, 240, 255}} {
		draw.Draw(dst, image.Rect(i*w/6, 0, (i+1)*w/6, h), image.NewUniform(n), image.Point{}, draw.Src)
	}
	glass.Caption(dst, w/2, h/2-50, 27, w-50, "SYNTHETIC VIDEO")
	draw.Draw(dst, dst.Rect, src, image.Point{}, draw.Over)
	return dst
}
func intercom() {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	l := glass.Line{Enabled: true, Incoming: true, SelectedOnly: true, Camera: true, Volume: 45, Count: 4, Broadcasts: true}
	l.Rooms[0] = glass.Room{ID: "a", Name: "Atrium", Available: true, Video: true, Broadcast: true, Allowed: true}
	l.Rooms[1] = glass.Room{ID: "b", Name: "Library", Available: true, Broadcast: true}
	l.Rooms[2] = glass.Room{ID: "c", Name: "Studio", Available: true, Video: true, Broadcast: true}
	l.Rooms[3] = glass.Room{ID: "d", Name: "Workshop"}
	base := glass.Model{Known: true, Voice: true, Demo: glass.Fixtures(now, 0), Line: l}
	base.Apply("Apps")
	route := func(actions ...string) glass.Model {
		m := base
		for _, a := range actions {
			m.Apply(a)
		}
		return m
	}
	home := route("intercom")
	call := func(s string, video bool) glass.Model {
		m := home
		m.Line.ID = "fixture"
		m.Line.Name = "Atrium"
		m.Line.State = s
		m.Line.Video = video
		return m
	}
	var files []string
	manifest := collection{Fixture: "Deterministic synthetic rooms, settings and video test pattern. No network, audio, camera or physical verification. Glass renderer, eve_synthetic presentation.", Animations: map[string][]string{}}
	thumbs := map[string]*image.RGBA{}
	snap := func(name, label string, m glass.Model) {
		img := glass.Render(m, now).RGBA
		impl := "internal/glass/intercom.go"
		if m.Page == "Apps" && m.Line.State == "" {
			impl = "internal/glass/widgets.go"
		}
		if m.Line.Video && m.Line.State == "talking" {
			img = testCard(img)
			impl += " + cmd/eve-preview/intercom.go testCard"
		}
		save(name, img)
		files = append(files, name+".png")
		manifest.Screens = append(manifest.Screens, capture{name + ".png", label, m.Page, impl, img.Rect.Dx(), img.Rect.Dy()})
		thumbs[name] = scale(img, img.Rect.Dx()/2, img.Rect.Dy()/2)
	}
	snap("Launcher", "Application launcher", base)
	snap("Intercom", "Intercom", home)
	rooms := route("intercom", "Rooms")
	snap("Rooms", "Room directory", rooms)
	snap("Recipient", "Recipient selection", route("intercom", "Rooms", "room0"))
	snap("AudioOnly", "Audio-only display", route("intercom", "Rooms", "room1"))
	snap("Unavailable", "Unavailable recipient", route("intercom", "Rooms", "room3"))
	snap("OutgoingAudio", "Outgoing audio", call("calling", false))
	snap("IncomingAudio", "Incoming audio", call("ringing", false))
	active := call("talking", false)
	snap("ActiveAudio", "Active audio", active)
	snap("OutgoingVideo", "Outgoing video", call("calling", true))
	snap("IncomingVideo", "Incoming video", call("ringing", true))
	video := call("talking", true)
	snap("ActiveVideo", "Active video", video)
	muted := active
	muted.Line.Muted = true
	snap("Muted", "Muted call", muted)
	off := video
	off.Line.CameraOff = true
	snap("CameraOff", "Local camera disabled", off)
	bc := route("intercom", "Broadcast")
	snap("BroadcastRooms", "Broadcast recipients", bc)
	bc.Apply("All rooms")
	snap("BroadcastConfirm", "Confirm broadcast", bc)
	bc.Nav.Sheet = ""
	bc.Line.State = "recording"
	bc.Line.Seconds = 5
	bc.Line.Name = "All available rooms"
	snap("BroadcastActive", "Recording announcement", bc)
	bc.Line.State = "sending"
	snap("BroadcastSending", "Sending announcement", bc)
	delivered := l
	delivered.Notice = "Delivered to 3 of 3"
	bc.Observe(delivered)
	snap("BroadcastResult", "Broadcast result", bc)
	ended := active
	ended.Observe(l)
	snap("Ended", "Call ended", ended)
	failure := call("calling", false)
	failure.Observe(l)
	snap("Failure", "Connection failure", failure)
	snap("Settings", "Intercom settings", route("intercom", "Call settings"))
	snap("AutoAnswer", "Auto-answer configuration", route("intercom", "Call settings", "Auto-answer"))
	snap("AllowedRooms", "Auto-answer permissions", route("intercom", "Call settings", "Auto-answer", "Allowed rooms"))
	overlay := base
	overlay.Demo = glass.Fixtures(now, 3)
	overlay.Apply("litter")
	snap("OtherApp", "Open demo app", overlay)
	overlay.Observe(call("ringing", false).Line)
	snap("Overlay", "Incoming over another app", overlay)
	reconnect := active
	reconnect.Line.Reconnecting = true
	snap("Reconnecting", "Reconnecting", reconnect)
	empty := rooms
	empty.Line.Count = 0
	snap("Empty", "Empty directory", empty)
	empty.Line.Loading = true
	snap("Loading", "Discovering rooms", empty)
	snap("TrustedDevices", "Trusted device drawer", route("intercom", "Call settings", "Devices"))
	snap("AutoConfirm", "Auto-answer confirmation", route("intercom", "Call settings", "Auto-answer", "Automatic"))
	for _, p := range []struct {
		name string
		m    glass.Model
	}{{"Launcher", base}, {"Intercom", home}, {"Rooms", rooms}, {"Incoming", call("ringing", true)}, {"ActiveAudio", active}, {"ActiveVideo", video}, {"Broadcast", route("intercom", "Broadcast")}, {"Settings", route("intercom", "Call settings")}} {
		p.m.Portrait = true
		snap("Portrait"+p.name, p.name+" / portrait", p.m)
	}
	bundle("EVE-P2.1.zip", files, manifest, thumbs, func(sheet sheetWriter, animate gifWriter) {
		sheet("ContactCalls", 0, 14, 3, 664, 460)
		sheet("ContactControls", 14, 31, 3, 664, 460)
		sheet("ContactPortrait", 31, len(manifest.Screens), 4, 424, 700)
		animate("Navigation", "Launcher", "Intercom", "Rooms", "Recipient", "Rooms", "Intercom")
		animate("Incoming", "OtherApp", "Overlay", "ActiveAudio", "Ended", "OtherApp")
		animate("Outgoing", "Rooms", "Recipient", "OutgoingAudio", "ActiveAudio", "Muted", "Ended")
		animate("Broadcast", "BroadcastRooms", "BroadcastConfirm", "BroadcastActive", "BroadcastSending", "BroadcastResult")

	})
}

type sheetWriter func(string, int, int, int, int, int)
type gifWriter func(string, ...string)

func writeRenderGIF(name string, frames []*image.RGBA) {
	g := gif.GIF{}
	var palette color.Palette
	// Sample the actual rendered frames for shared animation colors.
	seen := map[color.RGBA]bool{}
	for _, src := range frames {
		for y := 0; y < min(400, src.Rect.Dy()); y += 9 {
			for x := 0; x < min(640, src.Rect.Dx()); x += 11 {
				p := src.RGBAAt(x, y)
				p.R &= 240
				p.G &= 240
				p.B &= 240
				if !seen[p] && len(palette) < 255 {
					palette = append(palette, p)
					seen[p] = true
				}
			}
		}
	}
	palette = append(palette, color.White)
	for _, src := range frames {
		frame := image.NewPaletted(src.Rect, palette)
		draw.Draw(frame, frame.Rect, src, image.Point{}, draw.Src)
		g.Image = append(g.Image, frame)
		g.Delay = append(g.Delay, 105)
	}
	f, e := os.Create(name + ".gif")
	must(e)
	must(gif.EncodeAll(f, &g))
	must(f.Close())
}

func bundle(archive string, files []string, manifest collection, thumbs map[string]*image.RGBA, groups func(sheetWriter, gifWriter)) {
	sheet := func(name string, first, last, cols, cw, ch int) {
		img := solid(cols*cw, ((last-first+cols-1)/cols)*ch, color.RGBA{239, 243, 255, 255})
		for i, s := range manifest.Screens[first:last] {
			src := thumbs[s.File[:len(s.File)-4]]
			x, y := (i%cols)*cw, (i/cols)*ch
			draw.Draw(img, image.Rect(x+12, y+12, x+cw-12, y+ch-48), src, image.Point{}, draw.Src)
			glass.Caption(img, x+cw/2, y+ch-24, 21, cw-16, s.Scenario)
		}
		save(name, img)
		files = append(files, name+".png")
		manifest.Sheets = append(manifest.Sheets, name+".png")
	}
	animate := func(name string, names ...string) {
		frames := make([]*image.RGBA, 0, len(names))
		for _, id := range names {
			frames = append(frames, thumbs[id])
		}
		writeRenderGIF(name, frames)
		files = append(files, name+".gif")
		manifest.Animations[name+".gif"] = names
	}
	groups(sheet, animate)
	data, e := json.MarshalIndent(manifest, "", "  ")
	must(e)
	must(os.WriteFile("manifest.json", data, 0644))
	files = append(files, "manifest.json")
	sort.Strings(files)
	f, e := os.Create(archive)
	must(e)
	z := zip.NewWriter(f)
	for _, name := range files {
		w, e := z.Create(name)
		must(e)
		data, e := os.ReadFile(name)
		must(e)
		_, e = w.Write(data)
		must(e)
	}
	must(z.Close())
	must(f.Close())
}
