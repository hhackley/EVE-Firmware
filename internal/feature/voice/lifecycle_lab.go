//go:build eve_synthetic

package voice

import (
	"context"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	esphome "github.com/ygelfand/go-esphome-device"
	"github.com/ygelfand/go-esphome-device/api"
	"github.com/ygelfand/libcountertop/pkg/assistant/turn"
	"github.com/ygelfand/libcountertop/pkg/inference/wake"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
	"github.com/ygelfand/libcountertop/pkg/settings/storage"

	"github.com/ygelfand/LANovo/internal/config"
	"github.com/ygelfand/LANovo/internal/envelope"
	"github.com/ygelfand/LANovo/internal/feature/arbitration"
	"github.com/ygelfand/LANovo/internal/feature/privacy"
	"github.com/ygelfand/LANovo/internal/hardware/buttons"
	"github.com/ygelfand/LANovo/internal/hardware/mic"
	"github.com/ygelfand/LANovo/internal/hardware/speaker"
	"github.com/ygelfand/LANovo/internal/interaction"
)

// One satellite per process. No user, room, credentials or HA chat IDs.
var life = interaction.New()
var admission sync.Mutex
var streamMode atomic.Bool
var armed, active, wireID atomic.Uint64

func State() interaction.State { return life.Snapshot() }
func unmuted() bool {
	muted, known := buttons.Get().State(buttons.MicMute)
	return known && !muted && !privacy.Get().MicMuted()
}
func (v *Voice) activate(slot int, src interaction.Source) uint64 {
	admission.Lock()
	defer admission.Unlock()
	if audioReserved() || slot < 0 || config.WakeSection.Read().Slot(slot).KnownVoices || v.Turn().Busy() || armed.Load() != 0 || active.Load() != 0 || wireID.Load() != 0 {
		return 0
	}
	id, _ := life.Begin(src, v.Ready(), unmuted())
	if id != 0 {
		streamMode.Store(config.WakeSection.Read().Slot(slot).Delivery == schema.DeliveryStream)
		if src == interaction.Manual {
			armed.Store(id)
		}
	}
	return id
}
func (v *Voice) Start(slot int) {
	if v.activate(slot, interaction.Manual) != 0 {
		v.Satellite.Start(slot)
	}
}
func (v *Voice) Heard(d wake.Detection) {
	id := v.activate(d.Slot, interaction.Wake)
	if id == 0 {
		return
	}
	phrase, _ := v.Turn().PhraseFor(d.Slot)
	score := mic.Get().Over(time.Second)
	go func() {
		if !arbitration.Get().Decide(phrase, score) {
			life.Apply(id, interaction.Stop)
			return
		}
		admission.Lock()
		defer admission.Unlock()
		s := State()
		if !audioReserved() && s.ID == id && s.Phase == interaction.Starting && v.Ready() && unmuted() {
			armed.Store(id)
			v.Satellite.Heard(d)
		} else {
			life.Apply(id, interaction.Stop)
		}
	}()
}
func (v *Voice) CancelVoice() {
	admission.Lock()
	defer admission.Unlock()
	s := State()
	// A queued start must consume its original admission token even after Stop.
	life.Apply(s.ID, interaction.Stop)
	if active.Load() != 0 || v.Turn().Busy() {
		v.Turn().Cancel()
	}
}
func (v *Voice) Interrupt() {
	if State().Active() {
		v.CancelVoice()
		return
	}
	v.Satellite.Interrupt()
}
func (v *Voice) ConnClosed(c *esphome.Conn) {
	v.Satellite.ConnClosed(c)
	if !v.Ready() {
		v.CancelVoice()
		wireID.Store(0)
	}
}

// Override only the read used by the synthetic turn engine.
type singleTurn struct{ storage.Section[schema.Wake] }

func (w singleTurn) Read() schema.Wake {
	cfg := w.Section.Read()
	cfg.Words = slices.Clone(cfg.Words)
	for i := range cfg.Words {
		cfg.Words[i].FollowUp = 0
	}
	return cfg
}

type noRecord struct{}

func (noRecord) Opens(string, int)      {}
func (noRecord) Frame([]byte)           {}
func (noRecord) Closes()                {}
func (noRecord) Seconds(string) float64 { return 0 }

type captureMic struct{ voiceMic }

func (m captureMic) Listen(name string) (<-chan []int16, func()) {
	frames, release := m.voiceMic.Listen(name)
	id := active.Load()
	wireID.Store(id)
	input.Lock()
	input.owner = id
	input.level = envelope.Level{}
	input.Unlock()
	var once sync.Once
	unsubscribe := m.Speech.Listen(func(f mic.Frame) {
		if len(f.Samples) > 0 {
			once.Do(func() { life.Apply(id, interaction.Capture) })
			capturePeriod(id, f.Samples, f.At)
		}
	})
	return frames, func() {
		unsubscribe()
		input.Lock()
		if input.owner == id {
			input.owner = 0
			input.level = envelope.Level{}
		}
		input.Unlock()
		release()
	}
}

func prepare(d *turn.Dependencies) {
	d.Source = captureMic{voiceMic{mic.Get()}}
	d.Words.Settings = singleTurn{d.Words.Settings}
	d.Recorder = noRecord{}
	// The outer admission path performs arbitration before posting a wake.
	// Never use an inferred speaker for shared lab turns.
	d.Arbiter = nil
	d.Voices = nil
	d.Muted = func() (bool, error) {
		admission.Lock()
		defer admission.Unlock()
		id := armed.Swap(0)
		s := State()
		if audioReserved() || id == 0 || s.ID != id || s.Phase != interaction.Starting || !unmuted() {
			return true, nil
		}
		active.Store(id)
		return false, nil
	}
	d.Speaker = &directSink{voiceSpeaker: voiceSpeaker{speaker.Get()}}
	d.Sound = replySound{voiceSound{speaker.Sound()}, d.Speaker.(*directSink)}
	failure := d.Failure
	d.Failure = func() {
		id := active.Load()
		if id != 0 {
			life.Apply(id, interaction.Failure)
			active.CompareAndSwap(id, 0)
		}
		failure()
	}
}

func observe(v *Voice, w *esphome.VoiceSatellite) {
	v.Turn().Ended.Listen(func(struct{}) {
		id := active.Swap(0)
		if s := State(); s.ID == id && (s.Phase == interaction.Speaking || s.Phase == interaction.Replying) {
			life.Apply(id, interaction.Failure)
		} else {
			life.Apply(id, interaction.Complete)
		}
	})
	bindWire(w)
}

// ESPHome has no per-audio run ID. Quarantine the wire until its terminal
// boundary, including after a local cancel. Never retag a queued reply.
func bindWire(w *esphome.VoiceSatellite) {
	var mu sync.Mutex
	var epoch uint64
	var offered, started, ended, runEnd bool
	pipe, audio, announce, accepted := w.OnPipelineEvent, w.OnTTSAudio, w.OnAnnounce, w.OnStartRequestAccepted
	w.OnAnnounce = func(a esphome.Announce) {
		if audioReserved() {
			return
		}
		a.StartConversation = false
		a.Text = ""
		announce(a)
	}
	w.OnStartRequestAccepted = func(port uint32, failed bool) {
		id := wireID.Load()
		if id == 0 {
			return
		}
		if !failed && (id != active.Load() || !State().Active()) {
			return
		}
		if failed {
			life.Apply(id, interaction.Failure)
			wireID.CompareAndSwap(id, 0)
		}
		accepted(port, failed)
	}
	w.OnTTSAudio = func(b []byte, end bool) {
		mu.Lock()
		defer mu.Unlock()
		id := wireID.Load()
		if id != epoch || !started || ended || id == 0 || id != active.Load() || !State().Active() {
			return
		}
		if len(b) > 0 {
			life.Apply(id, interaction.Audio)
		}
		audio(b, end)
	}
	w.OnPipelineEvent = func(e esphome.PipelineEvent) {
		mu.Lock()
		defer mu.Unlock()
		id := wireID.Load()
		if id == 0 {
			return
		}
		if epoch != id {
			epoch = id
			offered, started, ended, runEnd = false, false, false, false
		}
		// HA sends the stream from a separate task. Keep both boundaries
		// even on local cancellation. Do not pass a premature RUN_END to turn.
		switch e.Type {
		case api.VoiceAssistantEvent_VOICE_ASSISTANT_TTS_END:
			if offered {
				return
			}
			offered = e.Data["url"] != ""
		case api.VoiceAssistantEvent_VOICE_ASSISTANT_TTS_STREAM_START:
			if !streamMode.Load() || !offered || started {
				return
			}
			started = true
		case api.VoiceAssistantEvent_VOICE_ASSISTANT_TTS_STREAM_END:
			if !started || ended {
				return
			}
			ended = true
			if runEnd {
				defer func() {
					if id == active.Load() && State().Active() {
						pipe(esphome.PipelineEvent{Type: api.VoiceAssistantEvent_VOICE_ASSISTANT_RUN_END})
					}
					wireID.CompareAndSwap(id, 0)
				}()
			}
		case api.VoiceAssistantEvent_VOICE_ASSISTANT_RUN_END:
			runEnd = true
			if streamMode.Load() && offered && !ended {
				return
			}
			defer wireID.CompareAndSwap(id, 0)
		}
		if id != active.Load() || !State().Active() {
			return
		}
		switch e.Type {
		case api.VoiceAssistantEvent_VOICE_ASSISTANT_STT_VAD_END:
			life.Apply(id, interaction.SpeechEnd)
		case api.VoiceAssistantEvent_VOICE_ASSISTANT_STT_END:
			life.Apply(id, interaction.STT)
			e.Data = nil
		case api.VoiceAssistantEvent_VOICE_ASSISTANT_INTENT_START:
			life.Apply(id, interaction.Intent)
		case api.VoiceAssistantEvent_VOICE_ASSISTANT_INTENT_END:
			e.Data = nil
		case api.VoiceAssistantEvent_VOICE_ASSISTANT_TTS_START:
			life.Apply(id, interaction.TTS)
			e.Data = nil
		case api.VoiceAssistantEvent_VOICE_ASSISTANT_ERROR:
			life.Apply(id, interaction.Failure)
			e.Data = nil
		case api.VoiceAssistantEvent_VOICE_ASSISTANT_WAKE_WORD_REJECTED:
			life.Apply(id, interaction.Stop)
		}
		pipe(e)
	}
}

// Run checks privacy and connectivity even when Glass is asleep or covered.
func (v *Voice) Run(ctx context.Context) error {
	defer privacy.Get().Watch(func() {
		if !unmuted() {
			v.CancelVoice()
		}
	})()
	child, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(100 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-child.Done():
				return
			case <-tick.C:
				s := State()
				if (s.Active() && (!v.Ready() || !unmuted())) || (!s.Active() && v.Turn().Busy()) {
					v.CancelVoice()
				}
				if !v.Ready() {
					wireID.Store(0)
				}
			}
		}
	}()
	defer func() {
		cancel()
		<-done
		life.Apply(State().ID, interaction.Stop)
		wireID.Store(0)
		active.Store(0)
		armed.Store(0)
	}()
	return v.Satellite.Run(child)
}
