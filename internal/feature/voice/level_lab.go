//go:build eve_synthetic

package voice

import (
	"sync"
	"time"

	"github.com/ygelfand/LANovo/internal/envelope"
	"github.com/ygelfand/LANovo/internal/hardware/speaker"
	"github.com/ygelfand/LANovo/internal/interaction"
)

var input struct {
	sync.Mutex
	owner, visible uint64
	level          envelope.Level
}

func capturePeriod(id uint64, p []int16, at time.Time) {
	input.Lock()
	defer input.Unlock()
	if id != 0 && input.owner == id && input.visible == id && active.Load() == id {
		if s := State(); s.ID == id && s.Phase == interaction.Listening {
			input.level.Push(envelope.RMS(p), at)
		}
	}
}

// OrbLevel requests only the visible turn's current source. Zero suspends both.
func OrbLevel(id uint64, label string) float64 {
	var micID, replyID uint64
	if id != 0 && id == active.Load() {
		s := State()
		if s.ID == id && s.Phase.Label() == label {
			switch s.Phase {
			case interaction.Listening:
				micID = id
			case interaction.Replying, interaction.Speaking:
				// Track queued reply periods before the first playback marker.
				// Never expose a level until the lifecycle confirms speaking.
				replyID = id
			}
		}
	}
	input.Lock()
	if input.visible != micID {
		input.visible = micID
		input.level = envelope.Level{}
	}
	v := input.level.Read(time.Now())
	input.Unlock()
	out := speaker.Get().ReplyLevel(replyID)
	if replyID != 0 && label == interaction.Speaking.Label() {
		return out
	}
	return v
}
