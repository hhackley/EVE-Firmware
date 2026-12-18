//go:build linux && eve_household && eve_connectivity

// Penghu's existing init slot runs only LANovo networking and Core management.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/ygelfand/LANovo/internal/android/prop"
	"github.com/ygelfand/LANovo/internal/board"
	"github.com/ygelfand/LANovo/internal/component"
	"github.com/ygelfand/LANovo/internal/config"
	"github.com/ygelfand/LANovo/internal/layout"
	"github.com/ygelfand/LANovo/internal/terminal"
	"github.com/ygelfand/libcountertop/pkg/runtime/service"
)

const dir = "/data/misc/eve"
const firmware = "0.0.13"

func main() {
	slog.SetDefault(slog.New(slog.DiscardHandler))
	if len(os.Args) == 2 {
		switch os.Args[1] {
		case "probe":
			c, err := terminal.OpenHousehold(dir, firmware)
			if err == nil && c.Probe(context.Background()) {
				fmt.Println("Verified HTTPS, unauthenticated config refused")
				return
			}
		case "run":
			ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
			defer stop()
			if run(ctx) == nil {
				return
			}
		}
	}
	fmt.Fprintln(os.Stderr, "Connectivity operation failed")
	os.Exit(1)
}

func lockRuntime(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

var platformAvailable atomic.Bool
var startPanel func(context.Context)

func run(ctx context.Context) error {
	f, err := lockRuntime(dir + "/connect.lock")
	if err != nil {
		return err
	}
	defer f.Close()
	if startPanel != nil {
		go startPanel(ctx)
	}
	// Penghu init owns module loading and the supplicant. Let its boot actions
	// finish before LANovo starts so the driver load fallback isn't needed.
	record("waiting for Penghu networking")
	for !platformReady() {
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(2 * time.Second):
		}
	}
	config.Use(dir + "/network.json")
	if err := config.LoadError(); err != nil {
		record("network state invalid")
		return err
	}
	config.Started(config.Device{Name: "eve-terminal", Model: board.Current().Model})
	registry := component.Default()
	registry.Restore(config.Get())
	platformAvailable.Store(true)
	group := registry.Group()
	go observe(ctx, group)
	return group.Run(ctx)
}

type boardFiles struct{}

func (boardFiles) ReadFile(path string) ([]byte, error) { return os.ReadFile(path) }

func platformReady() bool {
	for _, path := range []string{"/sys/class/net/" + layout.WifiIface, layout.WifiConf, filepath.Join(layout.WifiSockets, layout.WifiIface), "/dev/socket/netd"} {
		if _, err := os.Stat(path); err != nil {
			return false
		}
	}
	// Detection can precede input enumeration. Do not cache a fallback board.
	b, err := board.Resolve(prop.Local, boardFiles{})
	if err != nil || b.Name != "penghu" {
		return false
	}
	board.Set(b)
	return true
}

// Only publish coarse state changes. Never persist log messages, service
// errors, network names, addresses or terminal configuration.
func record(state string) {
	tmp := dir + "/.connectivity-new"
	if os.WriteFile(tmp, []byte(fmt.Sprintf("pid=%d %s\n", os.Getpid(), state)), 0600) == nil {
		_ = os.Rename(tmp, dir+"/connectivity.status")
	}
}
func summary(status []service.Status, stage string) string {
	var b strings.Builder
	for _, s := range status {
		fmt.Fprintf(&b, "%s=%s ", s.Name, s.State)
	}
	return b.String() + "management=" + stage
}
func observe(ctx context.Context, group *service.Group) {
	last := ""
	for {
		state := summary(group.Status(), management.stage())
		if state != last {
			record(state)
			last = state
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}
