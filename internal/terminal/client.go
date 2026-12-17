package terminal

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Snapshot struct {
	State  State
	Config Config
}
type Client struct {
	retryAfter                         time.Duration
	id, origin, dir, binding, firmware string
	http                               *http.Client
	busy                               sync.Mutex
	mu                                 sync.RWMutex
	view                               Snapshot
	lastSync                           time.Time
	start                              time.Time
	after                              func(time.Duration) <-chan time.Time
}

func New(dir, id, origin, firmware string, ca []byte) (*Client, error) {
	h, e := transport(origin, ca)
	if e != nil || !idPattern.MatchString(id) || !version.MatchString(firmware) || len(firmware) > 48 {
		return nil, Invalid
	}
	sum := sha256.Sum256(append([]byte(id+":"+origin+":"), ca...))
	c := &Client{id: id, dir: dir, origin: origin, http: h, binding: hex.EncodeToString(sum[:]), firmware: firmware, after: time.After, start: time.Now()}
	if !private(dir, true) {
		return nil, Invalid
	}
	c.view.State = Unenrolled
	return c, nil
}
func private(path string, dir bool) bool {
	f, e := os.Lstat(path)
	if e != nil {
		return false
	}
	s, ok := f.Sys().(*syscall.Stat_t)
	if !ok || s.Uid != uint32(os.Geteuid()) {
		return false
	}
	if dir {
		return f.IsDir() && f.Mode().Perm() == 0700
	}
	return f.Mode().IsRegular() && s.Nlink == 1 && f.Mode().Perm() == 0600
}

func read(path string) ([]byte, error) {
	if !private(path, false) {
		return nil, Invalid
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, Invalid
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 8193))
	if e != nil || len(b) > 8192 {
		return nil, Invalid
	}
	return b, nil
}
func syncDir(dir string) error {
	d, e := os.Open(dir)
	if e != nil {
		return Invalid
	}
	defer d.Close()
	if d.Sync() != nil {
		return Invalid
	}
	return nil
}
func replace(dir, name string, b []byte) error {
	f, e := os.CreateTemp(dir, ".pending-")
	if e != nil {
		return Invalid
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	if f.Close() != nil || e != nil || os.Rename(f.Name(), filepath.Join(dir, name)) != nil {
		return Invalid
	}
	return syncDir(dir)
}
func (c *Client) Snapshot() Snapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.view
}
func (c *Client) set(s State) State {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.view.State = s
	if s == Connected {
		c.lastSync = time.Now()
	}
	return s
}
func (c *Client) load(name string) (fields, error) {
	path := filepath.Join(c.dir, name)
	if _, e := os.Lstat(path); errors.Is(e, os.ErrNotExist) {
		return nil, nil
	}
	b, e := read(path)
	if e != nil {
		return nil, Invalid
	}
	m, e := decode(b)
	if e != nil || m.str("binding") != c.binding {
		return nil, Invalid
	}
	delete(m, "binding")
	return m, nil
}
func (c *Client) save(name string, m fields) error {
	m["binding"] = c.binding
	b, e := json.Marshal(m)
	if e != nil || len(b) > 8192 {
		return Invalid
	}
	return replace(c.dir, name, b)
}

// The lab utility and daemon share this lock across process boundaries.
func (c *Client) lockDirectory() (*os.File, error) {
	if !private(c.dir, true) {
		return nil, Invalid
	}
	f, e := os.Open(c.dir)
	if e != nil {
		return nil, Invalid
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		f.Close()
		return nil, Invalid
	}
	return f, nil
}
func (c *Client) Reset() error {
	if !c.busy.TryLock() {
		return Invalid
	}
	defer c.busy.Unlock()
	lock, err := c.lockDirectory()
	if err != nil {
		return Invalid
	}
	defer lock.Close()
	files, e := os.ReadDir(c.dir)
	if e != nil {
		return Invalid
	}
	for _, f := range files {
		n := f.Name()
		if n == "authority" || n == "cache" || strings.HasPrefix(n, ".pending-") {
			if os.Remove(filepath.Join(c.dir, n)) != nil {
				return Invalid
			}
		}
	}
	c.mu.Lock()
	c.view = Snapshot{State: Unenrolled}
	c.mu.Unlock()
	return syncDir(c.dir)
}

// Enroll reserves a durable tombstone before sending the single request.
// Every failure after reservation requires deliberate reset and rotation.
func (c *Client) Enroll(ctx context.Context, grant string) error {
	if !c.busy.TryLock() {
		return Invalid
	}
	defer c.busy.Unlock()
	lock, err := c.lockDirectory()
	if err != nil {
		return Invalid
	}
	defer lock.Close()
	if !tokenPattern.MatchString(grant) || grant[:3] != "eg_" {
		return Invalid
	}
	f, e := os.OpenFile(filepath.Join(c.dir, "authority"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil || f.Close() != nil || syncDir(c.dir) != nil {
		return c.set(Invalid)
	}
	c.set(Enrolling)
	m, e := c.post(ctx, "enroll", grant, fields{})
	if e != nil {
		return c.set(e.(State))
	}
	t := m.str("credential")
	if len(m) != 1 || !tokenPattern.MatchString(t) || t[:3] != "et_" || c.save("authority", m) != nil {
		return c.set(Invalid)
	}
	c.set(Reconnecting)
	return nil
}
func (c *Client) fetch(ctx context.Context, t string) error {
	m, e := c.post(ctx, "config", t, fields{"schema_version": 1})
	if e != nil {
		return e
	}
	cfg, e := m.config()
	if e != nil {
		return e
	}
	old := c.Snapshot().Config
	if old == cfg {
		return nil
	}
	if cfg.Revision <= old.Revision || c.save("cache", m) != nil {
		return Invalid
	}
	c.mu.Lock()
	c.view.Config = cfg
	c.mu.Unlock()
	return nil
}
func (c *Client) cycle(ctx context.Context, t string, muted bool) error {
	if c.Snapshot().State != Connected {
		if e := c.fetch(ctx, t); e != nil {
			return e
		}
	}
	cfg := c.Snapshot().Config
	m, e := c.post(ctx, "heartbeat", t, fields{
		"firmware": c.firmware, "revision": cfg.Revision, "uptime": uint32(time.Since(c.start) / time.Second),
		"connection": "online", "muted": muted, "microphone": "unknown", "speaker": "unknown", "error": "none",
	})
	if e != nil {
		return e
	}
	r, i := m.num("revision"), m.num("interval")
	if len(m) != 2 || r < cfg.Revision || i < 15 || i > 300 {
		return Invalid
	}
	if r > cfg.Revision {
		if e = c.fetch(ctx, t); e != nil {
			return e
		}
		cfg = c.Snapshot().Config
		if cfg.Revision < r {
			return Invalid
		}
	}
	if r == cfg.Revision && i != cfg.Interval {
		return Invalid
	}
	return nil
}
func backoff(n int) time.Duration {
	ceiling := min(300, 4<<min(n, 7))
	return time.Duration(ceiling/2+rand.IntN(ceiling/2+1)) * time.Second
}

// Run owns requests until cancellation or operator intervention.
func (c *Client) Run(ctx context.Context, muted func() (bool, bool)) error {
	if !c.busy.TryLock() {
		return Invalid
	}
	defer c.busy.Unlock()
	lock, err := c.lockDirectory()
	if err != nil {
		return Invalid
	}
	defer lock.Close()
	a, e := c.load("authority")
	if e != nil {
		return c.set(Invalid)
	}
	if a == nil {
		return c.set(Unenrolled)
	}
	if a["rejected"] == true {
		return c.set(Revoked)
	}
	t := a.str("credential")
	if len(a) != 1 || !tokenPattern.MatchString(t) || t[:3] != "et_" {
		return c.set(Invalid)
	}
	m, e := c.load("cache")
	if e != nil {
		return c.set(Invalid)
	}
	if m != nil {
		cfg, e := m.config()
		if e != nil {
			return c.set(Invalid)
		}
		c.mu.Lock()
		c.view.Config = cfg
		c.mu.Unlock()
	}
	failures := 0
	for ctx.Err() == nil {
		if c.Snapshot().State != Connected {
			c.set(Reconnecting)
		}
		mute, known := muted()
		delay := 30 * time.Second
		e = Offline
		if known {
			e = c.cycle(ctx, t, mute)
		}
		switch e {
		case nil:
			c.set(Connected)
			failures = 0
			delay = time.Duration(c.Snapshot().Config.Interval) * time.Second
		case Offline:
			c.set(Offline)
			delay = max(backoff(failures), c.retryAfter)
			c.retryAfter = 0
			failures = min(7, failures+1)
		case Revoked:
			if c.save("authority", fields{"rejected": true}) != nil {
				os.Remove(filepath.Join(c.dir, "authority"))
			}
			return c.set(Revoked)
		default:
			return c.set(e.(State))
		}
		select {
		case <-ctx.Done():
		case <-c.after(delay):
		}
	}
	c.set(Disabled)
	return ctx.Err()
}

// OpenLab requires an independently provisioned private directory.
func OpenLab(dir, firmware string) (*Client, error) {
	return openProvisioned(dir, firmware, "lab.json", true)
}

// OpenHousehold accepts only terminal_id and origin, with a separate pinned CA.
func OpenHousehold(dir, firmware string) (*Client, error) {
	return openProvisioned(dir, firmware, "terminal.json", false)
}

func openProvisioned(dir, firmware, filename string, lab bool) (*Client, error) {
	if !private(dir, true) {
		return nil, Invalid
	}
	b, e := read(filepath.Join(dir, filename))
	if e != nil {
		return nil, Invalid
	}
	m, e := decode(b)
	if e != nil || (lab && (len(m) != 3 || m["synthetic"] != true)) || (!lab && len(m) != 2) {
		return nil, Invalid
	}
	ca, e := read(filepath.Join(dir, "ca.pem"))
	if e != nil {
		return nil, Invalid
	}
	return New(dir, m.str("terminal_id"), m.str("origin"), firmware, ca)
}

// DisplayInfo exposes only this client's short identifier and in-process
// successful cycle time. No transport or credential data leaves the client.
func (c *Client) DisplayInfo() (string, time.Time) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if !idPattern.MatchString(c.id) {
		return "", time.Time{}
	}
	return c.id[len(c.id)-8:], c.lastSync
}
