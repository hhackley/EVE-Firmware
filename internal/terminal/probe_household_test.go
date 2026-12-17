//go:build eve_household

package terminal

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHouseholdProbe(t *testing.T) {
	for _, code := range []int{401, 404, 200} {
		c := server(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "POST" || r.URL.Path != "/v1/terminals/config" || strings.TrimSpace(r.Header.Get("Authorization")) != "Bearer" {
				t.Error("unexpected request")
			}
			w.WriteHeader(code)
		}))
		if c.Probe(context.Background()) != (code == 401) {
			t.Error("unexpected probe result", code)
		}
		if _, e := os.Stat(filepath.Join(c.dir, "authority")); !os.IsNotExist(e) {
			t.Error("probe touched enrollment")
		}
	}
}
