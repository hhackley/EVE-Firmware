//go:build eve_native && eve_connectivity

package terminal

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"
)

// The restricted proxy authorizes each object with an ordinary config
// request. Never send a bearer to a URL supplied by an update.
func (c *Client) Application(ctx context.Context, object string) (io.ReadCloser, error) {
	if (object != "release" && object != "application") || c.Snapshot().State != Connected {
		return nil, Offline
	}
	a, e := c.load("authority")
	t := a.str("credential")
	if e != nil || !tokenPattern.MatchString(t) || t[:3] != "et_" {
		return nil, Invalid
	}
	b, _ := json.Marshal(fields{"terminal_id": c.id, "protocol": 1, "schema_version": 1})
	r, e := http.NewRequestWithContext(ctx, "POST", c.origin+"/v1/terminals/"+object, bytes.NewReader(b))
	if e != nil {
		return nil, Invalid
	}
	r.Header.Set("Authorization", "Bearer "+t)
	r.Header.Set("Content-Type", "application/json")
	// The management transport has a single connection slot. A slow download must never occupy it.
	tr, ok := c.http.Transport.(*http.Transport)
	if !ok {
		return nil, Invalid
	}
	h := &http.Client{Transport: tr.Clone(), CheckRedirect: c.http.CheckRedirect, Timeout: 2 * time.Minute}
	resp, e := h.Do(r)
	if e != nil {
		return nil, Offline
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, Invalid
	}
	return resp.Body, nil
}
