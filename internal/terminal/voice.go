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
	Ack     string
	Clock   *ClockAction
	Timer   int
	Camera  string
	Display string
}

// Voice exchanges one bounded PCM utterance over the enrolled pinned transport.
func (c *Client) Voice(ctx context.Context, session, notice, clocks string, audio []byte, play func([]byte, int) error, action func(VoiceAction) error) (int, error) {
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
	req.Header.Set("X-Voice-Protocol", "3")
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
	return consumeSpeech(res.Body, play, func(cmd VoiceAction) error {
		err := action(cmd)
		if (cmd.Clock == nil && cmd.Camera == "" && cmd.Display == "") || cmd.Ack == "" || ctx.Err() != nil {
			return err
		}
		status := "saved"
		if err == Invalid {
			status = "failed"
		} else if err != nil {
			status = "unknown"
		}
		// The stream occupies the pinned transport's single connection.
		// Clone the transport (including certificate checks) for the receipt.
		ack, e := http.NewRequestWithContext(ctx, "POST", req.URL.String(), bytes.NewBufferString(status))
		if e != nil {
			return e
		}
		ack.Header = req.Header.Clone()
		ack.Header.Del("X-Clock")
		ack.Header.Set("X-Clock-Ack", cmd.Ack)
		receipt := client
		receipt.Timeout = 4 * time.Second
		receipt.Transport = client.Transport.(*http.Transport).Clone()
		result, e := receipt.Do(ack)
		// If the receipt is lost, keep reading for Core's timeout reply.
		// Never retry the clock action.
		if e == nil {
			result.Body.Close()
		}
		return ctx.Err()
	})
}

func consumeSpeech(r io.Reader, play func([]byte, int) error, action func(VoiceAction) error) (int, error) {
	scan := bufio.NewScanner(io.LimitReader(r, 8<<20))
	acted := false
	changes := 0
	audio := false
	for scan.Scan() {
		var packet struct {
			Audio        []byte
			Done, Error  bool
			Follow, Rate int
			VoiceAction
		}
		if json.Unmarshal(scan.Bytes(), &packet) != nil || packet.Error {
			return 0, Invalid
		}
		if packet.Clock != nil {
			changes++
			if changes > 6 || audio || acted || packet.Done || packet.Camera != "" || packet.Display != "" || packet.Timer != 0 || len(packet.Audio) > 0 {
				return 0, Invalid
			}
			if err := action(packet.VoiceAction); err != nil {
				return 0, err
			}
			continue
		}
		if packet.Timer != 0 || packet.Camera != "" || packet.Display != "" {
			if packet.Display != "" && (packet.Timer != 0 || packet.Camera != "" || len(packet.Display) > 32) {
				return 0, Invalid
			}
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
		if packet.Rate == 0 {
			packet.Rate = 16000
		}
		if packet.Rate != 16000 && packet.Rate != 24000 {
			return 0, Invalid
		}
		if err := play(packet.Audio, packet.Rate); err != nil {
			return 0, err
		}
	}
	return 0, Offline
}
