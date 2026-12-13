//go:build !eve_synthetic

package broadcast

type broadcastSound = device

func receiveBusy() bool { return busy() }
