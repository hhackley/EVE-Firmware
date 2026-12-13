//go:build eve_synthetic

package settings

import "github.com/ygelfand/LANovo/internal/feature/shell"

func OpenCalls() { shell.Get().Push(callPages().Calls()) }

func OpenTrust() { shell.Get().Push(basicPages().System()) }
