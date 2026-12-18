package terminal

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
)

// House uses the installed identity read-only. Only the supervisor enrolls,
// rotates authority, synchronizes config or reports heartbeat.
func (c *Client) House(ctx context.Context, action, id, since string, revision uint64, value int) ([]byte, error) {
	res, err := c.houseRequest(ctx, action, id, since, revision, value)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	limit := int64(256 << 10)
	if action == "snapshot" || action == "frame" || action == "last-event" || action == "capture" || action == "radar" {
		limit = 2500000
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || int64(len(b)) > limit {
		return nil, Offline
	}
	return b, nil
}

// LiveCamera uses a dedicated client. The caller owns cancellation and stall deadlines.
func (c *Client) LiveCamera(ctx context.Context, id string, revision uint64) (io.ReadCloser, error) {
	res, err := c.houseRequest(ctx, "live", id, "", revision, 0)
	if err != nil {
		return nil, err
	}
	if res.Header.Get("Content-Type") != "application/x-eve-fmp4" {
		res.Body.Close()
		return nil, Invalid
	}
	return res.Body, nil
}

func (c *Client) houseRequest(ctx context.Context, action, id, since string, revision uint64, value int) (*http.Response, error) {
	a, err := c.load("authority")
	token := a.str("credential")
	if err != nil || !tokenPattern.MatchString(token) || token[:3] != "et_" {
		return nil, Invalid
	}
	data, _ := json.Marshal(fields{"terminal_id": c.id, "protocol": 1, "action": action, "id": id, "since": since, "revision": revision, "value": value})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.origin+"/v1/terminals/house", bytes.NewReader(data))
	if err != nil {
		return nil, Invalid
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	client := *c.http
	if action == "live" {
		client.Timeout = 0
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, Offline
	}
	if res.StatusCode != 200 {
		res.Body.Close()
		return nil, Invalid
	}
	return res, nil
}
