//go:build linux && tsv01_pilot && payload && eve_native && !eve_glass_primary

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/jpeg"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/libcountertop/pkg/audio/mix"
	"github.com/ygelfand/libcountertop/pkg/audio/resample"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

func TestSpeechStart(t *testing.T) {
	for _, rate := range []int{16000, 24000} {
		var got []byte
		play := func(raw []byte, r int) error {
			if rate != r {
				t.Fatal("rate")
			}
			if len(got) == 0 && speechFrames(len(raw)/2, r, true) != len(raw)/2 {
				t.Fatal("split startup")
			}
			got = append(got, raw...)
			return nil
		}
		var b speechStart
		first := bytes.Repeat([]byte{7}, rate*80*2/1000)
		second := bytes.Repeat([]byte{9}, len(first))
		b.push(first, rate, play)
		if len(got) > 0 {
			t.Fatal("premature playback")
		}
		b.push(second, rate, play)
		if !bytes.Equal(got, append(first, second...)) {
			t.Fatal("startup continuity")
		}
		b.push(first[:20], rate, play)
		if len(got) != 2*len(first)+20 {
			t.Fatal("rebuffer")
		}
		got = nil
		b = speechStart{}
		b.push(first, rate, play)
		b.flush(play)
		b.flush(play)
		if !bytes.Equal(got, first) {
			t.Fatal("short turn")
		}
	}
}

func TestCameraControls(t *testing.T) {
	var jpegData bytes.Buffer
	jpeg.Encode(&jpegData, image.NewRGBA(image.Rect(0, 0, 96, 54)), nil)
	now := time.Now()
	wire, _ := json.Marshal(snapshot{Image: jpegData.Bytes(), Source: "event", At: now.Unix() - 61})
	snap, err := decodeSnapshot(wire)
	if err != nil {
		t.Fatal(err)
	}
	n := projection()
	p := new(page)
	row := cameraRow{ID: "fixture", Name: "Camera", Area: "Den", Event: true, Directions: [4]string{"left", "right", "up", "down"}, Presets: [8]string{"Door", "Sofa"}}
	n.home.view = observation{Status: "Connected", Cameras: []cameraRow{row}}
	m := &p.model
	n.refresh(p, now)
	m.Apply("Apps")
	m.Apply("cameras")
	m.Apply("camera/1")
	m.Phase = "Speaking"
	m.Apply("watch")
	src := n.home.video
	if m.Viewer.State != "Opening" {
		t.Fatal(m.Viewer.State)
	}
	m.Phase = "Follow-up listening"
	_, src.cancel = context.WithCancel(context.Background())
	src.token, src.frame, src.until, src.captured, src.source = 1, snap.img, now.Add(time.Minute), snap.At, snap.Source
	src.refresh = make(chan string, 1)
	m.Viewer.Token, m.Viewer.State = 1, "Loading"
	n.refresh(p, now)
	if !strings.Contains(m.Viewer.Freshness, "cached") {
		t.Fatal(m.Viewer)
	}
	for _, portrait := range []bool{false, true} {
		m.Portrait = portrait
		row.Motion = "on"
		if !src.matches([]cameraRow{row}) {
			t.Fatal("sensor change invalidated viewer")
		}
		m.Phase = "Follow-up listening"
		m.UpdateVideo(src, true, true)
		if m.Viewer.State != "Viewing" || m.Viewer.List[0].Motion != "on" {
			t.Fatal(m.Viewer.State)
		}
		v := glass.PilotDraw(*m, now, nil, new(atomic.Bool), nil)
		if v.Tap(v.Rect.Dx()-240, 55) != "stop-voice" || m.Apply("stop-voice") != "Stop" {
			t.Fatal("voice interruption")
		}
		x, y, r := 910, 195, 863
		if portrait {
			x, y, r = 64, 1020, 764
		}
		if v.Tap(x, y) != "left" || m.Apply("left") != "left" || v.Tap(r-85, 175) != "refresh-camera" {
			t.Fatal(portrait, v.Tap(x, y), v.Tap(r-85, 175))
		}
		if v.Tap(r-240, 175) != "last-event" {
			t.Fatal("missing event")
		}
		n.apply(p, "last-event")
		select {
		case event := <-src.refresh:
			if event != "last-event" {
				t.Fatal("wrong event action")
			}
		default:
			t.Fatal("no event request")
		}
		y += 144
		if portrait {
			y -= 72
		}
		if v.Tap(x, y) != "next-preset" {
			t.Fatal(v.Tap(x, y))
		}
		m.Apply("next-preset")
		if m.Apply("preset") != "preset" {
			t.Fatal("preset")
		}
		n.apply(p, "refresh-camera")
		select {
		case <-src.refresh:
		default:
			t.Fatal("refresh")
		}
		m.Apply("Full")
		if !m.Viewer.Full || glass.PilotDraw(*m, now, nil, new(atomic.Bool), nil).Tap(65, 50) != "Back" {
			t.Fatal("full")
		}
		m.Apply("Back")
	}
	m.UpdateVideo(newSnapshots(nil, nil), true, true)
	if src.frame != nil || m.Viewer.Token != 0 || m.Apply("left") != "" {
		t.Fatal("revocation")
	}
}

func TestSpeechStartMixer(t *testing.T) {
	var bus mix.Bus
	up := resample.NewRational(24000, 48000, 1)
	up.Headroom(.9)
	mono := make([]int16, speechFrames(3840, 24000, true))
	var stereo []int16
	for _, sample := range up.Run(mono) {
		stereo = append(stereo, sample, sample)
	}
	bus.Push(schema.StreamVoice, stereo)
	if bus.StreamLen(schema.StreamVoice)/2 != 7680 {
		t.Fatal("startup frames")
	}
	for i := range 8 {
		_, n, _ := bus.Parts(uint64(i*960), 1920)
		if n != 1920 {
			t.Fatal("partial period", i, n)
		}
	}
}

func TestCameraStartupLabelFollowsDecodedFrames(t *testing.T) {
	now := time.Now()
	s := &snapshots{stream: "Connecting", frame: image.NewRGBA(image.Rect(0, 0, 16, 9))}
	if label := s.status(now); label != "Connecting to live..." {
		t.Fatal(label)
	}
	s.stream = "Live"
	if label := s.status(now); label != "Live / muted" {
		t.Fatal(label)
	}
	s.preview = now.Add(time.Second)
	if label := s.status(now); label != "Snapshot / age unknown" {
		t.Fatal(label)
	}
	s.stream = "Live unavailable"
	if label := s.status(now); label != "Live unavailable / Snapshot / age unknown" {
		t.Fatal(label)
	}
}
