package sendspin

import (
	"context"
	"time"

	"github.com/gorilla/websocket"
)

// Dial runs the existing Sendspin session over an outbound connection.
func Dial(ctx context.Context, addr, name string, identity Identity, out *Output, bg Arbitration, callbacks Callbacks) error {
	dialer := websocket.Dialer{HandshakeTimeout: 4 * time.Second}
	conn, res, err := dialer.DialContext(ctx, "ws://"+addr+Path, nil)
	if err != nil {
		if res != nil {
			res.Body.Close()
		}
		return err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	defer callbacks.state(StateOff)
	s := newSession(conn, out, bg, name, identity, callbacks)
	return s.run(ctx)
}
