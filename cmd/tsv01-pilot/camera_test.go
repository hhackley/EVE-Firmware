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
)

func TestSpeechStart(t *testing.T) {
	for _, rate := range []int{16000, 24000} {
		var got []byte
		play := func(raw []byte, r int) error {
			if rate != r {
				t.Fatal("rate")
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
	row := cameraRow{ID: "fixture", Name: "Camera", Area: "Den", Directions: [4]string{"left", "right", "up", "down"}, Presets: [8]string{"Door", "Sofa"}}
	n.home.view = observation{Status: "Connected", Cameras: []cameraRow{row}}
	m := &p.model
	n.refresh(p, now)
	m.Apply("Apps")
	m.Apply("cameras")
	m.Apply("camera/1")
	m.Apply("watch")
	src := n.home.video
	m.Phase = "Speaking"
	m.UpdateVideo(src, true, true)
	if m.Viewer.State != "Opening" {
		t.Fatal(m.Viewer.State)
	}
	m.Phase = ""
	_, src.cancel = context.WithCancel(context.Background())
	src.token, src.frame, src.until, src.captured, src.source = 1, snap.img, now.Add(time.Minute), snap.At, snap.Source
	src.refresh = make(chan struct{}, 1)
	m.Viewer.Token, m.Viewer.State = 1, "Loading"
	n.refresh(p, now)
	if !strings.Contains(m.Viewer.Freshness, "stale") {
		t.Fatal(m.Viewer)
	}
	for _, portrait := range []bool{false, true} {
		m.Portrait = portrait
		row.Motion = "on"
		if !src.matches([]cameraRow{row}) {
			t.Fatal("sensor change invalidated viewer")
		}
		m.UpdateVideo(src, true, true)
		if m.Viewer.State != "Viewing" || m.Viewer.List[0].Motion != "on" {
			t.Fatal(m.Viewer.State)
		}
		v := glass.PilotDraw(*m, now, nil, new(atomic.Bool), nil)
		x, y, r := 910, 195, 863
		if portrait {
			x, y, r = 64, 1020, 764
		}
		if v.Tap(x, y) != "left" || m.Apply("left") != "left" || v.Tap(r-85, 175) != "refresh-camera" {
			t.Fatal(portrait, v.Tap(x, y), v.Tap(r-85, 175))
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
