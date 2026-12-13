//go:build eve_synthetic

package voice

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/ygelfand/libcountertop/pkg/fetch"
	"github.com/ygelfand/libcountertop/pkg/media/pcm"
)

type memoryWAV struct{ body io.ReadCloser }

func (w memoryWAV) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"audio/wav"}}, Body: w.body}, nil
}

// Deliver an entire valid WAV and withhold EOF. The pinned whole-file
// decoder must still wait. No network, HTTP server or device is involved.
func TestDownloadBoundary(t *testing.T) {
	var wav bytes.Buffer
	wav.WriteString("RIFF")
	binary.Write(&wav, binary.LittleEndian, uint32(36+38400))
	wav.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(16000), uint32(32000), uint16(2), uint16(16)} {
		binary.Write(&wav, binary.LittleEndian, v)
	}
	wav.WriteString("data")
	binary.Write(&wav, binary.LittleEndian, uint32(38400))
	wav.Write(make([]byte, 38400))
	for _, interrupt := range []bool{false, true} {
		r, w := io.Pipe()
		fetch.Through(func(*http.Request) http.RoundTripper { return memoryWAV{r} })
		defer fetch.Through(nil)
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		context.AfterFunc(ctx, func() { r.CloseWithError(ctx.Err()) })
		done := make(chan error, 1)
		go func() {
			samples, err := pcm.Fetch(ctx, "https://fixture.invalid/reply", 16000)
			if err == nil && len(samples) != 19200 {
				err = errors.New("wrong decoded length")
			}
			done <- err
		}()
		if _, err := w.Write(wav.Bytes()); err != nil {
			t.Fatal(err)
		}
		select {
		case <-done:
			t.Fatal("returned before EOF")
		default:
		}
		if interrupt {
			w.CloseWithError(io.ErrUnexpectedEOF)
		} else {
			w.Close()
		}
		select {
		case err := <-done:
			if interrupt && !errors.Is(err, io.ErrUnexpectedEOF) || !interrupt && err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal("decoder stalled")
		}
		cancel()
	}
}
