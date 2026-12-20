//go:build linux && tsv01_pilot && payload && eve_native && !eve_glass_primary

package main

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/ygelfand/LANovo/internal/glass"
	"github.com/ygelfand/LANovo/internal/house"
	"github.com/ygelfand/LANovo/internal/kitchen"
	"github.com/ygelfand/LANovo/internal/terminal"
)

type cameraRow struct {
	ID, Name, Area       string
	Directions           [4]string
	Presets              [8]string
	Motion, Person       string
	Capture, Event, Live bool
	Revision             uint64
	Offline              bool
}
type observation struct {
	Version, Status, Notice string
	Weather                 glass.Conditions
	Devices                 []house.Device
	Robots                  []house.LitterObservation
	Pets                    []house.Pet
	Cameras                 []cameraRow
	Content                 []glass.AppContent
}

type household struct {
	ctx          context.Context
	updates      chan observation
	refresh      chan struct{}
	result       chan house.Result
	submitted    house.Request
	cameraToken  uint64
	cameraSource *snapshots
	deadline     time.Time
	view         observation
	seenContent  map[string]int64
	video        *snapshots
}

func (h *household) start(ctx context.Context, n *nativePanel) {
	h.ctx = ctx
	h.updates = make(chan observation, 1)
	h.refresh = make(chan struct{}, 1)
	go func() {
		since := ""
		for ctx.Err() == nil {
			var next observation
			s := n.state.Load()
			if s != nil && s.Core == terminal.Connected {
				if c, err := terminal.OpenHousehold(kitchen.Root, "0.0.13"); err == nil {
					b, err := c.House(ctx, "observe", "", since, 0, 0)
					if err != nil || json.Unmarshal(b, &next) != nil {
						next = observation{}
					}
				}
			}
			if next.Version == "" {
				next = observation{Status: "Disconnected"}
			}
			if next.Status != "" {
				select {
				case h.updates <- next:
				case <-ctx.Done():
					return
				}
				since = next.Version
			}
			delay := time.Second
			if since == "" {
				delay = 8 * time.Second
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
			case <-h.refresh:
				since = ""
			}
		}
	}()
}

func (h *household) send(q house.Request, action string) {
	h.submitted = q
	result := make(chan house.Result, 1)
	h.result = result
	go func() {
		c, err := terminal.OpenHousehold(kitchen.Root, "0.0.13")
		if err == nil {
			var b []byte
			b, err = c.House(h.ctx, action, q.ID, "", q.Revision, q.Value)
			var reply struct{ Accepted bool }
			if err == nil && json.Unmarshal(b, &reply) == nil && reply.Accepted {
				result <- house.Accepted
				return
			}
		}
		if err == terminal.Offline {
			result <- house.Unknown
		} else {
			result <- house.Failed
		}
	}()
}

func (h *household) Authorize(q house.Request) bool { return h.result == nil && h.ctx != nil }
func (h *household) Submit(q house.Request) house.Result {
	action := map[house.Operation]string{house.Power: "power", house.Brightness: "brightness", house.Target: "target", house.HVAC: "mode"}[q.Op]
	if action == "" {
		return house.Denied
	}
	h.send(q, action)
	return house.Pending
}

func (h *household) update(m *glass.Model, now time.Time, connected, awake bool) {
	changed := m.House.Catalog == nil || h.video == nil
	select {
	case next := <-h.updates:
		if m.Tools.Hint == "Refreshing..." {
			m.Tools.Hint = "Showing latest Core weather"
			if next.Status != "Connected" {
				m.Tools.Hint = "Weather unavailable"
			}
		}
		changed = true
		h.view = next
	default:
	}
	if !connected && h.view.Status != "Disconnected" || h.view.Status == "" {
		changed = true
		select {
		case h.refresh <- struct{}{}:
		default:
		}
		h.view = observation{Status: "Disconnected"}
	}
	v := h.view
	if changed {
		if !connected || v.Version == "" {
			m.HouseApps.Inbox = nil
		} else {
			if m.HouseApps.Inbox == nil || !slices.EqualFunc(*m.HouseApps.Inbox, v.Content, sameInboxEntry) {
				content := v.Content
				m.HouseApps.Inbox = &content
			}
			if h.seenContent == nil {
				h.seenContent = make(map[string]int64)
			}
			for id, at := range h.seenContent {
				if now.Unix()-at > 7*86400 {
					delete(h.seenContent, id)
				}
			}
			for i := len(v.Content) - 1; i >= 0; i-- {
				item := v.Content[i]
				if (item.Status == "Announcement" || item.Status == "Device notification") && h.seenContent[item.ID] == 0 && now.Unix()-item.At <= 7*86400 {
					if len(h.seenContent) >= 96 {
						oldest := ""
						for id, at := range h.seenContent {
							if oldest == "" || at < h.seenContent[oldest] {
								oldest = id
							}
						}
						delete(h.seenContent, oldest)
					}
					h.seenContent[item.ID] = item.At
					m.ObserveAppNotice(time.Unix(item.At, 0).In(now.Location()), item)
				}
			}
		}
		catalog := &house.Catalog{Title: "Household", Status: v.Status, Epoch: 1}
		if len(v.Pets) > 0 {
			catalog.Pets = &house.PetList{Rows: v.Pets}
		}
		catalog.Count = copy(catalog.Devices[:], v.Devices)
		catalog.RobotCount = copy(catalog.Robots[:], v.Robots)
		if m.House.Catalog == nil || *catalog != *m.House.Catalog {
			m.ObserveHouse(catalog, false)
			m.ObserveMaintenance(now)
		}
		if h.video == nil || !h.video.matches(v.Cameras) {
			h.video = newSnapshots(h.ctx, v.Cameras)
		}
	}
	m.Viewer.Blocked = false
	m.Viewer.Disconnected = v.Status == "Disconnected"
	if previous, ok := m.Viewer.Source.(*snapshots); ok && previous != h.video && awake && m.Viewer.Selected != 0 {
		selected := int(m.Viewer.Selected)
		full := m.Viewer.Full
		watching := m.Viewer.Token != 0 || m.Viewer.State == "Opening"
		state := m.Viewer.State
		m.StopVideo()
		m.Viewer.Source = h.video
		m.Viewer.Selected, m.Viewer.Preset = 0, 0
		m.Viewer.Feedback = ""
		if selected > 0 && selected <= len(previous.rows) {
			for i, row := range h.video.rows[:min(len(h.video.rows), len(h.video.list))] {
				id := uint16(i + 1)
				if row.ID == previous.rows[selected-1].ID {
					m.Viewer.Selected, m.Viewer.State = id, state
					if watching {
						m.Viewer.State = "Interrupted"
						if h.video.list.Get(id).CanView() {
							m.Viewer.State, m.Viewer.Full = "Opening", full
						}
					}
					break
				}
			}
		}
	}
	oldFrame := m.Viewer.Frame
	m.UpdateVideo(h.video, awake, m.Viewer.State != "Viewing" || h.video.expired())
	if m.Viewer.Token != 0 {
		h.video.position(m.Viewer.Token, m.CameraViewport(m.LayeredCamera(now)))
	}
	if m.Viewer.Feedback == "Refreshing..." {
		switch {
		case m.Viewer.State == "Stream failed":
			m.Viewer.Feedback = "Refresh failed. Start viewing to retry."
		case m.Viewer.State == "Viewing" && oldFrame != m.Viewer.Frame:
			m.Viewer.Feedback = ""
		}
	}
	if m.Viewer.State == "Viewing" {
		m.Viewer.Freshness = h.video.status(now)
	} else if m.Viewer.State == "Loading" {
		h.video.mu.Lock()
		m.Viewer.Freshness = h.video.stream
		if h.video.failed && h.video.stream == "Live unavailable" {
			m.Viewer.Freshness = "Unavailable / retrying"
		}
		h.video.mu.Unlock()
	}
	select {
	case result := <-h.result:
		h.result = nil
		if h.cameraSource != nil {
			if h.cameraSource == h.video && m.Viewer.Token == h.cameraToken {
				m.Viewer.Feedback = "No confirmation from HA"
				switch result {
				case house.Accepted:
					m.Viewer.Feedback = "HA accepted request"
					h.video.request(h.cameraToken, "frame")
				case house.Failed:
					m.Viewer.Feedback = "HA camera request failed"
				}
			}
			h.cameraSource = nil
		} else if h.submitted == m.House.Request && m.House.Result == house.Pending {
			m.House.Result = result
			h.deadline = now.Add(10 * time.Second)
		} else if h.submitted.ID == m.House.CycleID {
			m.House.Message = string(result)
			if result == house.Accepted {
				m.House.Message = "Awaiting HA"
				h.deadline = now.Add(20 * time.Second)
			}
		}
	default:
	}
	if m.House.Message == "Awaiting HA" {
		m.CheckRobot(!now.Before(h.deadline))
	}
	if m.House.Result == house.Accepted {
		// Advance normally uses simulation ticks. Here only elapsed wall time
		// expires a command, and only a newer HA revision can confirm it.
		m.House.Wait = 0
		if !now.Before(h.deadline) {
			m.House.Wait = 4
		}
		m.Advance(h)
	}
}

func sameInboxEntry(a, b glass.AppContent) bool {
	return a.ID == b.ID && a.At == b.At && a.Saved == b.Saved &&
		a.Name == b.Name && a.Status == b.Status && a.Description == b.Description
}
