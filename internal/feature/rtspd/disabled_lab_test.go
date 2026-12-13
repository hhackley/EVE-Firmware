//go:build eve_synthetic

package rtspd

import (
	"go/build"
	"go/parser"
	"go/token"
	"sync"
	"testing"

	"github.com/ygelfand/LANovo/internal/component"
	"github.com/ygelfand/LANovo/internal/config"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

// Check the selected source independently of runtime board eligibility. A
// listener, constructor, init or even an imported side effect fails the test.
func TestStreamingBuildIsolation(t *testing.T) {
	for _, tags := range [][]string{{"eve_synthetic"}, {"eve_synthetic", "eve_glass_primary"}} {
		ctx := build.Default
		ctx.BuildTags = tags
		pkg, err := ctx.ImportDir(".", 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range pkg.GoFiles {
			f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
			if err != nil || len(f.Decls) != 0 {
				t.Fatal("EVE streaming package must remain inert", file)
			}
		}
	}
	native, err := build.Default.ImportDir(".", 0)
	if err != nil || len(native.GoFiles) != 1 || native.GoFiles[0] != "rtspd.go" {
		t.Fatal("native owner missing")
	}
}

// This test binary imports the isolated lab package, not component/all.
// Restores exercise the native registry with no hardware or service creation.
func TestStreamingRestoreIsolation(t *testing.T) {
	registry := component.Default()
	check := func() {
		if len(registry.All()) != 0 || len(component.Settings.All()) != 0 {
			t.Fatal("unexpected streaming registration")
		}
	}
	check()
	var wg sync.WaitGroup
	for _, at := range []schema.RTSP{{}, {Enabled: true}, {Enabled: true, Username: "test"}, {Enabled: true, Password: "mock"}, {Enabled: true, Username: "test", Password: " \n"}, {Enabled: true, Username: "test", Password: "mock-a"}, {Enabled: true, Username: "test", Password: "mock-b"}, {Enabled: false}} {
		c := config.Defaults()
		c.RTSP = at
		registry.Restore(c)
		wg.Add(1)
		go func() { defer wg.Done(); registry.Restore(c) }()
	}
	wg.Wait()
	check()
}
