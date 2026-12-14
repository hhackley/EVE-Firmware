//go:build eve_synthetic

package gui

import (
	"context"
	"slices"
	"strconv"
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
	submitted           bool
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
	r.submitted = false
	r.send, r.cancel, r.state, r.name, r.notice = send, cancel, "preparing", name, ""
	go func() {
		defer cancel()
		result := broadcast.Panel(ctx, ids, send, func() { r.Lock(); r.state = "recording"; r.Unlock() }, func() { r.Lock(); r.state = "sending"; r.Unlock() })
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
func (r *recording) observe(l *glass.Line) {
	r.Lock()
	defer r.Unlock()
	if r.state != "" {
		l.Epoch = r.started.UnixNano()
	}
	if r.state == "recording" {
		l.Seconds = int(time.Since(r.started) / time.Second)
	}
	l.State, l.Name, l.Notice = r.state, r.name, r.notice
}
func (r *recording) submit(epoch int64) {
	r.Lock()
	defer r.Unlock()
	if r.state == "recording" && r.started.UnixNano() == epoch && !r.submitted {
		r.submitted = true
		r.send <- struct{}{}
	}
}
func room(p peer.Peer, c schema.Call) glass.Room {
	_, secure := p.SecureAddr()
	return glass.Room{ID: p.ID, Available: p.ID != "" && p.Standing == peer.Home && secure == nil, Video: p.Video(), Broadcast: secure == nil && slices.Contains(p.Caps, "broadcast"), Allowed: slices.Contains(c.Peers(), p.ID)}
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
		if p.Standing != peer.Home || p.ID == "" || l.Room(p.ID).ID != "" {
			continue
		}
		l.Rooms[l.Count] = room(p, cfg)
		l.Count++
	}
	l.Loading = l.Count == 0 && time.Since(discoveryStarted) < 3*time.Second
	slices.SortFunc(l.Rooms[:l.Count], func(a, b glass.Room) int {
		return strings.Compare(a.ID, b.ID)
	})
	for i := range l.Count {
		l.Rooms[i].Name = "Display " + strconv.Itoa(i+1)
	}
	if c, ok := call.Get().Now(); ok {
		announcement.stop()
		l.ID, l.Name, l.State = c.ID, "Intercom", c.State.String()
		l.Epoch = c.Since.UnixNano()
		l.Restricted = !l.Room(c.Peer.ID).Available
		if c.State == native.Talking && !c.Since.IsZero() {
			l.Timed = true
			l.Seconds = max(0, int(time.Since(c.Since)/time.Second))
		}
		l.Video, l.Muted, l.CameraOff, l.RemoteMuted, l.RemoteOff, l.Reconnecting = c.Video, c.Muted, c.CameraOff, c.RemoteMuted, c.RemoteCameraOff, c.Reconnecting
		l.Volume = volume.Get().Level(config.StreamVoice)
	} else {
		announcement.observe(&l)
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
		if !found || p.ID != m.Nav.Selected || !room(p, schema.Call{}).Available || !l.Room(p.ID).Available {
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
	if !ok || l.Epoch != 0 && current.Since.UnixNano() != l.Epoch || current.ID == "" || current.ID != l.ID || current.State.String() != l.State {
		return ""
	}
	if a == "End" {
		c.Hangup()
		return ""
	}
	if current.State == native.Ringing && !l.Restricted {
		if a == "Answer audio" {
			c.AnswerAudio()
		}
		if a == "Answer video" && current.Video && l.Camera {
			c.Answer()
		}
	} else if current.State == native.Talking {
		switch a {
		case "Mute":
			if current.Muted == l.Muted && (!current.Muted || m.Known && !m.Muted && !l.Restricted) {
				c.Mute(!current.Muted)
			}
		case "Camera":
			if current.Video && (!l.CameraOff || l.Camera && !l.Restricted) {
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

func selectedRecipients(l glass.Line, id string, mask uint32) []string {
	if id == "" && mask == 0 {
		return nil
	}
	var ids []string
	for i, r := range l.Rooms[:l.Count] {
		if r.ID == "" || mask != 0 && mask&(1<<i) == 0 {
			continue
		}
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
	scope := p.scope
	fresh := snapshot()
	if a == "Discard" {
		announcement.Lock()
		if announcement.cancel != nil && announcement.started.UnixNano() == m.Line.Epoch {
			announcement.cancel()
		}
		announcement.Unlock()
		return
	}
	if a == "End" && m.Line.ID != "" && m.Line.ID == fresh.ID && m.Line.State == fresh.State && m.Line.Epoch == fresh.Epoch {
		if p.ending != fresh.ID {
			p.ending = fresh.ID
			go control(call.Get(), m, a, discovery.Get().Find)
		}
		return
	}
	if !currentScope(scope) {
		announcement.stop()
		if a == "Mute" && !m.Line.Muted || a == "Camera" && !m.Line.CameraOff {
			control(call.Get(), m, a, discovery.Get().Find)
		}
		return
	}
	if a == "Send" || fresh.State == "talking" {
		fresh.Seconds = m.Line.Seconds
	}
	if fresh != m.Line {
		return
	}
	switch a {
	case "Advanced", "Trust", "Sync", "Incoming", "Automatic", "Auto camera", "Audience", "Wake", "Receive", "Permission":
		lock.Get().Gate().Open(func() {
			if shell.Get().Top() == page && currentScope(scope) && snapshot() == fresh {
				configure(a, m)
			}
		})
	case "Record":
		ids := selectedRecipients(m.Line, m.Nav.Selected, m.Nav.Audience)
		name := strconv.Itoa(len(ids)) + " selected displays"
		if m.Nav.Selected != "" {
			name = m.Line.Room(m.Nav.Selected).Name
		}
		if !voice.IntercomMic() || voice.IntercomHeld() || !voice.VoiceDrained() {
			p.model.Nav.Result = "Microphone unavailable"
			return
		}
		if len(ids) > 0 {
			p.model.Line.State = "preparing"
			p.model.Line.Name = name
			announcement.begin(ids, name)
		}

	case "Send":
		announcement.submit(m.Line.Epoch)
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
