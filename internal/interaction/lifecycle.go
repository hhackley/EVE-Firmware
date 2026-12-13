// Package interaction owns one terminal's voice presentation. Events contain
// no audio, text, server identifiers, URLs or user-supplied error details.
package interaction

import (
	"context"
	"crypto/rand"
	"sync"
	"time"
)

type Phase uint8

const (
	Idle Phase = iota
	Starting
	Listening
	Thinking
	Replying
	Speaking
	FollowUp
	Confirmation
	Success
	Failed
	Cancelled
)

func (p Phase) Label() string {
	switch p {
	case Starting:
		return "Starting"
	case Listening:
		return "Listening"
	case Thinking:
		return "Thinking"
	case Replying:
		return "Replying"
	case Speaking:
		return "Speaking"
	case FollowUp:
		return "Follow-up listening"
	case Confirmation:
		return "Confirm on a private device"
	case Success:
		return "Success"
	case Failed:
		return "Error"
	}
	return ""
}

type Source uint8

const (
	Manual Source = iota
	Wake
)

type Event uint8

const (
	Activation Event = iota
	Capture
	SpeechEnd
	STT
	Intent
	FirstText
	TTS
	Audio
	Playback
	Drained
	Window
	Complete
	RequestConfirmation
	Confirmed
	Failure
	Stop
	Underrun
	eventCount
)

type Timings struct {
	Seen   [eventCount]bool
	Offset [eventCount]time.Duration
}
type State struct {
	ID     uint64
	Phase  Phase
	Source Source
	Timings
}

func (s State) Active() bool { return s.Phase >= Starting && s.Phase <= Confirmation }

type Machine struct {
	mu           sync.Mutex
	now          func() time.Time
	s            State
	start, until time.Time
	cancel       context.CancelFunc
	window       time.Duration
	timeout      *time.Timer
	session      string
	followed     bool
}

func New() *Machine { return &Machine{now: time.Now} }

// Synthetic sessions never enter a LANovo transport. No management setting
// or voice callback enables this constructor.
func NewSimulation(window time.Duration) (*Machine, bool) {
	if window != 0 && (window < 8*time.Second || window > 10*time.Second) {
		return nil, false
	}
	m := New()
	m.window = window
	return m, true
}
func (m *Machine) mark(e Event, t time.Time) {
	if !m.s.Seen[e] {
		m.s.Seen[e] = true
		m.s.Offset[e] = t.Sub(m.start)
	}
}
func (m *Machine) finish(p Phase, t time.Time) {
	if m.timeout != nil {
		m.timeout.Stop()
		m.timeout = nil
	}
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}
	m.session = ""
	m.s.Phase = p
	m.mark(Complete, t)
	m.until = time.Time{}
	if p == Failed || p == Success {
		m.until = t.Add(1200 * time.Millisecond)
	}
}
func (m *Machine) expire(t time.Time) {
	if m.until.IsZero() || t.Before(m.until) {
		return
	}
	if m.s.Active() {
		m.finish(Cancelled, t)
	} else {
		m.s.Phase = Idle
		m.until = time.Time{}
	}
}
func (m *Machine) Snapshot() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.expire(m.now())
	return m.s
}
func (m *Machine) startTurn(src Source, t time.Time) (uint64, context.Context) {
	m.s = State{ID: m.s.ID + 1, Phase: Starting, Source: src}
	m.start = t
	m.until = t.Add(5 * time.Second)
	m.mark(Activation, t)
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	return m.s.ID, ctx
}
func (m *Machine) Begin(src Source, ready, unmuted bool) (uint64, context.Context) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t := m.now()
	m.expire(t)
	if m.s.Phase == FollowUp {
		m.finish(Cancelled, t)
	}
	if !ready || !unmuted || m.s.Active() || src > Wake {
		return 0, nil
	}
	m.followed = false
	if m.window > 0 {
		m.session = rand.Text()
	}
	return m.startTurn(src, t)
}

// Session returns only an opaque local simulation handle during the window.
func (m *Machine) Session() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.expire(m.now())
	if m.s.Phase != FollowUp {
		return ""
	}
	return m.session
}
func (m *Machine) Continue(handle string, ready, unmuted bool) (uint64, context.Context) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t := m.now()
	m.expire(t)
	if m.s.Phase != FollowUp {
		return 0, nil
	}
	if handle == "" || handle != m.session || !ready || !unmuted {
		m.finish(Cancelled, t)
		return 0, nil
	}
	m.timeout.Stop()
	m.timeout = nil
	m.cancel()
	m.followed = true
	return m.startTurn(m.s.Source, t)
}
func (m *Machine) Apply(id uint64, e Event) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	t := m.now()
	m.expire(t)
	if id != m.s.ID || !m.s.Active() {
		return false
	}
	p := m.s.Phase
	if p == FollowUp && e != Stop && e != Failure {
		return false
	}
	switch e {
	case Capture:
		if p != Starting {
			return false
		}
		m.until = t.Add(2 * time.Minute)
		m.s.Phase = Listening
	case SpeechEnd, STT, Intent, FirstText:
		if p != Listening && p != Thinking {
			return false
		}
		m.s.Phase = Thinking
	case TTS, Audio:
		if p != Thinking && p != Listening && p != Replying {
			return false
		}
		m.s.Phase = Replying
	case Playback:
		if p != Replying || !m.s.Seen[Audio] {
			return false
		}
		m.s.Phase = Speaking
	case Underrun:
		if p != Speaking {
			return false
		}
		m.s.Phase = Replying
	case Drained:
		if p != Speaking {
			return false
		}
		if m.window > 0 && !m.followed {
			m.s.Phase = FollowUp
			m.until = t.Add(m.window)
			m.mark(Window, t)
			m.timeout = time.AfterFunc(m.window, func() {
				m.mu.Lock()
				defer m.mu.Unlock()
				if m.s.ID == id && m.s.Phase == FollowUp {
					m.expire(m.now())
				}
			})
		} else {
			m.finish(Idle, t)
		}
	case RequestConfirmation:
		if p != Thinking {
			return false
		}
		m.s.Phase = Confirmation
	case Confirmed:
		if p != Confirmation {
			return false
		}
		m.finish(Success, t)
	case Complete:
		if p == Speaking {
			return false
		}
		m.finish(Idle, t)
	case Stop:
		m.finish(Cancelled, t)
	case Failure:
		m.finish(Failed, t)
	default:
		return false
	}
	m.mark(e, t)
	return true
}
