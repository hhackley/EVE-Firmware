//go:build tsv01_pilot && eve_native

package mic

import (
	"context"
	"io"
)

// Capture a private, half-duplex tap. Avoid the shared recognition history
// and device-wide hooks. Recheck permission around every ALSA period.
func Kitchen(ctx context.Context, allowed func() bool, consume func([]int16) bool) error {
	if ctx.Err() != nil || !allowed() {
		return context.Canceled
	}
	m := Get()
	if err := m.Start(ctx); err != nil {
		return err
	}
	defer m.Close()
	capture := m.capture
	bits := m.hw().bits()
	buf := make([]byte, period*Channels*bits/8)
	var down Downsampler
	for ctx.Err() == nil && allowed() {
		n, err := capture.Read(buf)
		if err != nil {
			return err
		}
		if n != len(buf) {
			return io.ErrUnexpectedEOF
		}
		if ctx.Err() != nil || !allowed() {
			return context.Canceled
		}
		if !consume(down.Channel16k(samplesOf(buf, bits), 0)) {
			return nil
		}
	}
	return context.Canceled
}
