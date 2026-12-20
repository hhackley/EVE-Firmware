package glass

import (
	"image"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/image/draw"
	"golang.org/x/text/unicode/norm"
)

type AppSource struct {
	ID, Name, Area string
	Offline        bool
}

type AgendaEvent struct{ Start, End, Name, Location, Description string }
type AgendaCalendar struct {
	AppSource
	Events []AgendaEvent
	More   bool
}
type TaskItem struct {
	Name, UID string
	Done      bool
}
type AppContent struct {
	ID, Name, Status, Description, Yield, URL string
	At                                        int64
	Saved                                     bool
	Ingredients, Steps, Paragraphs            []string
	Image                                     []byte
}

type ContentPreview struct {
	ID, URL string
	At      int64
	Image   *image.RGBA
}

type AppPlayer struct {
	AppSource
	State, Title, Album, Artist, At           string
	Source, ArtKey, Repeat                    string
	Sources                                   []string
	Volume, Position, Duration                int
	Artwork, MusicAssistant, Shuffle, Grouped bool
	Controls                                  []string
}

type MusicItem struct {
	ID, Name, Kind, Detail, ArtKey string
	Seconds                        int
	Image                          *image.RGBA
	Current                        bool
}

type AppReply struct {
	MemoryItems                []AppMemory
	Now, Problem, MusicProblem string
	MusicItems                 []MusicItem
	Heading                    string
	NextMusicOffset            int
	MoreMusic                  bool
	Calendars                  []AgendaCalendar
	Lists                      []AppSource
	List                       AppSource
	Items                      []TaskItem
	Controls                   []string
	Terminals                  []AppSource
	Players                    []AppPlayer
	More                       bool
	Accepted                   bool
	AppContent
}

type HouseApps struct {
	MemoryQuery                  string
	Reply, Detail, Agenda, Lists *AppReply
	AgendaSelection              *AgendaEvent
	Inbox                        *[]AppContent
	Preview                      *ContentPreview
	Art                          *image.RGBA
	Status, Draft, Player, Photo string
	Scale                        int
	StepPage, CalendarDay        int
	Shift, Busy                  bool
	MusicEditing                 bool
	MusicList                    *AppReply
	MusicPick                    MusicItem
	MusicTitles                  [8]string
	MusicCollections             [8]MusicItem
	MusicPages                   [9]int
}

func (m Model) HouseSwipe(dy int) string {
	if m.Line.busy() || m.alerting() || m.Nav.Sheet != "" {
		return ""
	}
	switch m.Page {
	case "Apps":
		if m.Prefs.Native {
			return choose(dy < 0, "More apps", "Earlier apps")
		}
	case "cameras":
		if m.Prefs.Native && m.Nav.Depth == 0 {
			return choose(dy < 0, "Next", "Previous")
		}
	case "litter":
		if m.Prefs.Native && m.Nav.Depth == 0 {
			return choose(dy < 0, "Next", "Previous")
		}
	case "house":
		if m.Prefs.Native && m.House.Catalog != nil && m.Nav.route() != "" && !strings.HasPrefix(m.Nav.route(), "device/") {
			return choose(dy < 0, "Scroll down", "Scroll up")
		}
	case "calendar", "calendar-view", "reminders", "recipes", "browser", "intercom", "media":
		if m.Prefs.Native {
			if m.CookingRecipe() {
				return choose(dy < 0, "Step more", "Step earlier")
			}
			return choose(dy < 0, "More", "Earlier")
		}
	}
	return m.DailySwipe(dy)
}

func (m Model) HouseAppRoute() string { return m.Nav.route() }

func (m *Model) PopHouseApp() { m.Nav.pop() }

func (m Model) CookingRecipe() bool {
	return (m.Page == "recipes" || m.Page == "browser") && m.Nav.route() == "Cooking" && m.HouseApps.Detail != nil
}

func (m *Model) ApplyDisplayVoice(action string) bool {
	switch action {
	case "recipe-next", "recipe-previous":
		if !m.CookingRecipe() {
			return false
		}
		before := m.Nav.Offset
		m.houseAppAction(choose(action == "recipe-next", "Next step", "Previous step"))
		return before != m.Nav.Offset
	case "calendar", "recipes", "browser", "media", "house", "weather", "clock", "timers", "litter", "Notifications", "intercom":
		if m.alerting() || m.Line.busy() {
			return false
		}
		m.OpenHouseApp(action)
		return true
	}
	return false
}

func (m *Model) OpenHouseApp(app string) {
	if m.Page == "cameras" {
		m.StopVideo()
		m.Viewer.Selected = 0
	}
	if dailyPage(app) {
		m.showDay(app)
	} else {
		m.Page, m.Nav = app, Navigation{}
	}
	m.HouseApps.Status, m.HouseApps.Draft = "", ""
	if m.KitchenCalendar() {
		m.HouseApps.CalendarDay, m.HouseApps.AgendaSelection = 0, nil
	}
	if app == "recipes" {
		m.HouseApps.Scale = 2
	}
}

func (m Model) announcementRoom() AppSource {
	depth := m.Nav.Depth
	if m.Nav.route() == "Announcement" {
		depth--
	}
	if depth < 1 || m.HouseApps.Reply == nil {
		return AppSource{}
	}
	id, _ := strings.CutPrefix(m.Nav.Stack[depth-1], "room/")
	for _, room := range m.HouseApps.Reply.Terminals {
		if room.ID == id {
			return room
		}
	}
	return AppSource{}
}

func (m Model) AnnouncementKeyboard() bool {
	return m.KitchenCommunication() && m.Page == "intercom" && m.Nav.route() == "Announcement"
}

func (m Model) SameAnnouncementKey(old Model, action string) bool {
	if !m.AnnouncementKeyboard() || !old.AnnouncementKeyboard() || m.Nav != old.Nav ||
		m.Portrait != old.Portrait || m.alerting() || m.HouseApps.Busy {
		return false
	}
	switch action {
	case "Send":
		return m.announcementRoom().ID != "" && strings.TrimSpace(m.HouseApps.Draft) != ""
	case "Erase", "Shift":
		return true
	}
	return strings.HasPrefix(action, "key/")
}

func (m *Model) houseAppAction(a string) string {
	if m.ReminderKeyboard() && a != "Back" && !m.SameReminderKey(*m, a) {
		return ""
	}
	if m.AnnouncementKeyboard() && (m.HouseApps.Busy || a == "Send" && m.announcementRoom().ID == "") && a != "Back" {
		return ""
	}
	if a == "Announcement" && m.KitchenCommunication() && (m.HouseApps.Busy || m.announcementRoom().ID == "") {
		return ""
	}
	h, n := &m.HouseApps, &m.Nav
	switch a {
	case "Back":
		if n.Sheet != "" {
			n.Sheet = ""
			return ""
		}
		previous := n.route()
		n.pop()
		h.Draft, h.Shift = "", false
		if !m.KitchenCalendar() {
			h.Status = ""
		}
		if m.Page == "media" {
			if previous != "" {
				h.MusicCollections[n.Depth] = MusicItem{}
			}
			h.MusicEditing = n.route() == "Music search" || n.route() == "Station search"
			if h.MusicEditing {
				_, h.Draft, _ = strings.Cut(previous, "/")
			}
			h.MusicList = nil
			return m.MusicLoad()
		}
		return ""
	}
	if n.Sheet == "Remove shared page" {
		n.Sheet = ""
		if a == "Confirm removal" && h.Detail != nil {
			return "app/remove-content/" + h.Detail.ID
		}
		return ""
	}
	if m.KitchenCalendar() {
		if m.Page == "calendar-view" && n.Depth == 1 {
			if i, ok := everydayIndex(a, "calendar-date/", 0, agendaDayCount); ok {
				h.CalendarDay, n.Offset = i, 0
				return ""
			}
		}
		if strings.HasPrefix(a, "event/") && m.calendar() != nil && !m.calendar().Offline &&
			!strings.HasPrefix(n.route(), "event/") {
			rows, _ := m.agendaEvents()
			if i, ok := everydayIndex(a, "event/", 0, len(rows)); ok {
				item := rows[i]
				h.AgendaSelection = &item
				n.push(a)
			}
			return ""
		}
	}
	switch a {
	case "Remove shared page":
		if h.Detail != nil && (m.Page == "browser" || m.Page == "recipes") {
			n.Sheet = a
		}
		return ""
	case "Upcoming", "Tasks", "New item", "Announcement", "Destinations", "Playback device":
		n.push(a)
		h.Draft, h.Shift = "", false
		if !m.KitchenCalendar() {
			h.Status = ""
		}
		if a == "Tasks" {
			return "app/tasks"
		}
		return ""
	case "Calendars":
		n = &m.Nav
		*n = Navigation{}
		return "app/agenda"
	case "Today":
		n.pop()
		return ""
	case "Reload":
		return m.HouseAppLoad()
	case "Later date", "Earlier date":
		h.CalendarDay = min(agendaDayCount-1, max(0, h.CalendarDay+choose(a == "Later date", 1, -1)))
		n.Offset = 0
		return ""
	case "No destination":
		h.Player, h.Art = "-", nil
		n.pop()
		return ""

	case "Scale less":
		h.Scale = max(1, h.Scale-1)
		return ""
	case "Scale more":
		h.Scale = min(12, h.Scale+1)
		return ""
	case "Cooking":
		if h.Detail != nil && len(h.Detail.Steps) > 0 {
			n.push(a)
			h.StepPage = 0
		}
		return ""
	case "Next step", "Previous step":
		if n.route() == "Cooking" && h.Detail != nil && len(h.Detail.Steps) > 0 {
			n.Offset = min(len(h.Detail.Steps)-1, max(0, n.Offset+choose(a == "Next step", 1, -1)))
			h.StepPage = 0
		}
		return ""
	case "Recipe timer":
		if m.CookingRecipe() {
			return a
		}
		return ""
	case "Finish cooking":
		if m.CookingRecipe() {
			n.pop()
			h.StepPage = 0
		}
		return ""
	case "Recipe voice":
		if m.CookingRecipe() && m.Known && m.Voice && !m.Muted {
			return choose(m.Phase == "" || m.Phase == "Error", "Talk", "Stop")
		}
		return ""
	case "Step more", "Step earlier":
		if m.CookingRecipe() {
			step := min(n.Offset, len(h.Detail.Steps)-1)
			m.moveAppText([]string{h.Detail.Steps[step]}, 175, a == "Step more")
		}
		return ""
	case "Erase":
		_, size := utf8.DecodeLastRuneInString(h.Draft)
		h.Draft = h.Draft[:len(h.Draft)-size]
		return ""
	case "Shift":
		h.Shift = !h.Shift
		return ""
	}
	if raw, ok := strings.CutPrefix(a, "reader-page/"); ok && m.KitchenContent() {
		page, err := strconv.Atoi(raw)
		if err == nil && page >= 0 && strings.HasPrefix(n.route(), "content/") && h.Detail != nil && h.Detail.Status != "Recipe" {
			h.StepPage = page
		}
		return ""
	}
	if m.Page == "media" {
		if effect, handled := m.musicAction(a); handled {
			return effect
		}
	}
	if route := n.route(); route == "New item" || route == "Announcement" {
		if c, ok := strings.CutPrefix(a, "key/"); ok && len(c) == 1 && len(h.Draft) < 128 {
			h.Draft += choose(h.Shift, strings.ToUpper(c), c)
		}
		if a == "Send" && strings.TrimSpace(h.Draft) != "" && n.Depth >= 2 {
			_, id, ok := strings.Cut(n.Stack[n.Depth-2], "/")
			if !ok || id == "" {
				return ""
			}
			if route == "New item" {
				return "app/task-add/" + id
			}
			return "app/announce/" + id
		}
		return ""
	}
	if (a == "More" || a == "Earlier") && m.Page == "browser" && strings.HasPrefix(n.route(), "content/") && h.Detail != nil && h.Detail.Status != "Recipe" {
		m.moveAppText(h.Detail.Paragraphs, 182, a == "More")
		return ""
	}
	if h.Detail != nil && h.Detail.Status == "Recipe" {
		if i, ok := everydayIndex(n.route(), "ingredient/", 0, len(h.Detail.Ingredients)); ok {
			if a == "More" || a == "Earlier" {
				m.moveAppText([]string{scaleIngredient(h.Detail.Ingredients[i], h.Scale)}, 182, a == "More")
			}
			return ""
		}
		if _, ok := everydayIndex(a, "ingredient/", 0, len(h.Detail.Ingredients)); ok && strings.HasPrefix(n.route(), "content/") {
			n.push(a)
			h.StepPage = 0
			return ""
		}
	}
	if a == "More" || a == "Earlier" {
		n.pageEveryday(a, m.houseAppCount())
		return ""
	}
	for _, prefix := range []string{"calendar/", "event/", "list/", "task/", "content/", "room/"} {
		if value, ok := strings.CutPrefix(a, prefix); ok && value != "" {
			n.push(a)
			if !m.KitchenCalendar() {
				h.Status = ""
			}
			switch prefix {
			case "calendar/":
				h.AgendaSelection = nil
			case "list/":
				h.Detail = nil
				return "app/tasks/" + value
			case "content/":
				h.Detail, h.Art, h.Scale, h.StepPage = nil, nil, 2, 0
				return "app/content/" + value
			}
			return ""
		}
	}
	if id, ok := strings.CutPrefix(a, "player/"); ok {
		h.Player, h.Art, h.Status = id, nil, ""
		h.MusicList = nil
		*n = Navigation{}
		return ""
	}
	if strings.HasPrefix(a, "app/") {
		if h.Busy {
			return ""
		}
		return a
	}
	return ""
}

func (m Model) KitchenReminders() bool {
	return m.Prefs.Native && (m.Page == "reminders" ||
		(m.Page == "calendar" || m.Page == "calendar-view") && m.Nav.Depth > 0 && m.Nav.Stack[0] == "Tasks")
}

func (m Model) reminderListID() string {
	for _, path := range m.Nav.Stack[:m.Nav.Depth] {
		if id, ok := strings.CutPrefix(path, "list/"); ok {
			return id
		}
	}
	return ""
}

func (m Model) ReminderKeyboard() bool {
	return m.KitchenReminders() && m.Nav.route() == "New item"
}

func (m Model) SameReminderKey(old Model, action string) bool {
	if !m.ReminderKeyboard() || !old.ReminderKeyboard() || m.Page != old.Page || m.Nav != old.Nav ||
		m.Portrait != old.Portrait || m.alerting() || m.Line.busy() || m.HouseApps.Busy ||
		m.HouseApps.Detail == nil || m.HouseApps.Detail.Problem != "" {
		return false
	}
	switch action {
	case "Send":
		return strings.TrimSpace(m.HouseApps.Draft) != "" && slices.Contains(m.HouseApps.Detail.Controls, "task-add")
	case "Shift", "Erase":
		return true
	default:
		return strings.HasPrefix(action, "key/")
	}
}

func (m Model) HouseAppLoad() string {
	if m.KitchenMemory() {
		return "app/memory-list"
	}
	if m.KitchenReminders() {
		return "app/tasks"
	}
	switch m.Page {
	case "calendar", "calendar-view":
		return "app/agenda"
	case "media":
		return "app/media"
	case "intercom":
		return "app/directory"
	}
	return ""
}

func remoteRows(l dayLayout, m Model, rows []AppSource, prefix string, top int, empty string) {
	start, end := everydayRows(len(rows), m.Nav.Offset)
	for i, row := range rows[start:end] {
		detail := row.Area
		if row.Offline {
			detail = "Unavailable"
		}
		l.everydayRow(i, top, row.Name, detail, prefix+row.ID)
	}
	if start == end {
		l.label(top+55, 24, secondary, false, empty)
	}
	l.everydayPages(start, end, len(rows))
}

func (v *View) houseApp(m Model, title string) {
	w, h := v.Rect.Dx(), v.Rect.Dy()
	if m.Page == "media" && v.kitchenMusic(m) {
		return
	}
	layers.Lock()
	copy(v.Pix, layers.load(layerKey{layout: everydayShell, field: dawn, portrait: m.Portrait}).Pix)
	layers.Unlock()
	l := dayLayout{v, w / 2, 151 + (h-H)/5, 78, w - 156}
	v.key(36, 31, 128, "< Back", "Back", violet)
	v.key(w-164, 31, 128, "Home", "Home", violet)
	v.text(w/2, 63, 32, ink, w-360, true, title)
	if m.HouseApps.Status != "" {
		l.label(20, 19, violet, true, m.HouseApps.Status)
	}
	switch m.Page {
	case "calendar", "calendar-view":
		l.houseAgenda(m)
	case "reminders":
		l.houseTasks(m)
	case "media":
		l.houseMusic(m)
	case "intercom":
		l.houseIntercom(m)
	default:
		l.houseContent(m)
	}
	if m.Nav.Sheet == "Remove shared page" {
		v.targets = v.targets[:0]
		v.box(0, 0, w, h, 0, ink, .36, false)
		v.box(w/2-310, h/2-130, 620, 260, 30, frost, 1, false)
		v.text(w/2, h/2-58, 29, ink, 560, true, "Remove this shared page?")
		v.text(w/2, h/2-7, 21, secondary, 560, false, "This removes it from this terminal's library.")
		v.key(w/2-258, h/2+40, 240, "Keep", "Back", violet)
		v.key(w/2+18, h/2+40, 240, "Remove", "Confirm removal", violet)
	}
}

func (m Model) calendar() *AgendaCalendar {
	if m.HouseApps.Agenda != nil && m.Nav.Depth > 0 {
		id, ok := strings.CutPrefix(m.Nav.Stack[0], "calendar/")
		if ok {
			for i, row := range m.HouseApps.Agenda.Calendars {
				if row.ID == id {
					return &m.HouseApps.Agenda.Calendars[i]
				}
			}
		}
	}
	return nil
}

func agendaDate(value string, zone *time.Location) (time.Time, bool) {
	if len(value) == 10 {
		t, _ := time.ParseInLocation("2006-01-02", value, zone)
		return t, true
	}
	t, _ := time.Parse(time.RFC3339, value)
	return t.In(zone), false
}

const agendaDayCount = 7

func (m Model) agendaWindow() (from, to, now time.Time) {
	zone := time.Local
	if m.Day != nil {
		if loc, err := time.LoadLocation(m.Day.Zone); err == nil {
			zone = loc
		}
	}
	if m.HouseApps.Agenda == nil {
		return
	}
	now, _ = time.Parse(time.RFC3339, m.HouseApps.Agenda.Now)
	now = now.In(zone)
	if now.IsZero() {
		return
	}
	from = agendaMidnight(now)
	to = from.AddDate(0, 0, 1)
	if m.Page == "calendar-view" {
		from, to = from.AddDate(0, 0, m.HouseApps.CalendarDay), to.AddDate(0, 0, m.HouseApps.CalendarDay)
	} else if m.Nav.Depth > 1 && m.Nav.Stack[1] == "Upcoming" {
		from, to = to, to.AddDate(0, 0, agendaDayCount-1)
	}
	return
}

func agendaMidnight(at time.Time) time.Time {
	return time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, at.Location())
}

func (m Model) agendaEvents() ([]AgendaEvent, time.Time) {
	from, to, now := m.agendaWindow()
	calendar := m.calendar()
	if now.IsZero() || calendar == nil || calendar.Offline {
		return nil, now
	}
	zone := now.Location()
	var rows []AgendaEvent
	for _, row := range calendar.Events {
		start, _ := agendaDate(row.Start, zone)
		end, _ := agendaDate(row.End, zone)
		if !start.IsZero() && start.Before(to) && (end.After(from) || !start.Before(from)) {
			rows = append(rows, row)
		}
	}
	slices.SortStableFunc(rows, func(a, b AgendaEvent) int {
		x, _ := agendaDate(a.Start, zone)
		y, _ := agendaDate(b.Start, zone)
		return x.Compare(y)
	})
	if m.Page == "calendar-view" {
		now = from
	}
	return rows, now
}

// Source and date controls still apply during a refresh. An event row from
// a replaced projection stays actionable only if its ordered source is intact.
func (m Model) SameCalendarTarget(old Model, action string) bool {
	if !m.KitchenCalendar() || old.Page != m.Page || old.Portrait != m.Portrait || old.Nav != m.Nav ||
		old.HouseApps.CalendarDay != m.HouseApps.CalendarDay || m.Line.busy() || old.Line.busy() || m.alerting() || old.alerting() {
		return false
	}
	if id, ok := strings.CutPrefix(action, "calendar/"); ok {
		return m.HouseApps.Agenda != nil && m.HouseApps.Agenda.Problem == "" &&
			slices.ContainsFunc(m.HouseApps.Agenda.Calendars, func(c AgendaCalendar) bool { return c.ID == id })
	}
	switch action {
	case "Upcoming", "Today", "Calendars", "Reload", "soft/open/reminders":
		return true
	}
	current, prior := m.calendar(), old.calendar()
	if current == nil || prior == nil || current.Offline || prior.Offline || current.ID != prior.ID {
		return false
	}
	if strings.HasPrefix(action, "calendar-date/") {
		from, _, _ := m.agendaWindow()
		before, _, _ := old.agendaWindow()
		return !from.IsZero() && from.Equal(before)
	}
	if strings.HasPrefix(action, "event/") {
		return m.HouseApps.Agenda.Now == old.HouseApps.Agenda.Now && slices.Equal(current.Events, prior.Events) &&
			(m.Day == nil && old.Day == nil || m.Day != nil && old.Day != nil && m.Day.Zone == old.Day.Zone)
	}
	return false
}

func (l dayLayout) houseAgenda(m Model) {
	h, n := m.HouseApps, m.Nav
	if n.Depth > 0 && n.Stack[0] == "Tasks" {
		l.houseTasks(m)
		return
	}
	c := m.calendar()
	if c == nil {
		l.key(l.c-80, l.y+63, 160, "Refresh", "Reload", violet)
		var rows []AppSource
		if h.Agenda != nil {
			for _, calendar := range h.Agenda.Calendars {
				rows = append(rows, calendar.AppSource)
			}
		}
		message := "Loading calendars"
		if h.Agenda != nil {
			message = fallback(h.Agenda.Problem, "No EVE-labeled calendars")
		}
		remoteRows(l, m, rows, "calendar/", 144, message)
		return
	}
	l.label(73, 32, ink, true, c.Name)
	if c.Offline {
		l.label(170, 24, secondary, false, "Calendar unavailable")
		return
	}
	rows, now := m.agendaEvents()
	upcoming := n.Depth > 1 && n.Stack[1] == "Upcoming"
	if i, ok := everydayIndex(n.route(), "event/", 0, len(rows)); ok {
		e := rows[i]
		at, all := agendaDate(e.Start, now.Location())
		l.label(144, 30, ink, true, e.Name)
		l.label(192, 21, violet, true, agendaStamp(at, all, m.Day != nil && m.Day.Hours24, now.Location(), true))
		l.label(227, 20, secondary, false, e.Location)
		l.everydayBody(277, 22, e.Description)
		return
	}
	if m.Page == "calendar-view" {
		if h.CalendarDay > 0 {
			l.key(l.x, l.y+96, 103, "Previous", "Earlier date", violet)
		}
		if h.CalendarDay < 6 {
			l.key(l.x+l.w-103, l.y+96, 103, "Next day", "Later date", violet)
		}
	} else {
		pivot := choose(upcoming, "Today", "Upcoming")
		l.key(l.x+l.w-150, l.y+88, 150, pivot, pivot, violet)
	}
	l.label(124, 23, secondary, false, choose(upcoming, "Next six days", now.Format("Monday, January 2")))
	start, end := everydayRows(len(rows), n.Offset)
	for i, e := range rows[start:end] {
		at, all := agendaDate(e.Start, now.Location())
		l.everydayRow(i, 175, e.Name, agendaStamp(at, all, m.Day != nil && m.Day.Hours24, now.Location(), upcoming), "event/"+strconv.Itoa(start+i))
	}
	if start == end {
		l.label(238, 23, secondary, false, "No events in this period")
	}
	if c.More {
		l.label(37, 16, secondary, false, "Showing up to 25 events")
	}
	l.everydayPages(start, end, len(rows))
}

func (l dayLayout) houseTasks(m Model) {
	h, n := m.HouseApps, m.Nav
	if n.route() == "Tasks" {
		var lists []AppSource
		if h.Lists != nil {
			lists = h.Lists.Lists
		}
		message := "Loading reminder lists"
		if h.Lists != nil {
			message = fallback(h.Lists.Problem, "No EVE-labeled lists")
		}
		l.key(l.c-70, l.y+55, 140, "Refresh", "Reload", violet)
		remoteRows(l, m, lists, "list/", 130, message)
		return
	}
	r := h.Detail
	if r == nil || r.Problem != "" {
		message := "List unavailable"
		if r != nil {
			message = r.Problem
		}
		l.label(180, 24, secondary, false, message)
		if id, ok := strings.CutPrefix(n.route(), "list/"); ok && h.Status != "Loading..." && !h.Busy {
			l.key(l.c-70, l.y+230, 140, "Refresh", "app/tasks/"+id, violet)
		}
		return
	}
	if n.route() == "New item" {
		l.appKeyboard(h, "Add to "+r.List.Name)
		return
	}
	l.label(80, 32, ink, true, r.List.Name)
	if i, ok := everydayIndex(n.route(), "task/", 0, len(r.Items)); ok {
		item := r.Items[i]
		l.everydayBody(139, 28, item.Name)
		if !h.Busy && item.UID != "" && !item.Done && slices.Contains(r.Controls, "task-done") {
			l.key(l.x+35, l.everydayFooter(), 190, "Complete", "app/task-done/"+r.List.ID+"/"+item.UID, violet)
		}
		if !h.Busy && item.UID != "" && slices.Contains(r.Controls, "task-remove") {
			l.key(l.x+l.w-225, l.everydayFooter(), 190, "Remove", "app/task-remove/"+r.List.ID+"/"+item.UID, violet)
		}
		return
	}
	if slices.Contains(r.Controls, "task-add") {
		l.key(l.x+l.w-160, l.y+53, 150, "Add item", "New item", violet)
	}
	l.key(l.x+10, l.y+53, 140, "Refresh", choose(h.Busy, "", "app/tasks/"+r.List.ID), violet)
	start, end := everydayRows(len(r.Items), n.Offset)
	for i, item := range r.Items[start:end] {
		l.everydayRow(i, 133, item.Name, choose(item.Done, "Completed", "Open"), "task/"+strconv.Itoa(start+i))
	}
	if start == end {
		l.label(220, 24, secondary, false, "This list is empty")
	}
	l.everydayPages(start, end, len(r.Items))
}

func (l dayLayout) appKeyboard(h HouseApps, title string) {
	l.label(67, 27, ink, true, title)
	placeholder, submit := "Type a message", "Send"
	if title == "Search Music Assistant" {
		placeholder, submit = "Track, album, playlist or station", "Search"
	}
	l.label(117, 24, ink, false, fallback(h.Draft, placeholder))
	rows := []string{"1234567890", "qwertyuiop", "asdfghjkl", "zxcvbnm,."}
	size := min(66, (l.w-15)/10)
	for i, row := range rows {
		x := l.c - size*len(row)/2
		for j, char := range row {
			label := choose(h.Shift, strings.ToUpper(string(char)), string(char))
			l.key(x+j*size, l.y+143+i*71, size-5, label, choose(h.Busy, "", "key/"+string(char)), violet)
		}
	}
	y := l.y + 427
	l.key(l.c-235, y, 105, "Shift", choose(h.Busy, "", "Shift"), violet)
	l.key(l.c-125, y, 120, "Space", choose(h.Busy, "", "key/ "), violet)
	l.key(l.c, y, 116, "Erase", choose(h.Busy || h.Draft == "", "", "Erase"), violet)
	l.key(l.c+122, y, 114, submit, choose(!h.Busy && strings.TrimSpace(h.Draft) != "", "Send", ""), violet)
}

var ingredientQuantity = regexp.MustCompile(`^([0-9]+ [0-9]+/[0-9]+|[0-9]+/[0-9]+|[0-9]+\.[0-9]+|[0-9]+)( +[[:alpha:]].*)$`)

var recipeFractions = strings.NewReplacer(
	"¼", " 1/4", "½", " 1/2", "¾", " 3/4", "⅓", " 1/3", "⅔", " 2/3",
	"⅛", " 1/8", "⅜", " 3/8", "⅝", " 5/8", "⅞", " 7/8",
)

func scaleIngredient(line string, halves int) string {
	line = strings.Join(strings.Fields(recipeFractions.Replace(line)), " ")
	match := ingredientQuantity.FindStringSubmatch(line)
	if halves <= 0 || halves == 2 || len(match) != 3 || strings.ContainsAny(match[2], "0123456789¼½¾⅓⅔⅛⅜⅝⅞") {
		return line
	}
	if words := strings.Fields(match[2]); len(words) == 0 || words[0] == "to" || words[0] == "or" || words[0] == "and" {
		return line
	}
	var amount float64
	for _, part := range strings.Fields(match[1]) {
		a, b, fraction := strings.Cut(part, "/")
		value, err := strconv.ParseFloat(a, 64)
		if err != nil {
			return line
		}
		if fraction {
			den, err := strconv.ParseFloat(b, 64)
			if err != nil || den == 0 {
				return line
			}
			value /= den
		}
		amount += value
	}
	if amount == 0 || amount > 10000 {
		return line
	}
	value := strconv.FormatFloat(amount*float64(halves)/2, 'f', 3, 64)
	return strings.TrimRight(strings.TrimRight(value, "0"), ".") + match[2]
}

func (m Model) showsInboxEntry(r AppContent) bool {
	return r.Status != "Announcement" && r.Status != "Device notification" && (m.Page == "browser" || r.Status == "Recipe")
}

func (m Model) FeaturedContent() (AppContent, bool) {
	if m.KitchenContent() && m.Nav.Depth == 0 && m.HouseApps.Inbox != nil {
		for _, row := range *m.HouseApps.Inbox {
			if m.showsInboxEntry(row) {
				return row, true
			}
		}
	}
	return AppContent{}, false
}

func (m Model) SameContentTarget(old Model, action string) bool {
	if !m.KitchenContent() || m.Portrait != old.Portrait || m.Page != old.Page || m.Nav != old.Nav ||
		m.alerting() || m.Line.busy() || old.alerting() || old.Line.busy() {
		return false
	}
	if id, ok := strings.CutPrefix(action, "content/"); ok && m.Nav.Depth == 0 && m.HouseApps.Inbox != nil {
		return slices.ContainsFunc(*m.HouseApps.Inbox, func(row AppContent) bool {
			return row.ID == id && m.showsInboxEntry(row)
		})
	}
	h, prev := m.HouseApps, old.HouseApps
	// An unrelated inbox refresh or late library image must not interrupt
	// controls in the open document.
	return h.Detail != nil && h.Detail == prev.Detail && h.StepPage == prev.StepPage &&
		h.Scale == prev.Scale && h.Busy == prev.Busy && h.Status == prev.Status &&
		(action != "Recipe voice" || m.Phase == old.Phase && m.Known && m.Voice && !m.Muted)
}

func (m Model) inboxRows() []AppContent {
	var rows []AppContent
	if m.HouseApps.Inbox != nil {
		for _, r := range *m.HouseApps.Inbox {
			if m.showsInboxEntry(r) {
				rows = append(rows, r)
			}
		}
	}
	return rows
}

func (l dayLayout) houseContent(m Model) {
	h, n := m.HouseApps, m.Nav
	if n.Depth == 0 {
		var rows []AppSource
		for _, item := range m.inboxRows() {
			rows = append(rows, AppSource{ID: item.ID, Name: item.Name, Area: choose(item.Saved, "Saved", item.Status)})
		}
		l.label(79, 21, secondary, false, "Send a Safari link with the Send to EVE Shortcut")
		remoteRows(l, m, rows, "content/", 130, choose(h.Inbox == nil, "Shared inbox unavailable", "No shared pages yet"))
		return
	}
	r := h.Detail
	if r == nil {
		l.label(170, 24, secondary, false, "Shared page unavailable")
		if id, ok := strings.CutPrefix(n.route(), "content/"); ok && h.Status != "Loading..." {
			l.key(l.c-80, l.y+222, 160, "Retry", "app/content/"+id, violet)
		}
		return
	}
	l.label(65, 30, ink, true, r.Name)
	if i, ok := everydayIndex(n.route(), "ingredient/", 0, len(r.Ingredients)); ok {
		l.label(120, 22, violet, true, "Ingredient "+strconv.Itoa(i+1))
		l.appText(182, []string{scaleIngredient(r.Ingredients[i], h.Scale)}, h.StepPage, "Earlier", "More")
		return
	}
	if n.route() == "Cooking" && len(r.Steps) > 0 {
		i := min(n.Offset, len(r.Steps)-1)
		l.label(119, 22, violet, true, "Step "+strconv.Itoa(i+1)+" of "+strconv.Itoa(len(r.Steps)))
		l.appText(175, []string{r.Steps[i]}, h.StepPage, "Step earlier", "Step more")
		y := l.everydayFooter()
		if i > 0 {
			l.key(l.x, y, 151, "Previous step", "Previous step", violet)
		}
		l.key(l.c-76, y, 152, "Start 5 min timer", "Recipe timer", violet)
		if m.Known && m.Voice && !m.Muted {
			l.key(l.x+l.w-126, l.y+94, 120, choose(m.Phase == "", "Talk", "Stop"), "Recipe voice", violet)
		}
		if i+1 < len(r.Steps) {
			l.key(l.x+l.w-151, y, 151, "Next step", "Next step", violet)
		} else {
			l.key(l.x+l.w-151, y, 151, "Finish cooking", "Finish cooking", violet)
		}
		return
	}
	if r.Status != "Recipe" {
		l.label(110, 20, violet, true, r.Status)
		l.label(143, 16, secondary, false, r.URL)
		l.appText(182, r.Paragraphs, h.StepPage, "Earlier", "More")
		if !h.Busy {
			l.key(l.c-83, l.everydayFooter(), 166, "Remove", "Remove shared page", violet)
		}
		return
	}
	l.label(111, 20, secondary, false, r.Yield)
	if h.Art != nil {
		l.cover(l.x+25, l.y+49, 66, h.Art)
	}
	l.label(151, 19, violet, true, strconv.FormatFloat(float64(h.Scale)/2, 'f', -1, 64)+"x ingredients")
	l.key(l.x+l.w-145, l.y+121, 67, "-", choose(h.Scale > 1 && !h.Busy, "Scale less", ""), violet)
	l.key(l.x+l.w-67, l.y+121, 67, "+", choose(h.Scale < 12 && !h.Busy, "Scale more", ""), violet)
	if !h.Busy {
		l.key(l.x, l.y+121, 117, "Remove", "Remove shared page", violet)
		if !r.Saved {
			l.key(l.x+l.w-100, l.y+43, 90, "Save", "app/save-content/"+r.ID, violet)
		}
	}
	start, end := everydayRows(len(r.Ingredients), n.Offset)
	for i, item := range r.Ingredients[start:end] {
		y := l.y + 200 + i*choose(m.Portrait, 86, 69)
		lines := appLines([]string{scaleIngredient(item, h.Scale)}, l.w-80)
		for j, line := range lines[:min(2, len(lines))] {
			l.weatherAligned(l.x+24, y+14+j*23, 22, ink, l.w-55, false, line, true)
		}
		if len(lines) > 2 && !h.Busy {
			l.text(l.x+l.w-22, y+24, 22, violet, 32, true, ">")
			l.hit(l.x, y, l.w, 64, "ingredient/"+strconv.Itoa(start+i))
		}
		l.line(l.x+24, y+64, l.x+l.w-24, y+64, 2, white)
	}
	l.everydayPages(start, end, len(r.Ingredients))
	if len(r.Steps) > 0 {
		l.key(l.c-92, l.everydayFooter(), 184, "Start cooking", "Cooking", violet)
	}
}

var appPunctuation = strings.NewReplacer(
	"‘", "'", "’", "'", "“", "\"", "”", "\"", "…", "...",
	"–", "-", "—", " - ", "−", "-", "×", "x", "°", " deg ", "•", "-",
)

func appLines(paragraphs []string, width int) []string {
	var lines []string
	for _, paragraph := range paragraphs {
		var line strings.Builder
		pixels := 0
		flush := func() {
			lines = append(lines, line.String())
			line.Reset()
			pixels = 0
		}
		space := false
		for _, word := range strings.Fields(norm.NFD.String(appPunctuation.Replace(recipeFractions.Replace(paragraph)))) {
			var glyphs []rune
			advance := 0
			for _, ch := range word {
				if ch >= 0x300 && ch <= 0x36f {
					continue
				}
				if ch < 32 || ch > 126 {
					ch = '?'
				}
				glyphs = append(glyphs, ch)
				advance += int(widths[ch-32])
			}
			if space {
				gap := int(widths[0])
				if (pixels+gap+advance)*22/64 > width || line.Len()+1+len(glyphs) > 128 {
					flush()
				} else {
					line.WriteByte(' ')
					pixels += gap
				}
			}
			for _, ch := range glyphs {
				advance := int(widths[ch-32])
				if (pixels+advance)*22/64 > width || line.Len() == 128 {
					flush()
				}
				line.WriteRune(ch)
				pixels += advance
			}
			space = line.Len() > 0
		}
		if line.Len() > 0 {
			flush()
		}
	}
	return lines
}

func appTextRows(height, top int) int {
	delta := height - H
	clearance := choose(top == 175, 85, 20)
	return max(1, (height-112-2*delta/5-clearance-(151+delta/5)-top)/32+1)
}

func (m *Model) moveAppText(paragraphs []string, top int, forward bool) {
	w, h := choose(m.Portrait, H, W), choose(m.Portrait, W, H)
	total := len(appLines(paragraphs, w-236))
	last := max(0, total-1) / appTextRows(h, top)
	current := min(last, m.HouseApps.StepPage)
	m.HouseApps.StepPage = max(0, min(last, current+choose(forward, 1, -1)))
}

func (l dayLayout) appText(top int, paragraphs []string, page int, back, next string) {
	lines := appLines(paragraphs, l.w-80)
	count := appTextRows(l.Rect.Dy(), top)
	page = min(page, max(0, len(lines)-1)/count)
	start := page * count
	for i, line := range lines[start:min(start+count, len(lines))] {
		l.weatherAligned(l.x+40, l.y+top+i*32, 22, ink, l.w-80, false, line, true)
	}
	y := l.everydayFooter() - choose(top == 175, 72, 0)
	if start > 0 {
		l.key(l.x, y, 150, "Earlier text", back, violet)
	}
	if start+count < len(lines) {
		l.key(l.x+l.w-150, y, 150, "More text", next, violet)
	}
}

func (m Model) houseAppCount() int {
	h, n := m.HouseApps, m.Nav
	if m.KitchenReminders() {
		if (n.route() == "Tasks" || n.route() == "") && h.Lists != nil {
			return len(h.Lists.Lists)
		}
		if h.Detail != nil {
			return len(h.Detail.Items)
		}
		return 0
	}
	switch m.Page {
	case "calendar", "calendar-view":
		if m.calendar() != nil {
			rows, _ := m.agendaEvents()
			return len(rows)
		}
		if h.Agenda != nil {
			return len(h.Agenda.Calendars)
		}
	case "recipes", "browser":
		if n.Depth == 0 {
			return len(m.inboxRows())
		}
		if h.Detail != nil {
			return len(h.Detail.Ingredients)
		}
	case "media":
		if m.MusicLoad() != "" && h.MusicList != nil {
			return len(h.MusicList.MusicItems)
		}
		if h.Reply != nil {
			if n.route() == "Playback device" {
				for _, player := range h.Reply.Players {
					if player.ID == h.Player {
						return len(player.Sources)
					}
				}
			}
			return len(h.Reply.Players)
		}
	case "intercom":
		if h.Reply != nil {
			return len(h.Reply.Terminals)
		}
	}
	return 0
}

func (l dayLayout) houseMusic(m Model) {
	h := m.HouseApps
	if h.Reply == nil || len(h.Reply.Players) == 0 {
		message := fallback(h.Status, "Loading players")
		if h.Reply != nil {
			message = fallback(h.Reply.Problem, "No EVE-labeled media players")
		}
		l.label(150, 27, secondary, false, message)
		l.key(l.c-80, l.y+230, 160, "Refresh", "Reload", violet)
		return
	}
	var p AppPlayer
	for _, row := range h.Reply.Players {
		if row.ID == h.Player {
			p = row
		}
	}
	if m.Nav.route() == "Playback device" {
		start, end := everydayRows(len(p.Sources), m.Nav.Offset)
		for i, source := range p.Sources[start:end] {
			l.everydayRow(i, 130, source, choose(source == p.Source, "Active", ""), "app/media-control/"+p.ID+"/source/"+source)
		}
		l.everydayPages(start, end, len(p.Sources))
		return
	}
	l.key(l.x+l.w-188, l.y+54, 185, "Destination", "Destinations", violet)
	if p.ID == "" {
		l.label(150, 27, secondary, false, "No active destination")
		return
	}
	if len(p.Sources) != 0 && !p.Offline && slices.Contains(p.Controls, "source") {
		l.key(l.x+4, l.y+54, 168, "Playback device", "Playback device", violet)
	}
	c, width := l.c, l.w-36
	if h.Art != nil {
		l.cover(l.x+20, l.y+132, 120, h.Art)
		c, width = c+76, width-152
	}
	l.text(c, l.y+139, 26, violet, width, true, p.Name+" / "+p.State)
	l.text(c, l.y+184, 32, ink, width, true, fallback(p.Title, "No track reported"))
	l.text(c, l.y+223, 23, secondary, width, false, fallback(p.Artist, p.Source))
	l.text(c, l.y+254, 20, secondary, width, false, p.Album)
	pos := p.Position
	if p.State == "playing" && pos >= 0 {
		if at, err := time.Parse(time.RFC3339, p.At); err == nil && !l.lastDraw.IsZero() {
			pos += max(0, int(l.lastDraw.Sub(at).Seconds()))
		}
	}
	if pos >= 0 && p.Duration > 0 {
		pos = min(pos, p.Duration)
		l.progress(l.c-150, l.y+281, 300, pos*100/p.Duration, violet)
		l.label(313, 20, secondary, false, duration(pos)+" / "+duration(p.Duration))
	}
	key := func(x, y, w int, label, op string, value int) {
		if !p.Offline && !h.Busy && h.Reply.Problem == "" && !strings.HasPrefix(h.Status, "Update failed") && slices.Contains(p.Controls, op) {
			action := "media-control"
			l.key(x, l.y+y, w, label, "app/"+action+"/"+p.ID+"/"+op+"/"+strconv.Itoa(value), violet)
		}
	}
	if pos >= 0 && p.Duration > 0 {
		key(l.c-256, 339, 94, "-15 sec", "seek", max(pos-15, 0))
		key(l.c+155, 339, 94, "+15 sec", "seek", min(pos+15, p.Duration))
	}
	key(l.c-155, 339, 116, "Previous", "previous_track", 0)
	play := choose(p.State == "playing", "pause", "play")
	key(l.c-33, 339, 92, choose(play == "play", "Play", "Pause"), play, 0)
	key(l.c+65, 339, 84, "Next", "next_track", 0)
	if p.State == "idle" && len(p.Sources) > 0 && p.Source == "" && p.Duration == 0 {
		l.label(300, 21, secondary, false, "Choose an active playback device")
	}
	key(l.c-48, 465, 96, "Stop", "stop", 0)
	if p.Volume >= 0 {
		key(l.c-205, 409, 112, "Volume -", "volume", max(p.Volume-5, 0))
		l.label(433, 20, secondary, false, strconv.Itoa(p.Volume)+"%")
		key(l.c+93, 409, 112, "Volume +", "volume", min(p.Volume+5, 100))
	}
}

func (l dayLayout) houseIntercom(m Model) {
	h := m.HouseApps
	if m.Nav.route() == "Announcement" {
		l.appKeyboard(h, "Send a room announcement")
		return
	}
	var rows []AppSource
	if h.Reply != nil {
		rows = h.Reply.Terminals
	}
	if id, ok := strings.CutPrefix(m.Nav.route(), "room/"); ok {
		for _, r := range rows {
			if r.ID == id {
				l.label(122, 30, ink, true, fallback(r.Area, r.Name))
				l.label(181, 22, secondary, false, choose(r.Offline, "Terminal offline", "Terminal recently seen"))
				l.key(l.c-105, l.y+237, 210, "Write announcement", "Announcement", violet)
				l.label(330, 20, secondary, false, "Live calls unavailable on Kitchen")
				return
			}
		}
	}
	l.key(l.x+l.w-145, l.y+55, 140, "Refresh", "Reload", violet)
	l.label(89, 22, secondary, false, "Other enrolled terminals")
	remoteRows(l, m, rows, "room/", 130, choose(h.Reply == nil, "Directory unavailable", "No other enrolled terminals"))
}

func (v *View) cover(x, y, size int, src *image.RGBA) {
	if src.Bounds().Empty() {
		return
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	edge := max(w, h)
	w, h = max(1, w*size/edge), max(1, h*size/edge)
	dst := rect(x+(size-w)/2, y+(size-h)/2, w, h)
	draw.ApproxBiLinear.Scale(v.RGBA, dst, src, src.Bounds(), draw.Over, nil)
}

func (m *Model) ObserveAppNotice(at time.Time, item AppContent) {
	source := "Intercom"
	if item.Status == "Device notification" {
		source = "Devices"
	}
	if item.Status != "Announcement" && item.Status != "Device notification" {
		return
	}
	for _, n := range m.Tools.Inbox.items[:m.Tools.Inbox.count] {
		if n.source == source && n.nativeID == item.ID {
			return
		}
	}
	if n := m.insertNotice(at, source, item.ID); n != nil {
		n.title, n.body, n.kind = item.Name, item.Description, banner
	}
}
