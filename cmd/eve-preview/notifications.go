package main

import (
	"github.com/ygelfand/LANovo/internal/announcement"
	"github.com/ygelfand/LANovo/internal/glass"
	"time"
)

func notificationPreview() {
	now := time.Date(2026, 12, 9, 18, 20, 0, 0, time.FixedZone("Fixture", -6*3600))
	for _, prefix := range []string{"landscape-", "portrait-"} {
		d := glass.Daily{Connected: true, ClockValid: true, Hours24: prefix == "portrait-"}
		m := glass.Model{Portrait: d.Hours24, Reduced: true, Page: "Notifications"}
		var v glass.View
		show := func(name string) { save(prefix+name, v.Draw(m, now).RGBA) }
		var b glass.Bulletin
		b.Health = "Current"
		m.ObserveDay(&d, now)
		m.ObserveBulletins(b, now)
		show("empty")
		private := d
		private.MessageID = "private"
		private.MessageTitle = "PRIVATE FIXTURE"
		private.MessageBody = "HIDDEN CONTENT"
		private.MessageUrgent = true
		m.ObserveDay(&private, now)
		show("restricted")
		off := d
		off.Connected = false
		b.Health = "Feed unavailable"
		m.ObserveDay(&off, now)
		m.ObserveBulletins(b, now)
		show("offline")
		d.TimerRinging = true
		d.TimerKey = "1"
		d.TimerName = "HIDDEN NAME"
		m.ObserveDay(&d, now.Add(-25*time.Hour))
		d.TimerRinging = false
		d.SyntheticMessage = true
		d.MessageID = "test"
		d.MessageTitle = "Display updated"
		d.MessageBody = "The new layout is ready."
		m.ObserveDay(&d, now.Add(-90*time.Minute))
		m.Apply("View/2.1")
		m.Apply("Back")
		b.Health = "Current"
		b.History[0] = announcement.Record{ID: "example", Title: "Wind Watch", State: "Alert", Priority: 2, Body: "Breezy conditions through sunset."}
		m.ObserveBulletins(b, now.Add(-45*time.Minute))
		m.Apply("Ack/3.1")
		d.Weather = glass.Conditions{WarningID: "fixture", Warning: "High Wind Warning", Headline: "Strong winds are expected this evening across the example region. Gusts may continue through midnight before easing in the early morning. This synthetic forecast illustrates how a long public weather notice wraps on the shared display. No live weather service is connected."}
		m.ObserveDay(&d, now.Add(-8*time.Minute))
		show("grouped")
		m.Apply("View/4.1")
		show("detail")
		m.Apply("Back")
		m.Apply("Unread")
		show("caught-up")
		m.Apply("Home")
		show("home")
	}
}
