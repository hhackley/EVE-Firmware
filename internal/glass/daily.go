package glass

import (
	"fmt"
	"image"
	"strconv"
	"strings"
	"time"
)

// Daily is published as an immutable snapshot. Native services own all
// deadlines, weather caches, persistence and device configuration.
type Hour struct{ Time, Temperature, Condition, Chance string }
type Conditions struct {
	Animated, AlertsCurrent                                            bool
	Observed                                                           ForecastDay
	Station                                                            string
	Hours                                                              [24]Hour
	HourCount                                                          int
	State, Title, Temperature, Feels, Humidity, Wind, Entity, Forecast string
	WarningID, Warning, Headline, Instruction, Area                    string
	Severity, Effective, Expires                                       string
	Alerts                                                             bool
	Days                                                               [10]ForecastDay
	DayCount                                                           int
	Radar                                                              *image.NRGBA
	Credit, RadarStatus                                                string
}
type ForecastDay struct{ Date, Condition, High, Low string }
type Countdown struct {
	ID, Name       string
	Seconds, Total int
	Paused, Failed bool
}
type Wake struct {
	ID, Name, Volume, Sound string
	Hour, Minute, Snooze    int
	Days                    uint8
	Enabled                 bool
	Snoozed                 string
}
type Daily struct {
	Weather                        Conditions
	Zone, Face                     string
	ClockValid, Hours24, Connected bool
	Times                          [24]Countdown
	Count                          int
	Alarms                         [24]Wake
	AlarmCount                     int
	Upcoming, NextName, NextID     string
	Ring                           Wake
	AlarmRinging, TimerRinging     bool
	TimerName, TimerKey            string
	// Synthetic examples only. The native sampler never projects free-form messages.
	SyntheticMessage                     bool
	MessageID, MessageTitle, MessageBody string
	MessageUrgent                        bool
}
type Tools struct {
	WaitID, WaitAction string
	WaitUntil          time.Time
	ReturnPage         string
	ReturnNav          Navigation
	ReturnHome         bool
	Inbox              Demo
	NextID             uint32
	Duration           int
	TimerLabel         string
	TimerDraft         uint64
	Draft, Original    Wake
	Timer              Countdown
	Hint               string
	Pending            bool
	FromHome           bool
	SelectedNotice     string
}

func dailyPage(s string) bool {
	switch s {
	case "weather", "clock", "timers", "alarms", "Notifications":
		return true
	}
	return false
}

func (m *Model) ringing() bool  { return m.Day != nil && (m.Day.TimerRinging || m.Day.AlarmRinging) }
func (m *Model) alerting() bool { return m.ringing() && !m.Line.busy() }
func (m *Model) showDay(page string) {
	if page == "Notifications" && m.Page != "Notifications" {
		m.Tools.ReturnPage = m.Page
		m.Tools.ReturnNav = m.Nav
		m.Tools.ReturnHome = m.Tools.FromHome
	}
	m.Tools.FromHome = m.Page == ""
	m.Page = page
	m.Nav = Navigation{}
	m.Tools.Hint = ""
	m.Tools.SelectedNotice = ""
}
func (m *Model) ObserveDay(d *Daily, now time.Time) {
	if d != nil && m.Day != nil && d.Weather.WarningID != m.Day.Weather.WarningID && m.Nav.route() == "Warning" {
		m.Nav.Offset = 0
		m.Nav.Sheet = ""
	}
	if d != nil && !d.SyntheticMessage && (d.MessageID != "" || d.MessageTitle != "" || d.MessageBody != "" || d.MessageUrgent) {
		safe := *d
		safe.MessageID, safe.MessageTitle, safe.MessageBody, safe.MessageUrgent = "", "", "", false
		d = &safe
	}
	m.Day = d
	if d != nil {
		count := -1
		switch {
		case m.Page == "timers" && m.Nav.Depth == 0:
			count = d.Count
		case m.Page == "alarms" && m.Nav.Depth == 0:
			count = d.AlarmCount
		case m.Nav.route() == "Hourly":
			count = d.Weather.HourCount
		case m.Nav.route() == "Daily forecast":
			count = d.Weather.DayCount
		}
		if count >= 0 {
			m.Nav.Offset = min(m.Nav.Offset, max(0, (count-1)/4*4))
		}
	}
	if d == nil {
		m.Tools.Inbox = Demo{}
		m.Tools.SelectedNotice = ""
		return
	}
	m.reconcileTimer(now)
	if d.SyntheticMessage {
		m.syncEvent(now, "System", d.MessageID, d.MessageTitle, d.MessageBody, choose(d.MessageUrgent, urgent, banner))
	} else {
		m.dropSource("System", nil)
	}
	// A transport interruption does not resolve a household warning.
	if !m.Prefs.Native || d.Weather.State != "Disconnected" {
		m.syncEvent(now, "Weather", d.Weather.WarningID, d.Weather.Warning, d.Weather.Headline, urgent)
	}
	m.syncEvent(now, "Timers", choose(d.TimerRinging, "timer/"+d.TimerKey, ""), "Timer complete", "The countdown ended on this display.", urgent)
	m.syncEvent(now, "Alarms", choose(d.AlarmRinging, "alarm/"+d.Ring.ID, ""), "Alarm", "An alarm rang on this display.", urgent)
	if m.alerting() {
		m.Nav.Sheet = ""
	}
}
func (m Model) localTime(now time.Time) (string, string) {
	if now.IsZero() || !m.Day.ClockValid {
		return "--:--", "Waiting for clock"
	}
	return now.Format(choose(m.Day.Hours24, "15:04", "3:04 PM")), now.Format("Monday, January 2")
}
func (a Wake) Clock(h24 bool) string {
	return time.Date(2000, 1, 1, a.Hour, a.Minute, 0, 0, time.UTC).Format(choose(h24, "15:04", "3:04 PM"))
}

var weekday = []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}

func (a Wake) Repeat() string {
	if a.Days == 0 {
		return "Once"
	}
	if a.Days == 127 {
		return "Every day"
	}
	var names []string
	for i, n := range weekday {
		if a.Days&(1<<i) != 0 {
			names = append(names, n)
		}
	}
	return strings.Join(names, " ")
}
func duration(s int) string { return fmt.Sprintf("%02d:%02d:%02d", s/3600, s/60%60, s%60) }
func (m *Model) dailyAction(a string) string {
	d, t, n := m.Day, &m.Tools, &m.Nav
	if d == nil {
		return ""
	}
	if m.alerting() {
		switch a {
		case "Dismiss alarm", "Snooze", "Stop timers":
			return a
		}
		return ""
	}
	if n.Sheet != "" {
		sheet := n.Sheet
		n.Sheet = ""
		if a == "Confirm" && m.Prefs.Native && sheet == "Dismiss warning" && n.Selected == d.Weather.WarningID {
			for i := range t.Inbox.count {
				item := &t.Inbox.items[i]
				if item.source == "Weather" && item.nativeID == n.Selected {
					item.acknowledged = true
					item.viewed = true
				}
			}
			n.pop()
			return ""
		}
		if a == "Confirm" {
			return sheet
		}
		return ""
	}
	t.Hint = ""
	if m.Page == "timers" && n.route() == "New timer" && t.Pending && a != "Home" && a != "Back" && a != "Apps" {
		return ""
	}
	if m.Page == "Notifications" && n.Depth == 0 {
		switch a {
		case "All", "Unread", "Acknowledged":
			n.Selected = a
			n.Offset = 0
			return ""
		}
	}
	if m.Page == "Notifications" && m.Bulletins.Health != "" {
		switch a {
		case "Quiet hours", "Delivery", "History":
			n.push(a)
			return ""
		}
		if strings.HasPrefix(a, "policy/") {
			return a
		}
	}
	switch a {
	case "Back":
		if n.Depth > 0 {
			if m.Page == "timers" && n.route() == "Timer" && n.Selected == "clock" {
				m.Page = "clock"
				*n = Navigation{}
				break
			}
			n.pop()
		} else if m.Page == "Notifications" {
			m.Page = t.ReturnPage
			m.Nav = t.ReturnNav
			t.FromHome = t.ReturnHome
		} else {
			m.Page = choose(t.FromHome, "", "Apps")
			m.Nav = Navigation{}
		}
	case "Home", "Apps":
		m.Page = choose(a == "Home", "", a)
		m.Nav = Navigation{}
	case "Radar playback":
		n.Selected = choose(n.Selected == "paused", "", "paused")
	case "Retry radar":
		if n.route() == "Radar" {
			n.Selected = ""
			return a
		}
	case "Radar":
		n.Selected = ""
		n.push(a)
	case "Hourly", "Daily forecast", "Weather settings", "Warning", "Clock settings", "Repeat":
		n.push(a)
	case "show/clock", "show/timers", "show/alarms":
		if timePage(m.Page) && n.Depth == 0 {
			m.Page = strings.TrimPrefix(a, "show/")
			*n = Navigation{}
		}
	case "Timer label":
		t.TimerLabel = nextLabel(t.TimerLabel)
	case "Alarm label":
		t.Draft.Name = nextLabel(t.Draft.Name)
	case "New timer":
		t.TimerDraft++
		t.Timer = Countdown{}
		t.TimerLabel = ""
		t.Duration = 300
		n.push(a)
	case "New alarm":
		t.Original = Wake{}
		t.Draft = Wake{Hour: 7, Snooze: 9, Enabled: true, Volume: "gentle", Sound: "timer"}
		n.push(a)
	case "Hour +", "Hour -", "Minute +", "Minute -", "Second +", "Second -":
		step := choose(strings.HasSuffix(a, "+"), 1, -1)
		if m.Page == "timers" {
			unit := 1
			if strings.HasPrefix(a, "Hour") {
				unit = 3600
			} else if strings.HasPrefix(a, "Minute") {
				unit = 60
			}
			t.Duration = min(86399, max(0, t.Duration+step*unit))
		} else if strings.HasPrefix(a, "Hour") {
			t.Draft.Hour = (t.Draft.Hour + step + 24) % 24
		} else {
			t.Draft.Minute = (t.Draft.Minute + step + 60) % 60
		}
	case "Volume":
		t.Draft.Volume = map[string]string{"gentle": "static", "static": "silent", "silent": "gentle"}[t.Draft.Volume]
	case "Snooze length":
		t.Draft.Snooze = map[int]int{0: 5, 5: 9, 9: 10, 10: 15, 15: 0}[t.Draft.Snooze]
	case "Enabled":
		t.Draft.Enabled = !t.Draft.Enabled
	case "Cancel timer", "Delete alarm", "Dismiss warning":
		n.Sheet = a
		if a == "Dismiss warning" {
			n.Selected = d.Weather.WarningID
		}
	case "Start timer":
		if !t.Pending && t.Duration > 0 && t.Duration < 86400 && d.Connected {
			t.Pending = true
			return a
		}
	case "Pause", "Resume", "Toggle alarm", "Save alarm", "Time format", "Weather alerts", "Weather entity", "Forecast entity", "Weather display", "Saver weather", "Time zone", "Clock face", "Idle display", "Alert sounds", "Alarm options", "Timer options", "Radar options", "Refresh weather":
		return a
	case "More text":
		n.Offset++
	case "Prior text":
		n.Offset = max(0, n.Offset-1)
	case "Earlier":
		if m.Page == "Notifications" {
			n.Offset = m.notices().offset
		}
		n.Offset = max(0, n.Offset-4)
	case "More":
		if m.Page == "Notifications" {
			p := m.notices()
			if p.offset+4 >= p.total {
				return ""
			}
			n.Offset = p.offset
		}
		n.Offset += 4
	default:
		op, value, ok := strings.Cut(a, "/")
		if !ok {
			return ""
		}
		i, err := strconv.Atoi(value)
		if err == nil && i >= 0 {
			switch op {
			case "forecast":
				if i < d.Weather.DayCount {
					n.push("Day details")
					n.Selected = d.Weather.Days[i].Date
				}
			case "from":
				if i < d.Weather.HourCount {
					n.push("Hourly")
					n.Offset = i / 4 * 4
				}
			case "day":
				if i < 7 {
					t.Draft.Days ^= 1 << i
				}
			case "timer":
				if i < d.Count {
					if m.Page == "clock" {
						m.Page = "timers"
						n.Selected = "clock"
					}
					t.Timer = d.Times[i]
					n.push("Timer")
				}
			case "alarm", "enable":
				if i < d.AlarmCount {
					t.Draft = d.Alarms[i]
					t.Original = t.Draft
					if op == "enable" {
						return "Toggle alarm"
					}
					n.push("Edit alarm")
				}
			case "preset":
				if i > 0 && i < 86400 {
					t.Duration = i
				}
			}
		}
		if m.Page == "Notifications" {
			for j := 0; j < t.Inbox.count; j++ {
				item := &t.Inbox.items[j]
				if value != item.id() || !m.noticeAllowed(*item, op) {
					continue
				}
				switch op {
				case "View":
					item.viewed = true
					t.SelectedNotice = value
					n.push("Details")
				case "Ack":
					if item.pending() {
						item.acknowledged = true
						item.viewed = true
					}
				case "Dismiss":
					if item.pending() {
						item.dismissed = true
					}
				}
				break
			}
		}
	}
	return ""
}

func (m *Model) syncEvent(now time.Time, source, id, title, body string, k mode) {
	if len(body) > 1024 {
		body = body[:1021] + "..."
	}
	if len(title) > 128 {
		title = title[:125] + "..."
	}
	t := &m.Tools
	// Acknowledgment and dismissal only change the local record. Native
	// conditions resolve independently, even after the card is dismissed.

	q := &t.Inbox
	found := false
	for i := 0; i < q.count; i++ {
		n := &q.items[i]
		if n.source != source || n.resolved {
			continue
		}
		if id != "" && n.nativeID == id {
			n.kind = k
			n.title = title
			n.body = body
			found = true
			continue
		}
		n.resolved = true
	}
	if id == "" || found {
		return
	}
	if n := m.insertNotice(now, source, id); n != nil {
		n.title, n.body, n.kind = title, body, k
	}
}

func (m *Model) insertNotice(now time.Time, source, id string) *notice {
	t := &m.Tools
	q := &t.Inbox
	if q.count < len(q.items) {
		q.count++
	} else {
		i := q.count - 1
		for i >= 0 && !q.items[i].resolved {
			i--
		}
		if i < 0 {
			return nil
		}
		copy(q.items[i:], q.items[i+1:])
	}
	t.NextID++
	copy(q.items[1:q.count], q.items[:q.count-1])
	q.items[0] = notice{source: source, key: t.NextID, occurrence: 1, at: now, nativeID: id, unstamped: m.Day == nil || !m.Day.ClockValid}
	return &q.items[0]
}

func nextLabel(name string) string {
	labels := [...]string{"", "Workout", "Break", "Dinner", "Wake up", "Personal"}
	for i, v := range labels {
		if v == name {
			return labels[(i+1)%len(labels)]
		}
	}
	return ""
}

// A native control returns on dispatch. Only a new Card can confirm it.
func (m *Model) WaitTimer(action string, now time.Time) {
	m.Tools.WaitID = m.Tools.Timer.ID
	m.Tools.WaitAction = action
	m.Tools.WaitUntil = now.Add(11 * time.Second)
}
func (m *Model) reconcileTimer(now time.Time) {
	t := &m.Tools
	if t.WaitID == "" {
		return
	}
	for _, r := range m.Day.Times[:m.Day.Count] {
		if r.ID != t.WaitID {
			continue
		}
		if r.Failed || t.WaitAction == "Pause" && r.Paused || t.WaitAction == "Resume" && !r.Paused {
			break
		}
		if now.Before(t.WaitUntil) {
			return
		}
		if m.Page == "timers" && m.Nav.route() == "Timer" && t.Timer.ID == r.ID {
			t.Hint = "No confirmation. Check the timer before retrying."
		}
		break
	}
	t.WaitID, t.WaitAction, t.WaitUntil = "", "", time.Time{}
}
func (m Model) CreatingTimer(draft uint64) bool {
	return m.Page == "timers" && m.Nav.route() == "New timer" && m.Tools.TimerDraft == draft
}

// SameDailyTarget checks the target shown at touch-down against live state.
// A countdown tick, weather update or radar frame isn't a navigation change.
func (m Model) SameDailyTarget(old Model, action string) bool {
	if !m.Prefs.Native || old.Day == nil || m.Day == nil || old.Portrait != m.Portrait || m.Line.busy() || m.Nav.Result != "" {
		return false
	}
	if m.alerting() || old.alerting() {
		if !m.alerting() || !old.alerting() {
			return false
		}
		switch action {
		case "Stop timers":
			return m.Day.TimerRinging && m.Day.TimerKey == old.Day.TimerKey
		case "Dismiss alarm", "Snooze":
			return m.Day.AlarmRinging && m.Day.Ring == old.Day.Ring
		case "Ring voice":
			return m.Voice && !m.Muted && m.Known && m.Phase == old.Phase && m.Day.Ring == old.Day.Ring && m.Day.TimerKey == old.Day.TimerKey
		}
		return false
	}
	if m.Page != old.Page || m.Nav != old.Nav {
		return false
	}
	if action == "Talk" {
		return m.Voice && !m.Muted && m.Known && (m.Phase == "") == (old.Phase == "")
	}
	if !timePage(m.Page) && m.Page != "weather" {
		return false
	}
	if m.Page == "weather" {
		return m.Day.Weather.WarningID == old.Day.Weather.WarningID && m.Day.Weather.Days == old.Day.Weather.Days && m.Day.Weather.Hours == old.Day.Weather.Hours
	}
	switch action {
	case "Hour +", "Hour -", "Minute +", "Minute -", "Second +", "Second -", "Timer label", "Alarm label", "Start timer", "Save alarm":
		return m.Tools.TimerDraft == old.Tools.TimerDraft && m.Tools.Draft.ID == old.Tools.Draft.ID
	}
	a, b := *m.Day, *old.Day
	a.Weather = b.Weather
	for i := range a.Times {
		a.Times[i].Seconds = b.Times[i].Seconds
	}
	return a == b && m.Tools.Timer.ID == old.Tools.Timer.ID && m.Tools.Draft == old.Tools.Draft
}

// DailySwipe uses the same page boundaries as Previous and Next.
func (m Model) DailySwipe(dy int) string {
	if !m.Prefs.Native || m.Day == nil || m.alerting() || m.Nav.Sheet != "" || m.Line.busy() {
		return ""
	}
	count := 0
	switch {
	case m.Page == "weather" && m.Nav.route() == "Hourly":
		count = m.Day.Weather.HourCount
	case m.Page == "weather" && m.Nav.route() == "Daily forecast":
		count = m.Day.Weather.DayCount
	case m.Page == "timers" && m.Nav.Depth == 0:
		count = m.Day.Count
	case m.Page == "alarms" && m.Nav.Depth == 0:
		count = m.Day.AlarmCount
	case m.Page == "Notifications" && m.Nav.Depth == 0:
		p := m.notices()
		if dy > 70 && p.offset > 0 {
			return "Earlier"
		}
		if dy < -70 && p.offset+4 < p.total {
			return "More"
		}
		return ""
	case m.Page == "weather" && m.Nav.route() == "Warning":
		a := m.Day.Weather
		if dy > 70 && m.Nav.Offset > 0 {
			return "Prior text"
		}
		width := choose(m.Portrait, 704, 984)
		if dy < -70 && (m.Nav.Offset+1)*6 < len(wrap(strings.TrimSpace(a.Headline+" "+a.Instruction), width/13)) {
			return "More text"
		}
	}
	if count > 0 && dy > 70 && m.Nav.Offset > 0 {
		return "Earlier"
	}
	if dy < -70 && m.Nav.Offset+4 < count {
		return "More"
	}
	return ""
}
