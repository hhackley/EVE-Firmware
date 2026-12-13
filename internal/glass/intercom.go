package glass

import (
	"fmt"
	"image"
	"strconv"
)

func (v *View) upright(m Model) *View {
	if v.RGBA == nil || v.Rect.Dx() != H {
		v.canvas = canvas{image.NewRGBA(image.Rect(0, 0, H, W))}
	}
	b := wallpaper()
	for y := range W {
		for x := range H {
			v.SetRGBA(x, y, b.RGBAAt(y, x))
		}
	}
	v.targets = v.targets[:0]
	if m.Line.busy() || m.Nav.Result != "" {
		v.event(m)
	} else if m.smart() {
		v.household(m)
	} else if m.Page == "Settings" {
		v.preferences(m)
	} else if m.Page == "media" {
		v.media(m)
	} else if m.Page == "Apps" {
		v.apps(m)
		v.button(250, 1130, 300, "Home", "Home")
	} else {
		v.intercom(m)
	}
	return v
}
func (v *View) key(x, y, w int, title, action string, n int) {
	if action == "" {
		v.button(x, y, w, title, "")
		return
	}
	v.box(x, y, w, 66, 28, n, .96, false)
	v.text(x+w/2, y+33, 20, white, w-20, true, title)
	v.hit(x, y, w, 66, action)
}
func state(on bool) string {
	if on {
		return "On"
	}
	return "Off"
}
func choose[T any](yes bool, a, b T) T {
	if yes {
		return a
	}
	return b
}
func (v *View) wave(x, y, n int) {
	for i, h := range []int{12, 30, 46, 23, 62, 40, 17} {
		v.box(x-40+12*i, y-h/2, 8, h, 4, n, 1, false)
	}
}
func (v *View) intercom(m Model) {
	w, h := v.Rect.Dx(), v.Rect.Dy()
	c := w / 2
	left := max(44, c-478)
	span := w - 2*left
	l, n := m.Line, m.Nav
	page := n.route()
	v.button(44, 40, 152, "< Back", "Back")
	v.button(w-196, 40, 152, "Home", "Home")
	v.text(c, 72, 32, ink, w-428, true, choose(page == "", "Intercom", page))
	y := 160 + (h-800)/3
	v.panel(left-20, y-26, span+40, 580, 50)
	row := func(i int, title, hint, action string) {
		yy := y + 14 + i*106
		v.panel(left+14, yy, span-28, 88, 28)
		v.text(left+span/4, yy+44, 23, ink, span/2-52, true, title)
		v.text(left+span*3/4-24, yy+44, 18, secondary, span/2-68, false, hint)
		if action != "" {
			v.text(w-left-52, yy+44, 26, violet, 36, true, ">")
			v.hit(left+14, yy, span-28, 88, action)
		}
	}
	switch page {
	case "":
		v.wave(c, y+60, violet)
		v.text(c, y+139, 35, ink, span-60, true, "Who would you like to reach?")
		v.text(c, y+195, 21, secondary, span-60, false, choose(l.Loading, "Looking for nearby displays", fmt.Sprintf("%d displays discovered", l.Count)))
		bw := (span - 100) / 2
		v.key(left+36, y+257, bw, "Call a room", "Rooms", violet)
		v.button(c+14, y+259, bw, "Broadcast", "Broadcast")
		v.button(left+36, y+361, span-72, "Intercom settings", "Call settings")
		v.text(c, y+495, 18, secondary, span-48, false, choose(m.Phase != "" && m.Phase != "Error", "End the assistant turn before calling", "Audio and video over your local network"))
	case "Rooms", "Allowed rooms", "Broadcast":
		start := min(n.Offset, max(0, (l.Count-1)/4*4))
		if l.Count == 0 {
			v.text(c, y+190, 26, secondary, span-30, true, choose(l.Loading, "Looking for displays", "No displays found"))
		}
		any := false
		for i, r := range l.Rooms[:l.Count] {
			any = any || r.Available && r.Broadcast
			if i < start || i >= start+4 {
				continue
			}
			hint := choose(r.Video && l.Camera, "Audio + video", "Audio only")
			action := "room" + strconv.Itoa(i)
			if page == "Broadcast" {
				hint = "Send here"
				if !r.Broadcast {
					action = ""
					hint = "Not supported"
				}
			}
			if page == "Allowed rooms" {
				hint = choose(r.Allowed, "Allowed", "Not allowed")
			}
			if !r.Available {
				hint = "Unavailable"
				if page != "Rooms" {
					action = ""
				}
			}
			row(i-start, r.Name, hint, action)
		}
		if start > 0 {
			v.button(left+14, y+464, 150, "Previous", "Earlier")
		}
		if start+4 < l.Count {
			v.button(w-left-164, y+464, 150, "Next", "More")
		}
		if page == "Broadcast" && any {
			v.key(c-137, y+462, 274, "All available rooms", "All rooms", violet)
		}
	case "Recipient":
		r := l.Room(n.Selected)
		v.wave(c, y+86, violet)
		v.text(c, y+190, 44, ink, span-60, true, choose(r.ID == "", "Room unavailable", r.Name))
		ready := r.Available && m.Known && !m.Muted && (m.Phase == "" || m.Phase == "Error")
		hint := "Choose how to connect"
		if !ready {
			hint = choose(!r.Available, "Recipient unavailable", "Check microphone or end the assistant turn")
		}
		v.text(c, y+260, 22, secondary, span-40, false, hint)
		if ready {
			v.key(c-185, y+326, 370, "Audio call", "Audio call", violet)
			if r.Video && l.Camera {
				v.button(c-185, y+423, 370, "Video call with camera", "Video call")
			}
		}
	case "Call settings":
		row(0, "Incoming calls", state(l.Incoming), "Incoming")
		row(1, "Auto-answer", state(l.Auto), "Auto-answer")
		row(2, "Receive broadcasts", state(l.Broadcasts), "Receive")
		row(3, "Pause wake word", state(l.PauseWake), "Wake")
		v.button(left+22, y+462, span/2-36, "Advanced call settings", "Advanced")
		v.button(c+14, y+462, span/2-36, "Trusted devices", "Devices")
	case "Auto-answer":
		row(0, "Answer automatically", state(l.Auto), "Automatic")
		row(1, "Answer from", choose(l.SelectedOnly, "Selected only", "Everyone"), "Audience")
		row(2, "Allowed rooms", "Review list", "Allowed rooms")
		if l.Camera {
			row(3, "Automatic camera", state(l.AutoVideo), "Auto camera")
		}
		v.text(c, y+491, 18, secondary, span-30, false, "Manage users, API callers and tones in Advanced call settings")
	}
	if n.Sheet == "Devices" {
		v.targets = v.targets[:0]
		v.box(0, 0, w, h, 0, ink, .28, false)
		x := w - 530
		v.box(x, 18, 512, h-36, 42, 0xf1f4ff, .99, true)
		v.text(x+256, 103, 30, ink, 470, true, "Trusted devices")
		v.text(x+256, 170, 19, secondary, 460, false, "Opens protected LANovo settings")
		v.button(x+42, 226, 428, "System and home key", "Trust")
		v.button(x+42, 318, 428, "Sync settings with a device", "Sync")
		v.button(x+42, h-138, 428, "Close", "Back")
		return
	}
	if n.Sheet != "" {
		v.targets = v.targets[:0]
		v.box(0, 0, w, h, 0, ink, .38, false)
		v.box(c-340, h/2-157, 680, 314, 44, 0xeff2ff, 1, true)
		label := map[string]string{"Incoming": "Incoming calls", "Automatic": "Auto-answer", "Auto camera": "Camera on automatic video calls", "Wake": "Pause wake word", "Receive": "Receive broadcasts", "Permission": "Auto-answer for " + l.Room(n.Selected).Name, "Audience": "Answer from"}[n.Sheet]
		on := map[string]bool{"Incoming": l.Incoming, "Automatic": l.Auto, "Auto camera": l.AutoVideo, "Wake": l.PauseWake, "Receive": l.Broadcasts, "Permission": l.Room(n.Selected).Allowed}[n.Sheet]
		title := choose(on, "Turn off ", "Turn on ") + label + "?"
		if n.Sheet == "Audience" {
			title = choose(l.SelectedOnly, "Allow everyone to auto-answer?", "Limit to selected callers?")
		}
		hint := "Your settings lock still applies"
		confirm := "Confirm"
		if n.Sheet == "Record" {
			title = "Broadcast to " + choose(n.Selected == "", "all available rooms", l.Room(n.Selected).Name) + "?"
			hint = "Record up to 30 seconds, then send or discard"
			confirm = "Record"
		}
		if n.Sheet == "Automatic" && !on {
			hint = choose(l.SelectedOnly, "Selected callers", "Everyone") + "   /   Automatic camera " + state(l.AutoVideo)
		}
		v.text(c, h/2-80, 26, ink, 625, true, title)
		v.text(c, h/2-21, 19, secondary, 620, false, hint)
		v.button(c-286, h/2+41, 270, "Cancel", "Back")
		v.key(c+16, h/2+39, 270, confirm, "Confirm", violet)
	}
}

func (v *View) event(m Model) {
	l := m.Line
	w, h := v.Rect.Dx(), v.Rect.Dy()
	c := w / 2
	mid := h / 2
	video := l.Video && l.State == "talking"
	title := map[string]string{"ringing": "Incoming", "calling": "Outgoing", "talking": "Connected"}[l.State]
	if title != "" {
		title += choose(l.Video, " video call", " audio call")
	}
	if l.Reconnecting {
		title = "Reconnecting"
	}
	if l.State == "recording" {
		title = "Recording broadcast"
	}
	if l.State == "sending" {
		title = "Sending broadcast"
	}
	if m.Nav.Result != "" {
		title = m.Nav.Result
	}
	span := min(w-68, 940)
	if video {
		// The native callvideo compositor supplies the remote and self layers.
		clear(v.Pix)
		v.box(c-span/2, 22, span, 92, 36, 0xeff2ff, .96, true)
		v.text(c, 68, 24, ink, span-35, true, l.Name+"   /   "+title)
		if l.RemoteOff {
			v.box(c-190, mid-76, 380, 82, 30, ink, 1, false)
			v.text(c, mid-35, 22, white, 350, true, "Remote camera off")
		}
	} else {
		v.box(c-span/2, mid-321, span, 642, 55, 0xf1f4ff, .98, true)
		v.box(c-72, mid-261, 144, 144, 72, 0xdedbff, 1, false)
		v.wave(c, mid-189, violet)
		v.text(c, mid-57, 25, violet, span-40, true, title)
		v.text(c, mid+15, 43, ink, span-42, true, l.Name)
	}
	bottom := choose(video, h-230, mid+84)
	if video {
		v.box(c-span/2, bottom-18, span, 230, 38, 0xf1f4ff, .98, true)
	}
	switch l.State {
	case "ringing":
		shift := choose(l.Video && l.Camera, 0, 108)
		v.key(c-310+shift, bottom+70, 190, "Decline", "End", red)
		v.key(c-95+shift, bottom+70, 190, choose(l.Video, "Audio only", "Answer"), "Answer audio", green)
		if l.Video && l.Camera {
			v.key(c+120, bottom+70, 190, "Use camera", "Answer video", violet)
		}
		v.text(c, bottom, 19, secondary, span-40, false, choose(l.Video, "Video requires your camera choice", "Answer with audio"))
	case "calling", "talking":
		muted := l.Muted || m.Muted || !m.Known
		status := choose(muted, "Mic muted", "Mic on")
		if l.Video {
			status += "    /    " + choose(l.CameraOff || !l.Camera, "Camera off", "Camera on")
		}
		if l.RemoteMuted {
			status += "    /    Remote muted"
		}
		v.text(c, bottom+14, 19, choose(muted, amber, green), span-36, true, status)
		if l.State == "talking" {
			v.button(c-315, bottom+53, 200, choose(muted, "Unmute", "Mute"), choose(m.Muted || !m.Known, "", "Mute"))
			if video {
				v.button(c-100, bottom+53, 200, choose(l.CameraOff, "Camera on", "Camera off"), choose(l.Camera || !l.CameraOff, "Camera", ""))
			}
			v.button(c-204, bottom+131, 128, "Vol -", "Quieter")
			v.text(c, bottom+162, 19, ink, 116, true, fmt.Sprint(l.Volume))
			v.button(c+76, bottom+131, 128, "Vol +", "Louder")
		}
		v.key(choose(l.State == "calling", c-100, c+115), bottom+51, 200, "End call", "End", red)
	case "recording":
		v.text(c, bottom, 20, red, span-30, true, fmt.Sprintf("Microphone active   /   %ds left before discard", max(0, 30-l.Seconds)))
		v.button(c-280, bottom+65, 260, "Discard", "Discard")
		v.key(c+20, bottom+63, 260, "Send", "Send", violet)
	case "sending":
	default:
		v.button(c-144, bottom+60, 288, "Done", "Done")
	}
}
