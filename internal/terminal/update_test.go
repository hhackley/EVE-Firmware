//go:build eve_native && eve_connectivity

package terminal

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"
)

func TestApplicationTransport(t *testing.T) {
	unblock := make(chan struct{})
	c := server(t, func(w http.ResponseWriter, r *http.Request) {
		var data map[string]any
		if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer "+token || json.NewDecoder(r.Body).Decode(&data) != nil || data["terminal_id"] != uuid || data["schema_version"] != float64(1) || data["protocol"] != float64(1) {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/v1/terminals/application":
			w.WriteHeader(200)
			w.(http.Flusher).Flush()
			<-unblock
		case "/v1/terminals/config":
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, settings)
		default:
			http.Redirect(w, r, "/v1/terminals/config", 307)
		}
	})
	defer close(unblock)
	if c.save("authority", fields{"credential": token}) != nil {
		t.Fatal("authority")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, e := c.Application(ctx, "application"); e == nil {
		t.Fatal("offline request")
	}
	c.set(Connected)
	for _, obj := range []string{"../config", "release"} {
		if _, e := c.Application(ctx, obj); e == nil {
			t.Fatal("path or redirect accepted")
		}
	}
	body, e := c.Application(ctx, "application")
	if e != nil {
		t.Fatal(e)
	}
	defer body.Close()
	if e = c.fetch(ctx, token); e != nil {
		t.Fatal("management blocked by download", e)
	}
}
