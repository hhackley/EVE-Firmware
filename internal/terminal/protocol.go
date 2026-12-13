// Package terminal implements the outbound Core v1 management channel.
package terminal

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type State string

const (
	Disabled     State = "Disabled"
	Unenrolled   State = "Unenrolled"
	Enrolling    State = "Enrolling"
	Connected    State = "Connected"
	Reconnecting State = "Reconnecting"
	Offline      State = "Offline"
	Revoked      State = "Revoked"
	Incompatible State = "Incompatible"
	Invalid      State = "Configuration error"
)

func (s State) Error() string { return string(s) }

var (
	idPattern    = regexp.MustCompile("^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$")
	tokenPattern = regexp.MustCompile("^e[gt]_[A-Za-z0-9_-]{43}$")
	label        = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9 _-]{0,47}$")
	version      = regexp.MustCompile("^[0-9]+[.][0-9]+[.][0-9]+([-+][A-Za-z0-9.-]+)?$")
)

type Config struct {
	Revision                            int64
	Name, Room, Locale, Zone, Indicator string
	Brightness, Idle, Interval          int64
}
type fields map[string]any

// All v1 responses are flat. Reject duplicate keys before interpretation.
func decode(b []byte) (fields, error) {
	if len(b) > 8192 || !utf8.Valid(b) {
		return nil, Invalid
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if t, e := d.Token(); e != nil || t != json.Delim('{') {
		return nil, Invalid
	}
	m := fields{}
	for d.More() {
		k, e := d.Token()
		key, ok := k.(string)
		if e != nil || !ok || m[key] != nil {
			return nil, Invalid
		}
		v, e := d.Token()
		if e != nil {
			return nil, Invalid
		}
		switch v.(type) {
		case string, bool, json.Number:
			m[key] = v
		default:
			return nil, Invalid
		}
	}
	if t, e := d.Token(); e != nil || t != json.Delim('}') {
		return nil, Invalid
	}
	if _, e := d.Token(); e != io.EOF {
		return nil, Invalid
	}
	return m, nil
}
func (m fields) str(k string) string { s, _ := m[k].(string); return s }
func (m fields) num(k string) int64 {
	n, ok := m[k].(json.Number)
	if !ok {
		return -1
	}
	i, e := n.Int64()
	if e != nil {
		return -1
	}
	return i
}
func (m fields) config() (Config, error) {
	c := Config{m.num("revision"), m.str("display_name"), m.str("room"), m.str("locale"), m.str("time_zone"), m.str("indicator"), m.num("brightness"), m.num("idle_seconds"), m.num("interval")}
	if m.num("schema_version") != 1 {
		return Config{}, Incompatible
	}
	switch c.Zone {
	case "UTC", "America/Chicago", "America/New_York", "America/Denver", "America/Los_Angeles":
	default:
		return Config{}, Invalid
	}
	if len(m) != 11 || m["follow_up"] != false || c.Revision < 1 || !label.MatchString(c.Name) || !label.MatchString(c.Room) ||
		(c.Locale != "en-US" && c.Locale != "en-GB") || (c.Indicator != "static" && c.Indicator != "pulse") ||
		c.Brightness < 1 || c.Brightness > 100 || c.Idle < 15 || c.Idle > 3600 || c.Interval < 15 || c.Interval > 300 {
		return Config{}, Invalid
	}
	return c, nil
}

func transport(origin string, ca []byte) (*http.Client, error) {
	host, port, e := net.SplitHostPort(strings.TrimPrefix(origin, "https://"))
	ip, err := netip.ParseAddr(host)
	p, pe := strconv.ParseUint(port, 10, 16)
	roots := x509.NewCertPool()
	if e != nil || err != nil || !ip.IsPrivate() || ip.Zone() != "" || pe != nil || p == 0 ||
		origin != "https://"+netip.AddrPortFrom(ip, uint16(p)).String() || !roots.AppendCertsFromPEM(ca) {
		return nil, Invalid
	}
	tr := &http.Transport{
		DialContext:         (&net.Dialer{Timeout: 3 * time.Second}).DialContext,
		TLSClientConfig:     &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout: 3 * time.Second, DisableCompression: true, DisableKeepAlives: true,
		MaxConnsPerHost: 1, MaxResponseHeaderBytes: 8192,
	}
	return &http.Client{Transport: tr, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, nil
}
func (c *Client) post(ctx context.Context, path, secret string, m fields) (fields, error) {
	m["terminal_id"] = c.id
	m["protocol"] = 1
	b, e := json.Marshal(m)
	if e != nil || len(b) > 8192 {
		return nil, Invalid
	}
	r, e := http.NewRequestWithContext(ctx, "POST", c.origin+"/v1/terminals/"+path, bytes.NewReader(b))
	if e != nil {
		return nil, Invalid
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+secret)
	resp, e := c.http.Do(r)
	if e != nil {
		var cert *tls.CertificateVerificationError
		if errors.As(e, &cert) {
			return nil, Invalid
		}
		return nil, Offline
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 401, 403:
		return nil, Revoked
	case 409:
		return nil, Incompatible
	case 429, 500, 502, 503, 504:
		if seconds, err := strconv.ParseUint(resp.Header.Get("Retry-After"), 10, 32); err == nil {
			c.retryAfter = time.Duration(min(seconds, 300)) * time.Second
		}
		return nil, Offline
	case 200:
	default:
		return nil, Invalid
	}
	if len(resp.Header.Values("Content-Type")) != 1 || resp.Header.Get("Content-Type") != "application/json" {
		return nil, Invalid
	}
	data, e := io.ReadAll(io.LimitReader(resp.Body, 8193))
	if e != nil {
		return nil, Offline
	}
	return decode(data)
}
