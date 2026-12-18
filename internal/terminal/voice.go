package terminal

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"
)

type ClockAction struct {
	Op     string `json:"op,omitempty"`
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	End    int64  `json:"end"`
	Paused int    `json:"paused"`
}

type VoiceAction struct {
	Clock  *ClockAction
	Timer  int
	Camera string
}

// Voice exchanges one bounded PCM utterance over the enrolled pinned transport.
func (c *Client) Voice(ctx context.Context, session, notice, clocks string, audio []byte, play func([]byte) error, action func(VoiceAction) error) (int, error) {
	a, err := c.load("authority")
	token := a.str("credential")
	if err != nil || !tokenPattern.MatchString(token) || token[:3] != "et_" {
		return 0, Invalid
	}
	req, err := http.NewRequestWithContext(ctx, "POST", c.origin+"/v1/terminals/voice", bytes.NewReader(audio))
	if err != nil {
		return 0, Invalid
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-Terminal", c.id)
	req.Header.Set("X-Session", session)
	req.Header.Set("X-Clock", clocks)
	if notice != "" {
		req.Header.Set("X-Notice", notice)
	}
	client := *c.http
	client.Timeout = 95 * time.Second
	res, err := client.Do(req)
	if err != nil {
		return 0, Offline
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return 0, Invalid
	}
	return consumeSpeech(res.Body, play, action)
}

func consumeSpeech(r io.Reader, play func([]byte) error, action func(VoiceAction) error) (int, error) {
	scan := bufio.NewScanner(io.LimitReader(r, 8<<20))
	acted := false
	changes := 0
	audio := false
	for scan.Scan() {
		var packet struct {
			Audio       []byte
			Done, Error bool
			Follow      int
			VoiceAction
		}
		if json.Unmarshal(scan.Bytes(), &packet) != nil || packet.Error {
			return 0, Invalid
		}
		if packet.Clock != nil {
			changes++
			if changes > 6 || audio || acted || packet.Done || packet.Camera != "" || packet.Timer != 0 || len(packet.Audio) > 0 {
				return 0, Invalid
			}
			if err := action(packet.VoiceAction); err != nil {
				return 0, err
			}
			continue
		}
		if packet.Timer != 0 || packet.Camera != "" {
			if audio || acted || packet.Done || len(packet.Audio) > 0 || packet.Timer < 0 || packet.Timer > 86400 || packet.Timer > 0 && packet.Camera != "" {
				return 0, Invalid
			}
			if err := action(packet.VoiceAction); err != nil {
				return 0, err
			}
			acted = true
			continue
		}
		if packet.Done && len(packet.Audio) == 0 && packet.Follow >= 0 && packet.Follow <= 12 {
			return packet.Follow, nil
		}
		if packet.Done || len(packet.Audio) == 0 || len(packet.Audio)%2 != 0 {
			return 0, Invalid
		}
		audio = true
		if err := play(packet.Audio); err != nil {
			return 0, err
		}
	}
	return 0, Offline
}
