package terminal

import (
	"context"
	"strings"
	"testing"
)

func TestVoiceWire(t *testing.T) {
	const stream = "{\"timer\":10}\n{\"audio\":\"AQA=\"}\n{\"audio\":\"AgA=\"}\n{\"done\":true,\"follow\":6}\n"
	var total, seconds int
	play := func(p []byte) error { total = total*10 + int(p[0]); return nil }
	act := func(a VoiceAction) error { seconds += a.Timer; return nil }
	if follow, e := consumeSpeech(strings.NewReader(stream), play, act); e != nil || follow != 6 || total != 12 || seconds != 10 {
		t.Fatal(follow, e, total, seconds)
	}
	if _, e := consumeSpeech(strings.NewReader(stream), func([]byte) error { return context.Canceled }, act); e != context.Canceled {
		t.Fatal(e)
	}
	for _, bad := range []string{"", "{\"audio\":\"AQ==\"}", "{\"error\":true}", "{\"done\":true,\"follow\":999}", "{\"timer\":20}\n" + stream} {
		if _, err := consumeSpeech(strings.NewReader(bad), play, act); err == nil {
			t.Fatal("accepted invalid stream")
		}
	}
}
