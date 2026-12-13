//go:build eve_synthetic

package voice

import (
	"context"
	"github.com/ygelfand/LANovo/internal/hardware/mic"
	"github.com/ygelfand/LANovo/internal/interaction"
	esphome "github.com/ygelfand/go-esphome-device"
	"github.com/ygelfand/go-esphome-device/api"
	"github.com/ygelfand/libcountertop/pkg/assistant/turn"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
	"testing"
	"time"
)

type fakeWake struct{ w schema.Wake }

func (f fakeWake) Read() schema.Wake             { return f.w }
func (fakeWake) Update(func(*schema.Wake)) error { return nil }
func TestFollowUpInhibited(t *testing.T) {
	f := fakeWake{schema.Wake{Words: []schema.WakeWord{{FollowUp: 9}}}}
	if (singleTurn{f}).Read().Slot(0).FollowUp != 0 || f.w.Slot(0).FollowUp != 9 {
		t.Fatal("follow up")
	}
}
func TestWireAndCapture(t *testing.T) {
	life = interaction.New()
	defer func() { life = interaction.New(); active.Store(0); wireID.Store(0) }()
	id, _ := life.Begin(interaction.Wake, true, true)
	active.Store(id)
	m := &mic.Mics{}
	_, stop := (captureMic{voiceMic{m}}).Listen("turn")
	if State().Phase != interaction.Starting {
		t.Fatal("button only")
	}
	m.Speech.Emit(mic.Frame{Samples: []int16{1}})
	if State().Phase != interaction.Listening {
		t.Fatal("capture")
	}
	count := 0
	w := &esphome.VoiceSatellite{
		OnPipelineEvent: func(e esphome.PipelineEvent) {
			count++
			if len(e.Data) != 0 {
				t.Fatal("metadata leak")
			}
		},
		OnTTSAudio: func([]byte, bool) { count++ },
		OnAnnounce: func(a esphome.Announce) {
			if a.StartConversation || a.Text != "" {
				t.Fatal("announce")
			}
		},
	}
	bindWire(w)
	w.OnAnnounce(esphome.Announce{StartConversation: true, Text: "fixture"})
	for _, kind := range []api.VoiceAssistantEvent{api.VoiceAssistantEvent_VOICE_ASSISTANT_STT_END, api.VoiceAssistantEvent_VOICE_ASSISTANT_INTENT_END, api.VoiceAssistantEvent_VOICE_ASSISTANT_TTS_START} {
		w.OnPipelineEvent(esphome.PipelineEvent{Type: kind, Data: map[string]string{"text": "fixture", "continue_conversation": "1"}})
	}
	w.OnTTSAudio([]byte{1, 2}, false)
	if State().Phase != interaction.Replying {
		t.Fatal("premature speaking")
	}
	life.Apply(id, interaction.Stop)
	w.OnTTSAudio([]byte{3}, false)
	w.OnPipelineEvent(esphome.PipelineEvent{Type: api.VoiceAssistantEvent_VOICE_ASSISTANT_RUN_END})
	if count != 3 || wireID.Load() != 0 || State().Phase != interaction.Cancelled {
		t.Fatal("stale wire")
	}
	stop()
	if m.Speech.Listeners() != 0 {
		t.Fatal("listener leak")
	}
}

type fakeSink struct{ writes []int }

func (f *fakeSink) PlayVoice(samples []int16) { f.writes = append(f.writes, len(samples)) }
func (*fakeSink) Queued() int                 { return 0 }
func TestPinnedStream(t *testing.T) {
	s := turn.NewReply(0, 0, 650*time.Millisecond)
	for range 20 {
		s.Send(make([]byte, 1280))
	}
	s.Done()
	out := &fakeSink{}
	first := false
	if err := s.Play(t.Context(), out, func() {
		first = true
		if len(out.writes) != 0 {
			t.Fatal("first bytes")
		}
	}); err != nil {
		t.Fatal(err)
	}
	// 17 x 40 ms crosses startup. Empty sink forces an 80 ms rebuffer.
	if !first || len(out.writes) != 3 || out.writes[0] != 17*640 || out.writes[1] != 1280 || out.writes[2] != 640 {
		t.Fatal(out.writes)
	}
}
func TestPinnedBlockedReadCancel(t *testing.T) {
	s := turn.NewReply(0, 0, 650*time.Millisecond)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); s.Play(ctx, &fakeSink{}, func() {}) }()
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("stalled")
	}
}

type fakeClaim struct{ done chan struct{} }

func (f fakeClaim) Done() <-chan struct{} { return f.done }
func (fakeClaim) Quiet() time.Time        { return time.Time{} }
func (fakeClaim) Stopped() bool           { return false }
func (fakeClaim) Err() error              { return nil }
func TestPlaybackAttribution(t *testing.T) {
	for _, confirmed := range []bool{false, true} {
		m := interaction.New()
		id, _ := m.Begin(interaction.Manual, true, true)
		m.Apply(id, interaction.Capture)
		m.Apply(id, interaction.Audio)
		f := fakeClaim{make(chan struct{})}
		close(f.done)
		c := &observed{f, make(chan struct{})}
		c.watch(id, m, func(n uint64) bool { return confirmed && n == id })
		<-c.Done()
		st := m.Snapshot()
		if st.Seen[interaction.Playback] != confirmed || st.Seen[interaction.Drained] != confirmed || !confirmed && st.Phase != interaction.Failed {
			t.Fatal("claim")
		}
	}
}

func TestSeparatedStreamBoundary(t *testing.T) {
	defer func() { life = interaction.New(); active.Store(0); wireID.Store(0); streamMode.Store(false) }()
	for _, early := range []bool{false, true} {
		for _, cancel := range []bool{false, true} {
			life = interaction.New()
			id, _ := life.Begin(interaction.Manual, true, true)
			life.Apply(id, interaction.Capture)
			active.Store(id)
			wireID.Store(id)
			streamMode.Store(true)
			var chunks, ends int
			const end = api.VoiceAssistantEvent_VOICE_ASSISTANT_RUN_END
			w := &esphome.VoiceSatellite{OnPipelineEvent: func(e esphome.PipelineEvent) {
				if e.Type == end {
					ends++
				}
			}, OnTTSAudio: func([]byte, bool) { chunks++ }}
			bindWire(w)
			emit := func(k api.VoiceAssistantEvent) {
				w.OnPipelineEvent(esphome.PipelineEvent{Type: k, Data: map[string]string{"url": "fixture"}})
			}
			emit(api.VoiceAssistantEvent_VOICE_ASSISTANT_TTS_END)
			if cancel {
				life.Apply(id, interaction.Stop)
			}
			if early {
				emit(end)
			}
			emit(api.VoiceAssistantEvent_VOICE_ASSISTANT_TTS_STREAM_START)
			w.OnTTSAudio([]byte{1}, false)
			if ends != 0 || wireID.Load() != id {
				t.Fatal("released too early")
			}
			emit(api.VoiceAssistantEvent_VOICE_ASSISTANT_TTS_STREAM_END)
			if !early {
				emit(end)
			}
			w.OnTTSAudio([]byte{2}, false)
			if wireID.Load() != 0 || cancel && (chunks != 0 || ends != 0) || !cancel && (chunks != 1 || ends != 1) {
				t.Fatal(early, cancel, chunks, ends)
			}
		}
	}
}

func TestCaptureLevel(t *testing.T) {
	life = interaction.New()
	defer func() { OrbLevel(0, ""); life = interaction.New(); active.Store(0); wireID.Store(0) }()
	m := &mic.Mics{}
	for range 2 {
		id, _ := life.Begin(interaction.Manual, true, true)
		active.Store(id)
		_, stop := (captureMic{voiceMic{m}}).Listen("turn")
		emit := func() { m.Speech.Emit(mic.Frame{Samples: []int16{8192}, At: time.Now()}) }
		emit()
		if OrbLevel(id, "Listening") != 0 {
			t.Fatal("hidden")
		}
		capturePeriod(id+1, []int16{8192}, time.Now())
		capturePeriod(id, []int16{8192}, time.Now().Add(-time.Second))
		if OrbLevel(id, "Listening") != 0 {
			t.Fatal("stale")
		}
		emit()
		if OrbLevel(id, "Listening") == 0 {
			t.Fatal("missing")
		}
		for _, label := range []string{"Microphone muted", "Offline", "Voice unavailable", "Speaking", ""} {
			if OrbLevel(id, label) != 0 || OrbLevel(id, "Listening") != 0 {
				t.Fatal(label)
			}
			emit()
		}
		life.Apply(id, interaction.Stop)
		emit()
		if OrbLevel(id, "Listening") != 0 {
			t.Fatal("cancel")
		}
		stop()
	}
}
