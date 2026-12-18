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
	res, err := c.http.Do(req)
	if err != nil {
		return nil, Offline
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, Invalid
	}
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
