//go:build eve_synthetic

package settings

import (
	"testing"

	shareddrawer "github.com/ygelfand/libcountertop/pkg/display/drawer"
	native "github.com/ygelfand/libcountertop/pkg/display/settings"

	"github.com/ygelfand/LANovo/internal/feature/drawer"
)

func TestReceiverScope(t *testing.T) {
	var syncOn, castOn bool
	list := receiverFeatures(false, false, func(v bool) { syncOn = v }, func(v bool) { castOn = v })
	want := []string{"features.sendspin", "features.cast", "features.dial", "features.airplay"}
	if len(list) != len(want) {
		t.Fatal("unexpected receiver")
	}
	for i, f := range list {
		if f.Key != want[i] {
			t.Fatal("outside media scope")
		}
		if i < 2 {
			if f.Page != nil || f.Set == nil {
				t.Fatal(f.Key)
			}
			f.Set(true)
		} else if f.Page == nil || f.Set != nil {
			t.Fatal(f.Key)
		}
	}
	if !syncOn || !castOn {
		t.Fatal("native receiver delegates missing")
	}
	if got := appendStreaming([]native.Feature{{Key: "features.cast"}}); len(got) != 1 || got[0].Key != "features.cast" {
		t.Fatal("alternate native entry")
	}
	for _, key := range []string{"rtsp", "features.rtsp", "camera", "ONVIF", "stream", "features"} {
		if OpenEditor(key, 0) {
			t.Fatal("unauthorized editor")
		}
	}
}

// Native Settings registration does not need a Glass view or management client.
func TestNativeRecoveryEntryRegistered(t *testing.T) {
	Get()
	for _, entry := range drawer.Get().Entries() {
		if entry.Order == shareddrawer.OrderSettings && entry.Open != nil && entry.Label() != "" {
			return
		}
	}
	t.Fatal("original Settings drawer entry is unavailable")
}
