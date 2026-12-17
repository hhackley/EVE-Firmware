//go:build linux && eve_household && eve_connectivity

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ygelfand/LANovo/internal/component"
	"github.com/ygelfand/LANovo/internal/feature/clock"
	"github.com/ygelfand/LANovo/internal/feature/dhcp"
	"github.com/ygelfand/LANovo/internal/hardware/wifi"
	"github.com/ygelfand/LANovo/internal/terminal"
	"github.com/ygelfand/libcountertop/pkg/runtime/service"
)

func TestNativeGroup(t *testing.T) {
	r := component.Default()
	all := r.All()
	if len(all) != 4 || all[0] != wifi.Get() || all[1] != dhcp.Get() || all[2] != clock.Get() || all[3] != management {
		t.Fatalf("unexpected registrations %T %v", all, all)
	}
	var names []string
	for _, s := range r.Group().Status() {
		names = append(names, s.Name)
	}
	if !slices.Equal(names, []string{"wifi", "dhcp", "clock", "eve"}) {
		t.Fatalf("startup order %v", names)
	}
}
func TestWaitingForEnrollment(t *testing.T) {
	dir := t.TempDir()
	linked, timed := false, false
	calls := 0
	m := manager{path: dir, connected: func() bool { return linked }, validTime: func() bool { return timed }, open: func(d, v string) (*terminal.Client, error) {
		calls++
		if d != dir || v != firmware {
			t.Error("unexpected provisioning")
		}
		return nil, terminal.Invalid
	}}
	assertWaiting := func(want string) {
		t.Helper()
		if got := m.stage(); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if m.Run(ctx) != nil || calls != 0 {
			t.Fatal("opened client before enrollment")
		}
	}
	assertWaiting("waiting-dhcp")
	linked = true
	assertWaiting("waiting-clock")
	timed = true
	assertWaiting("unenrolled")
	path := filepath.Join(dir, "authority")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	assertWaiting("pending")
	if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	linked = false
	assertWaiting("waiting-dhcp")
	linked = true
	if m.Run(t.Context()) != terminal.Invalid || calls != 1 {
		t.Fatal("expected a single open attempt")
	}
}
func TestRuntimeOwnership(t *testing.T) {
	p := filepath.Join(t.TempDir(), "lock")
	first, err := lockRuntime(p)
	if err != nil {
		t.Fatal(err)
	}
	if other, err := lockRuntime(p); err == nil {
		other.Close()
		t.Fatal("duplicate runtime")
	}
	first.Close()
	next, err := lockRuntime(p)
	if err != nil {
		t.Fatal(err)
	}
	next.Close()
}
func TestRedactedSummary(t *testing.T) {
	status := []service.Status{{Name: "wifi", State: service.StateRetrying, Err: errors.New("private network details")}}
	if summary(status, "waiting-dhcp") != "wifi=retrying management=waiting-dhcp" {
		t.Fatal("unexpected status")
	}
}
