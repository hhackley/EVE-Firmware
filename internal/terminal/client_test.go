package terminal

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	uuid     = "10000000-0000-4000-8000-000000000001"
	origin   = "https://192.168.1.10:8443"
	settings = `{"revision":1,"schema_version":1,"display_name":"Demo","room":"Lab","time_zone":"UTC","locale":"en-US","brightness":50,"idle_seconds":60,"interval":30,"indicator":"static","follow_up":false}`
)

var grant = "eg_" + strings.Repeat("a", 43)
var token = "et_" + strings.Repeat("b", 43)

func server(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	s := httptest.NewTLSServer(h)
	t.Cleanup(s.Close)
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw})
	dir := t.TempDir()
	if os.Chmod(dir, 0700) != nil {
		t.Fatal("dir")
	}
	c, e := New(dir, uuid, origin, "0.0.13", ca)
	if e != nil {
		t.Fatal(e)
	}
	// Test-only endpoint substitution retains full loopback certificate verification.
	c.origin = s.URL
	return c
}
func known() (bool, bool) { return true, true }
func TestLifecycle(t *testing.T) {
	var calls atomic.Int32
	c := server(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var m fields
		if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&m) != nil || m["terminal_id"] != uuid || m["protocol"] != float64(1) {
			t.Error("request")
		}
		auth := r.Header.Get("Authorization")
		if r.URL.Path != "/v1/terminals/enroll" && auth != "Bearer "+token {
			t.Error("authority")
		}
		switch calls.Add(1) {
		case 1:
			if r.URL.Path != "/v1/terminals/enroll" || auth != "Bearer "+grant || len(m) != 2 {
				t.Error("grant")
			}
			json.NewEncoder(w).Encode(fields{"credential": token})
		case 2, 4:
			if m["schema_version"] != float64(1) || len(m) != 3 {
				t.Error("fetch")
			}
			fmt.Fprint(w, settings)
		case 3:
			if m["muted"] != true || len(m) != 10 || m["revision"] != float64(1) {
				t.Error("heartbeat")
			}
			fmt.Fprint(w, `{"revision":1,"interval":30}`)
		default:
			w.WriteHeader(401)
		}
	})
	ctx := t.Context()
	if c.Enroll(ctx, grant) != nil || c.Enroll(ctx, grant) == nil {
		t.Fatal("replay")
	}
	if !private(filepath.Join(c.dir, "authority"), false) {
		t.Fatal("permissions")
	}
	if e := c.cycle(ctx, token, true); e != nil {
		t.Fatal(e)
	}
	if e := c.Run(ctx, known); e != Revoked || strings.Contains(e.Error(), token) {
		t.Fatal("reject")
	}
	if c.Run(ctx, known) != Revoked || calls.Load() != 5 {
		t.Fatal("retry")
	}
	if c.Reset() != nil || c.Run(ctx, known) != Unenrolled {
		t.Fatal("reset")
	}
}
func TestLostResponse(t *testing.T) {
	var calls atomic.Int32
	c := server(t, func(w http.ResponseWriter, r *http.Request) { calls.Add(1); panic(http.ErrAbortHandler) })
	for range 2 {
		if c.Enroll(t.Context(), grant) == nil {
			t.Fatal("accepted")
		}
	}
	if calls.Load() != 1 {
		t.Fatal("resent")
	}
}
func TestTransport(t *testing.T) {
	probe := httptest.NewTLSServer(http.NotFoundHandler())
	defer probe.Close()
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: probe.Certificate().Raw})
	for _, u := range []string{"http://192.168.1.1:443", origin + "/", origin + "?x", origin + "#x", "https://example.org:443", "https://8.8.8.8:443", "https://x@192.168.1.1:443"} {
		if _, e := transport(u, ca); e == nil {
			t.Fatal(u)
		}
	}
	var calls atomic.Int32
	c := server(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Redirect(w, r, "/unexpected", 307)
	})
	tr := c.http.Transport.(*http.Transport)
	for _, name := range []string{"bad.invalid", ""} {
		tr.TLSClientConfig.ServerName = name
		if name == "" {
			tr.TLSClientConfig.RootCAs = x509.NewCertPool()
		}
		if _, e := c.post(t.Context(), "config", token, fields{}); e != Invalid {
			t.Fatal("tls")
		}
	}
	if calls.Load() != 0 {
		t.Fatal("tls leak")
	}
	c = server(t, func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			http.Redirect(w, r, "/unexpected", 307)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, "{}"+strings.Repeat(" ", 8192))
	})
	for i := 1; i <= 2; i++ {
		if _, e := c.post(t.Context(), "config", token, fields{}); e != Invalid || calls.Load() != int32(i) {
			t.Fatal("bounds")
		}
	}
}
func TestValidation(t *testing.T) {
	for _, b := range []string{settings + "{}", strings.Replace(settings, "false", "true", 1), strings.Replace(settings, "30", "301", 1), strings.Replace(settings, "50", "50.0", 1), strings.Replace(settings, "UTC", "bad", 1), strings.Replace(settings, "{", `{"revision":2,`, 1), strings.Replace(settings, "{", `{"extra":2,`, 1)} {
		if m, e := decode([]byte(b)); e == nil {
			if _, e = m.config(); e == nil {
				t.Fatal("invalid accepted")
			}
		}
	}
	for i := range 100 {
		if d := backoff(i); d < 2*time.Second || d > 300*time.Second {
			t.Fatal(d)
		}
	}
}
func TestRecovery(t *testing.T) {
	var calls atomic.Int32
	c := server(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch calls.Add(1) {
		case 1:
			w.WriteHeader(503)
		case 2:
			fmt.Fprint(w, settings)
		case 3:
			fmt.Fprint(w, `{"revision":2,"interval":30}`)
		case 4:
			fmt.Fprint(w, strings.Replace(settings, "1", "2", 1))
		default:
			fmt.Fprint(w, settings)
		}
	})
	ctx := t.Context()
	if c.cycle(ctx, token, true) != Offline || c.cycle(ctx, token, true) != nil || c.Snapshot().Config.Revision != 2 {
		t.Fatal("recover")
	}
	if c.fetch(ctx, token) != Invalid {
		t.Fatal("stale")
	}
	if os.WriteFile(filepath.Join(c.dir, ".pending-test"), []byte("partial"), 0600) != nil {
		t.Fatal("interrupt")
	}
	m, e := c.load("cache")
	if e != nil || m.num("revision") != 2 {
		t.Fatal("cache")
	}
	if c.save("authority", fields{"credential": token}) != nil {
		t.Fatal("save")
	}
	stop, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- c.Run(stop, func() (bool, bool) { return false, false }) }()
	cancel()
	select {
	case e := <-done:
		if e != context.Canceled {
			t.Fatal(e)
		}
	case <-time.After(time.Second):
		t.Fatal("shutdown")
	}
}

func TestSchedule(t *testing.T) {
	var calls atomic.Int32
	c := server(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch calls.Add(1) {
		case 1:
			w.WriteHeader(503)
		case 2:
			fmt.Fprint(w, strings.Replace(settings, "30", "45", 1))
		case 3:
			fmt.Fprint(w, `{"revision":1,"interval":45}`)
		default:
			w.WriteHeader(401)
		}
	})
	if c.save("authority", fields{"credential": token}) != nil {
		t.Fatal("storage")
	}
	n := 0
	c.after = func(d time.Duration) <-chan time.Time {
		n++
		if c.Run(t.Context(), known) != Invalid {
			t.Fatal("overlap")
		}
		if n == 1 && (d > 4*time.Second || c.Snapshot().State != Offline) || n == 2 && (d != 45*time.Second || c.Snapshot().State != Connected) || n > 2 {
			t.Fatal("schedule")
		}
		return time.After(0)
	}
	if c.Run(t.Context(), known) != Revoked || n != 2 {
		t.Fatal("stop")
	}
}

func TestPrivateStorage(t *testing.T) {
	c := server(t, func(w http.ResponseWriter, r *http.Request) { t.Error("unexpected network") })
	if c.save("authority", fields{"credential": token}) != nil {
		t.Fatal("save")
	}
	path := filepath.Join(c.dir, "authority")
	if os.Chmod(path, 0644) != nil || c.Run(t.Context(), known) != Invalid {
		t.Fatal("mode")
	}
	if os.Chmod(path, 0600) != nil {
		t.Fatal("restore")
	}
	c.binding = "changed"
	if c.Run(t.Context(), known) != Invalid {
		t.Fatal("binding")
	}
	lock, e := c.lockDirectory()
	if e != nil {
		t.Fatal(e)
	}
	if c.Reset() != Invalid {
		t.Fatal("concurrent reset")
	}
	lock.Close()
	if c.Reset() != nil {
		t.Fatal("local removal")
	}
	if os.Symlink("cache", path) != nil || c.Run(t.Context(), known) != Invalid {
		t.Fatal("symlink")
	}
}
func TestStopConditions(t *testing.T) {
	for _, status := range []int{401, 409, 422, 429} {
		c := server(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "400")
			w.WriteHeader(status)
		})
		_, err := c.post(t.Context(), "config", token, fields{"schema_version": 1})
		if err != map[int]State{401: Revoked, 409: Incompatible, 422: Invalid, 429: Offline}[status] {
			t.Fatal(status)
		}
		if status == 429 && c.retryAfter != 300*time.Second {
			t.Fatal("retry cap")
		}
	}
}

func TestHouseholdProvisioning(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	s := httptest.NewTLSServer(http.NotFoundHandler())
	defer s.Close()
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw})
	if err := os.WriteFile(filepath.Join(dir, "ca.pem"), ca, 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "terminal.json")
	write := func(extra string) {
		if err := os.WriteFile(path, []byte(fmt.Sprintf(`{"terminal_id":%q,"origin":%q%s}`, uuid, origin, extra)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("")
	if _, err := OpenHousehold(dir, "0.0.0"); err != nil {
		t.Fatal(err)
	}
	write(`,"synthetic":true`)
	if _, err := OpenHousehold(dir, "0.0.0"); err == nil {
		t.Fatal("lab config accepted")
	}
}
