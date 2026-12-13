//go:build eve_synthetic

package voice

import (
	"github.com/ygelfand/LANovo/internal/interaction"
	esphome "github.com/ygelfand/go-esphome-device"
	"testing"
)

func TestIntercomAdmissionAndNestedCleanup(t *testing.T) {
	life = interaction.New()
	defer func() { life = interaction.New() }()
	id, _ := life.Begin(interaction.Manual, true, true)
	stop := reserveIntercom(func() { life.Apply(id, interaction.Stop) })
	defer stop()
	end := reserveIntercom(func() {})
	defer end()
	stop()
	stop()
	if !IntercomHeld() || State().Active() {
		t.Fatal("lost fence or live assistant")
	}
	for _, src := range []interaction.Source{interaction.Manual, interaction.Wake} {
		if new(Voice).activate(0, src) != 0 {
			t.Fatal("started during call")
		}
	}
	var announced bool
	w := &esphome.VoiceSatellite{OnAnnounce: func(esphome.Announce) { announced = true }}
	bindWire(w)
	w.OnAnnounce(esphome.Announce{})
	if announced {
		t.Fatal("announcement mixed into intercom")
	}
	end()
	if IntercomHeld() {
		t.Fatal("did not release")
	}
}
