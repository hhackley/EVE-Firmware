//go:build eve_synthetic

package gui

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ygelfand/libcountertop/pkg/display/callview"
	shared "github.com/ygelfand/libcountertop/pkg/display/shell"
	"github.com/ygelfand/libcountertop/pkg/display/syncview"
	native "github.com/ygelfand/libcountertop/pkg/media/call"
	"github.com/ygelfand/libcountertop/pkg/network/peer"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"

	"github.com/ygelfand/LANovo/internal/board"
	"github.com/ygelfand/LANovo/internal/config"
	"github.com/ygelfand/LANovo/internal/feature/broadcast"
	"github.com/ygelfand/LANovo/internal/feature/call"
	"github.com/ygelfand/LANovo/internal/feature/discovery"
	"github.com/ygelfand/LANovo/internal/feature/lock"
	"github.com/ygelfand/LANovo/internal/feature/privacy"
	"github.com/ygelfand/LANovo/internal/feature/settings"
	"github.com/ygelfand/LANovo/internal/feature/shell"
	"github.com/ygelfand/LANovo/internal/feature/voice"
	"github.com/ygelfand/LANovo/internal/feature/volume"
	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/hardware/buttons"
)

// Reuse the native hold (wake, stream and dismissal behavior). Only replace
// the Talk presentation when Glass was immediately underneath it.
func glassVisible(v shared.View) bool {
	if v == page {
		return true
	}
	if _, ok := v.(*callview.Talk); !ok {
		return false
	}
	stack := shell.Get().Views()
	return len(stack) > 1 && stack[len(stack)-1] == v && stack[len(stack)-2] == page
}

type recording struct {
	started time.Time
	sync.Mutex
	cancel              context.CancelFunc
	send                chan struct{}
	state, name, notice string
}

var announcement recording

func (r *recording) stop() {
	r.Lock()
	defer r.Unlock()
	if r.cancel != nil {
		r.cancel()
	}
}
func (r *recording) begin(ids []string, name string) {
	r.Lock()
	defer r.Unlock()
	if r.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	send := make(chan struct{}, 1)
	r.started = time.Now()
	r.send, r.cancel, r.state, r.name, r.notice = send, cancel, "recording", name, ""
	go func() {
		defer cancel()
		result := broadcast.Panel(ctx, ids, send, func() { r.Lock(); r.state = "sending"; r.Unlock() })
		r.Lock()
		r.state = ""
		r.name = ""
		r.cancel = nil
		r.send = nil
		r.notice = result
		r.Unlock()
		shell.Get().Redraw()
	}()
}
func room(p peer.Peer, c schema.Call) glass.Room {
	_, err := p.URL()
	_, secure := p.SecureAddr()
	return glass.Room{ID: p.ID, Name: p.Name, Available: p.ID != "" && p.Standing.Trusted() && err == nil, Video: p.Video(), Broadcast: secure == nil && slices.Contains(p.Caps, "broadcast"), Allowed: slices.Contains(c.Peers(), p.ID)}
}

var discoveryStarted = time.Now()

func snapshot() glass.Line {
	cfg := config.CallSection.Read()
	covered, known := buttons.Get().State(buttons.CameraCover)
	l := glass.Line{Enabled: true, Camera: board.Current().HasCamera() && known && !covered && !privacy.Get().CameraCovered(), Incoming: cfg.Incoming, Auto: cfg.AutoAnswer, SelectedOnly: cfg.AnswerFrom == schema.AnswerSelected, AutoVideo: cfg.AutoVideo, PauseWake: cfg.PauseWake, Broadcasts: cfg.Broadcasts}
	for _, p := range discovery.Get().Peers() {
		if l.Count == len(l.Rooms) {
			break
		}
		if p.ID == "" || l.Room(p.ID).ID != "" {
			continue
		}
		l.Rooms[l.Count] = room(p, cfg)
		l.Count++
	}
	l.Loading = l.Count == 0 && time.Since(discoveryStarted) < 3*time.Second
	slices.SortFunc(l.Rooms[:l.Count], func(a, b glass.Room) int {
		if a.Name == b.Name {
			return strings.Compare(a.ID, b.ID)
		}
		return strings.Compare(a.Name, b.Name)
	})
	if c, ok := call.Get().Now(); ok {
		announcement.stop()
		l.ID, l.Name, l.State = c.ID, c.Peer.Name, c.State.String()
		l.Video, l.Muted, l.CameraOff, l.RemoteMuted, l.RemoteOff, l.Reconnecting = c.Video, c.Muted, c.CameraOff, c.RemoteMuted, c.RemoteCameraOff, c.Reconnecting
		l.Volume = volume.Get().Level(config.StreamVoice)
	} else {
		announcement.Lock()
		if announcement.state == "recording" {
			l.Seconds = int(time.Since(announcement.started) / time.Second)
		}
		l.State, l.Name, l.Notice = announcement.state, announcement.name, announcement.notice
		announcement.Unlock()
	}
	return l
}

type calls interface {
	Now() (native.Call, bool)
	Start(peer.Peer, bool) error
	Answer()
	AnswerAudio()
	Hangup()
	Camera(bool)
	Mute(bool)
}

func control(c calls, m glass.Model, a string, find func(string) (peer.Peer, bool)) string {
	l := m.Line
	current, ok := c.Now()
	if a == "Audio call" || a == "Video call" {
		p, found := find(m.Nav.Selected)
		if !found || p.ID != m.Nav.Selected || !p.Standing.Trusted() || !l.Room(p.ID).Available {
			return "Room unavailable"
		}
		video := a == "Video call"
		if ok || !m.Known || m.Muted || m.Phase != "" && m.Phase != "Error" || video && (!l.Camera || !p.Video()) {
			return "Call unavailable"
		}
		if err := c.Start(p, video); err != nil {
			return "Unable to connect"
		}
		return ""
	}
	if !ok || current.ID == "" || current.ID != l.ID || current.State.String() != l.State {
		return ""
	}
	if a == "End" {
		c.Hangup()
		return ""
	}
	if current.State == native.Ringing {
		if a == "Answer audio" {
			c.AnswerAudio()
		}
		if a == "Answer video" && current.Video && l.Camera {
			c.Answer()
		}
	} else if current.State == native.Talking {
		switch a {
		case "Mute":
			if !current.Muted || m.Known && !m.Muted {
				c.Mute(!l.Muted)
			}
		case "Camera":
			if current.Video && (!l.CameraOff || l.Camera) {
				c.Camera(l.CameraOff)
			}
		case "Louder", "Quieter":
			step := 1
			if a == "Quieter" {
				step = -1
			}
			volume.Get().Adjust(config.StreamVoice, step)
		}
	}
	return ""
}

func configure(a string, m glass.Model) {
	c := call.Get()
	l := m.Line
	switch a {
	case "Advanced":
		settings.OpenCalls()
	case "Trust":
		settings.OpenTrust()
	case "Sync":
		shell.Get().Push(&syncview.Directory{})
	case "Incoming":
		c.SetIncoming(!l.Incoming)
	case "Automatic":
		c.SetAutoAnswer(!l.Auto)
	case "Auto camera":
		if l.Camera {
			c.SetAutoVideo(!l.AutoVideo)
		}
	case "Audience":
		if l.SelectedOnly {
			c.SetAnswerFrom(schema.AnswerEveryone)
		} else {
			c.SetAnswerFrom(schema.AnswerSelected)
		}
	case "Wake":
		c.SetPauseWake(!l.PauseWake)
	case "Receive":
		v := "on"
		if l.Broadcasts {
			v = "off"
		}
		_ = c.Controls().Change("broadcasts", v)
	case "Permission":
		id := m.Nav.Selected
		if l.Room(id).Available {
			c.ToggleAnswerPeer(id)
		}
	}
}
func recipients(l glass.Line, id string) []string {
	var ids []string
	for _, r := range l.Rooms[:l.Count] {
		if (id == "" || id == r.ID) && r.Available && r.Broadcast {
			ids = append(ids, r.ID)
		}
	}
	return ids
}
func (p *glassPage) dispatch(a string) {
	if a == "" {
		return
	}
	m := p.model
	fresh := snapshot()
	if a == "Discard" {
		announcement.stop()
		return
	}
	if a == "End" && m.Line.ID != "" && m.Line.ID == fresh.ID && m.Line.State == fresh.State {
		if p.ending != fresh.ID {
			p.ending = fresh.ID
			go control(call.Get(), m, a, discovery.Get().Find)
		}
		return
	}
	if a == "Send" {
		fresh.Seconds = m.Line.Seconds
	}
	if fresh != m.Line {
		return
	}
	switch a {
	case "Advanced", "Trust", "Sync", "Incoming", "Automatic", "Auto camera", "Audience", "Wake", "Receive", "Permission":
		lock.Get().Gate().Open(func() {
			if shell.Get().Top() == page && snapshot() == fresh {
				configure(a, m)
			}
		})
	case "Record":
		ids := recipients(m.Line, m.Nav.Selected)
		name := "All available rooms"
		if m.Nav.Selected != "" {
			name = m.Line.Room(m.Nav.Selected).Name
		}
		if !voice.IntercomMic() || voice.IntercomHeld() || !voice.VoiceDrained() {
			p.model.Nav.Result = "Microphone unavailable"
			return
		}
		if len(ids) > 0 {
			p.model.Line.State = "recording"
			p.model.Line.Name = name
			announcement.begin(ids, name)
		}

	case "Send":
		announcement.Lock()
		if announcement.state == "recording" {
			select {
			case announcement.send <- struct{}{}:
			default:
			}
		}
		announcement.Unlock()
	default:
		if (a == "Audio call" || a == "Video call") && (voice.IntercomHeld() || !voice.IntercomMic()) {
			p.model.Nav.Result = "Microphone unavailable"
			return
		}
		if a == "Answer audio" || a == "Answer video" {
			if p.answered == fresh.ID || p.ending == fresh.ID {
				return
			}
			p.answered = fresh.ID
		}
		p.model.Nav.Result = control(call.Get(), m, a, discovery.Get().Find)
	}
}
