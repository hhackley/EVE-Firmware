//go:build !eve_synthetic

package call

import "github.com/ygelfand/libcountertop/pkg/media/call"

type callSound = device

func callStage(s call.Stage) call.Stage { return s }
