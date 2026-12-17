//go:build eve_household

package terminal

import "context"

// Probe checks the pinned HTTPS route before consuming a grant. An empty
// bearer must be refused. No local or remote enrollment state is changed.
func (c *Client) Probe(ctx context.Context) bool {
	_, err := c.post(ctx, "config", "", fields{"schema_version": 1})
	return err == Revoked
}
