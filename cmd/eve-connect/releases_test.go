//go:build linux && eve_household && eve_connectivity && eve_native

package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ygelfand/LANovo/internal/kitchen"
)

func TestReleaseFailover(t *testing.T) {
	root := t.TempDir()
	store := appStore{root, root}
	put := func(script string) string {
		id := fmt.Sprintf("%x", sha256.Sum256([]byte(script)))
		if stage(root, id, strings.NewReader(script)) != nil || !store.installed(id) {
			t.Fatal("staging")
		}
		return id
	}
	base := put("#!/bin/sh\nread state\necho ready\nread more\n")
	bad := put("#!/bin/sh\nexit 1\n")
	if stage(root, base, strings.NewReader("corrupt")) == nil || !store.installed(base) || valid("../release") {
		t.Fatal("integrity")
	}
	if os.WriteFile(root+"/baseline", []byte(base), 0600) != nil || kitchen.Save(root+"/release.json", slots{Active: bad, Previous: base}) != nil {
		t.Fatal("setup")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 9*time.Second)
	done := make(chan struct{})
	go func() { store.supervise(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	for ctx.Err() == nil {
		var status struct{ Build, State string }
		if kitchen.Read(root+"/panel.status", &status) && status.State == "running" && status.Build == base {
			var saved slots
			if !kitchen.Read(root+"/release.json", &saved) || saved.Rejected != bad || saved.Active != base {
				t.Fatal("selection")
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("failed application did not return to baseline")
}
