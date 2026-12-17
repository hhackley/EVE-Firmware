//go:build eve_synthetic || eve_household

// Local operator utility. Keep separate from distribution payloads.
package main

import (
	"context"
	"io"
	"os"
	"strings"

	"github.com/ygelfand/LANovo/internal/terminal"
)

func main() {
	if !operate() {
		os.Stderr.WriteString("Local operation failed. Check provisioning and rotate after uncertain enrollment.\n")
		os.Exit(1)
	}
}
func operate() bool {
	if len(os.Args) != 2 {
		return false
	}
	var c *terminal.Client
	var e error
	if os.Args[1] == "enroll-household" || os.Args[1] == "reset-household" {
		c, e = terminal.OpenHousehold("/data/misc/eve", "0.0.0")
	} else {
		c, e = terminal.OpenLab("/data/misc/eve-lab", "0.0.0")
	}
	if e != nil {
		return false
	}
	switch os.Args[1] {
	case "reset-local", "reset-household":
		return c.Reset() == nil
	case "enroll", "enroll-household":
		f, e := os.Stdin.Stat()
		if e != nil || f.Mode()&os.ModeNamedPipe == 0 {
			return false
		}
		b, e := io.ReadAll(io.LimitReader(os.Stdin, 48))
		return e == nil && c.Enroll(context.Background(), strings.TrimSuffix(string(b), "\n")) == nil
	}
	return false
}
