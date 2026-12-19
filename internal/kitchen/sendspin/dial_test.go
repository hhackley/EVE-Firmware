package sendspin

import (
	"context"
	"encoding/binary"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Sendspin/sendspin-go/pkg/protocol"
	"github.com/gorilla/websocket"
	"github.com/ygelfand/libcountertop/pkg/audio/background"
	"github.com/ygelfand/libcountertop/pkg/audio/mix"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

type fixtureSink struct{ engine *mix.Engine }

func (s fixtureSink) Attach(r Renderer)        { s.engine.Attach(r) }
func (s fixtureSink) FrameAt(time.Time) uint64 { return 48000 }

func TestOutboundPlaybackAndForegroundPriority(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	kick, pause := make(chan struct{}), make(chan struct{})
	serverError := make(chan error, 1)
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	fixture := &httptest.Server{Listener: listener, Config: &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		up := websocket.Upgrader{}
		conn, err := up.Upgrade(w, r, nil)
		if err != nil {
			serverError <- err
			return
		}
		serverError <- serveFixture(ctx, conn, kick, pause)
	})}}
	fixture.Start()
	defer fixture.Close()
	engine := mix.NewEngine(mix.Format{Rate: Rate, Channels: Channels, Period: 480}, nil)
	out := NewOutput(fixtureSink{engine})
	arb := &background.Arbiter{Ducked: engine.DuckMedia}
	states := make(chan string, 8)
	var volume atomic.Int32
	out.controls.Volume = fixtureVolume{&volume}
	finished := make(chan error, 1)
	go func() {
		finished <- Dial(ctx, strings.TrimPrefix(fixture.URL, "http://"), "Fixture Kitchen",
			Identity{ID: "eve-kitchen-fixture"}, out, arb, Callbacks{State: func(s string) { states <- s }})
	}()
	waitState := func(want string) {
		t.Helper()
		select {
		case got := <-states:
			if got != want {
				t.Fatalf("state %s, want %s", got, want)
			}
		case err := <-serverError:
			t.Fatalf("fixture stopped: %v", err)
		case <-ctx.Done():
			t.Fatalf("timed out waiting for %s", want)
		}
	}
	waitState(StateJoined)
	waitState(StatePlaying)
	close(kick)
	for out.queuedMs() < 100 || volume.Load() != 46 {
		select {
		case <-time.After(time.Millisecond):
		case <-ctx.Done():
			t.Fatal("PCM did not reach the speaker renderer")
		}
	}

	var frame uint64 = 48000
	level := func(stream schema.Stream) (float32, bool) {
		t.Helper()
		parts, _, _ := engine.Parts(frame, 960)
		frame += 480
		for _, part := range parts {
			if part.Stream == stream && part.Samples[0] != 0 {
				return part.Level * float32(part.Samples[0]), true
			}
		}
		return 0, false
	}
	full, audible := level(schema.StreamMedia)
	if !audible || full <= 0 {
		t.Fatal("decoded PCM was silent")
	}
	release := arb.Duck()
	engine.Push(schema.StreamFeedback, []int16{700, 700})
	if gain, audible := level(schema.StreamFeedback); !audible || gain <= 0 {
		t.Fatal("alarm lane was masked by music")
	}
	for range 7 {
		_, _ = level(schema.StreamMedia)
	}
	if ducked, ok := level(schema.StreamMedia); !ok || ducked >= full {
		t.Fatalf("music duck gain %v, want below %v", ducked, full)
	}
	release()
	arb.Hold(background.Exclusive)
	if _, audible := level(schema.StreamMedia); audible {
		t.Fatal("music leaked during the foreground claim")
	}
	engine.Push(schema.StreamVoice, []int16{700, 700})
	if gain, audible := level(schema.StreamVoice); !audible || gain <= 0 {
		t.Fatal("Shimmer lane was masked by music")
	}
	arb.Hold(background.Free)
	if _, audible := level(schema.StreamMedia); !audible {
		t.Fatal("active music did not return after the foreground claim")
	}
	arb.Hold(background.Exclusive)
	close(pause)
	waitState(StateJoined)
	arb.Hold(background.Free)
	if _, audible := level(schema.StreamMedia); audible {
		t.Fatal("music restarted after the server ended the manually paused stream")
	}
	cancel()
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("outbound connection did not stop")
	}
}

type fixtureVolume struct{ value *atomic.Int32 }

func (v fixtureVolume) Level() int { return int(v.value.Load()) }
func (v fixtureVolume) Set(i int)  { v.value.Store(int32(i)) }

func serveFixture(ctx context.Context, conn *websocket.Conn, kick, pause <-chan struct{}) error {
	defer conn.Close()
	var hello struct {
		Type    string
		Payload protocol.ClientHello
	}
	if err := conn.ReadJSON(&hello); err != nil {
		return err
	}
	if hello.Type != "client/hello" || hello.Payload.ClientID != "eve-kitchen-fixture" {
		return context.Canceled
	}
	send := func(kind string, data any) error {
		return conn.WriteJSON(protocol.Message{Type: kind, Payload: data})
	}
	if err := send("server/hello", protocol.ServerHello{Version: 1, ServerID: "fixture",
		ActiveRoles: []string{"player@v1"}, ConnectionReason: "playback"}); err != nil {
		return err
	}
	if err := send("server/command", protocol.ServerCommandMessage{Player: &protocol.PlayerCommand{
		Command: "volume", Volume: 46,
	}}); err != nil {
		return err
	}
	if err := send("stream/start", protocol.StreamStart{Player: &protocol.StreamStartPlayer{
		Codec: "pcm", SampleRate: Rate, Channels: Channels, BitDepth: Bits,
	}}); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-kick:
	}
	chunk := make([]byte, protocol.BinaryMessageHeaderSize+Rate*Channels/2)
	chunk[0] = protocol.AudioChunkMessageType
	binary.BigEndian.PutUint64(chunk[1:], uint64(time.Now().Add(time.Second).UnixMicro()))
	for i := protocol.BinaryMessageHeaderSize; i < len(chunk); i += 2 {
		binary.LittleEndian.PutUint16(chunk[i:], 1000)
	}
	if err := conn.WriteMessage(websocket.BinaryMessage, chunk); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-pause:
	}
	if err := send("stream/end", protocol.StreamEnd{}); err != nil {
		return err
	}
	<-ctx.Done()
	return nil
}
