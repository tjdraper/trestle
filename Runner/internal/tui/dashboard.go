package tui

import (
	"encoding/json"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/tjdraper/trestle/Runner/internal/client"
)

// status is the one status a session shows, as in the apps.
type status struct {
	name  string
	mark  string
	style lipgloss.Style
	// needsYou is a request, a form, a problem, or unread messages.
	needsYou bool
	// asks is a request or a form, which come before the rest of what needs you.
	asks bool
}

func statusOf(s summary) status {
	failed := func(name string) status { return status{name: name, mark: "✗", style: red, needsYou: true} }
	switch s.State {
	case "running":
		return status{name: "Working", mark: "◐", style: plain}
	case "waitingOnPerson":
		return status{name: "Needs You", mark: "◆", style: yellow, needsYou: true, asks: true}
	case "heldByTerminal":
		return status{name: "In Terminal", mark: "▪", style: dim}
	}
	switch {
	case s.Error != nil && s.Error.Code == codeLoginRequired:
		return failed("Needs Login")
	case s.Error != nil:
		return failed("Failed")
	case s.StopReason == "max_tokens":
		return failed("Token Limit")
	case s.StopReason == "max_turn_requests":
		return failed("Turn Limit")
	case s.Unread:
		return status{name: "Unread", mark: "●", style: yellow, needsYou: true}
	}
	return status{mark: " ", style: plain}
}

type place int

const (
	placeAll place = iota
	placeNeedsYou
	placeWorking
	placePinned
	placeArchived
)

var placeNames = []string{"All", "Needs You", "Working", "Pinned", "Archived"}

// entry is a session in the list.
type entry struct {
	link    *runnerLink
	session summary
	// snippet and messageID are a search's best match in it.
	snippet   []snippetPart
	messageID string
}

type snippetPart struct {
	Text  cleanText `json:"text"`
	Match bool      `json:"match"`
}

type hit struct {
	Session   summary       `json:"session"`
	MessageID string        `json:"messageId"`
	Snippet   []snippetPart `json:"snippet"`
}

type found struct {
	link  *runnerLink
	query string
	days  dayRange
	hits  []hit
	err   error
}

type searchDue struct {
	query string
	days  dayRange
}

// searchAfter is how long typing pauses before a search goes to the runners.
const searchAfter = 200 * time.Millisecond

// dashboard lists every runner's sessions, what needs the person first.
type dashboard struct {
	links     []*runnerLink
	place     place
	runner    *runnerLink
	projectID string
	project   string
	days      dayRange

	search    textinput.Model
	searching bool
	hits      map[*runnerLink][]hit
	hitsFor   string

	// selected is the session the cursor is on, which stays on it as the list changes.
	selected string
	index    int
	scrolled scroller
	panel    panel
	notice   string
	// noticedAt is when each notice first showed.
	noticedAt map[string]time.Time
	// isPairing is while a pairing code is on its way to another runner.
	isPairing bool
	// reveals is set when the cursor moved, to scroll to it once the list is drawn.
	reveals bool
}

func newDashboard(links []*runnerLink) *dashboard {
	d := &dashboard{links: links, search: newInput("Search titles and messages"), hits: map[*runnerLink][]hit{}}
	return d
}

func entryID(e entry) string { return e.link.name + "\x00" + e.session.SessionID }

type section struct {
	name    string
	entries []entry
}

func (d *dashboard) query() string { return strings.TrimSpace(d.search.Value()) }

func (d *dashboard) includes(l *runnerLink, s summary, now time.Time) bool {
	if d.runner != nil && (d.runner != l || d.projectID != "" && s.ProjectID != d.projectID) {
		return false
	}
	if !d.days.includes(s.UpdatedAt, now) {
		return false
	}
	switch st := statusOf(s); d.place {
	case placeArchived:
		return s.Archived
	case placeNeedsYou:
		return !s.Archived && st.needsYou
	case placeWorking:
		return !s.Archived && s.State == "running"
	case placePinned:
		return !s.Archived && s.Pinned
	default:
		return !s.Archived || d.query() != ""
	}
}

// sections are the list, in the order it shows.
func (d *dashboard) sections(now time.Time) []section {
	if q := d.query(); q != "" {
		return d.results(strings.ToLower(q), now)
	}
	var all []entry
	for _, l := range d.links {
		for _, s := range l.sessions {
			if d.includes(l, s, now) {
				all = append(all, entry{link: l, session: s})
			}
		}
	}
	slices.SortFunc(all, func(a, b entry) int {
		if c := b.session.UpdatedAt.Compare(a.session.UpdatedAt); c != 0 {
			return c
		}
		return strings.Compare(a.session.SessionID, b.session.SessionID)
	})
	if d.place != placeAll {
		return byDay(all, now)
	}
	var asks, needs, working, pinned, rest []entry
	for _, e := range all {
		switch st := statusOf(e.session); {
		case st.asks:
			asks = append(asks, e)
		case st.needsYou:
			needs = append(needs, e)
		case e.session.State == "running":
			working = append(working, e)
		case e.session.Pinned:
			pinned = append(pinned, e)
		default:
			rest = append(rest, e)
		}
	}
	var out []section
	for _, s := range []section{{"Needs You", append(asks, needs...)}, {"Working", working}, {"Pinned", pinned}} {
		if len(s.entries) > 0 {
			out = append(out, s)
		}
	}
	return append(out, byDay(rest, now)...)
}

func byDay(entries []entry, now time.Time) []section {
	var out []section
	for _, e := range entries {
		name := dayName(e.session.UpdatedAt.Local(), now)
		if len(out) == 0 || out[len(out)-1].name != name {
			out = append(out, section{name: name})
		}
		out[len(out)-1].entries = append(out[len(out)-1].entries, e)
	}
	return out
}

func dayName(t, now time.Time) string {
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 12, 0, 0, 0, time.UTC) }
	switch days := int(day(now).Sub(day(t)).Hours() / 24); {
	case days <= 0:
		return "Today"
	case days == 1:
		return "Yesterday"
	case days < 7:
		return t.Format("Monday")
	case t.Year() == now.Year():
		return t.Format("Monday, January 2")
	}
	return t.Format("January 2, 2006")
}

// results are the sessions whose titles match, then those whose messages do. Runners' ranks don't
// compare, so each runner's best comes first, then each one's second best.
func (d *dashboard) results(query string, now time.Time) []section {
	words := strings.Fields(query)
	var titled []entry
	seen := map[string]bool{}
	for _, l := range d.links {
		for _, s := range l.sessions {
			text, all := strings.ToLower(s.title()+" "+s.Cwd.line()), true
			for _, w := range words {
				all = all && strings.Contains(text, w)
			}
			if all && d.includes(l, s, now) {
				titled = append(titled, entry{link: l, session: s})
			}
		}
	}
	slices.SortFunc(titled, func(a, b entry) int { return b.session.UpdatedAt.Compare(a.session.UpdatedAt) })
	for _, e := range titled {
		seen[entryID(e)] = true
	}
	var said []entry
	for rank := 0; ; rank++ {
		more := false
		for _, l := range d.links {
			if rank >= len(d.hits[l]) {
				continue
			}
			more = true
			h := d.hits[l][rank]
			s := h.Session
			if known, ok := l.sessions[s.SessionID]; ok {
				s = known
			}
			e := entry{l, s, h.Snippet, h.MessageID}
			if d.includes(l, s, now) && !seen[entryID(e)] {
				said = append(said, e)
			}
		}
		if !more {
			break
		}
	}
	var out []section
	if len(titled) > 0 {
		out = append(out, section{"Title or Folder", titled})
	}
	if len(said) > 0 {
		out = append(out, section{"Messages", said})
	}
	return out
}

func (d *dashboard) entries() []entry {
	var all []entry
	for _, s := range d.sections(time.Now()) {
		all = append(all, s.entries...)
	}
	return all
}

// settle keeps the cursor on its session, or near where it was once that's gone.
func (d *dashboard) settle(entries []entry) {
	for i, e := range entries {
		if entryID(e) == d.selected {
			d.index = i
			return
		}
	}
	d.index = min(max(d.index, 0), max(len(entries)-1, 0))
	if len(entries) > 0 {
		d.selected = entryID(entries[d.index])
	}
}

func (d *dashboard) current() (entry, bool) {
	entries := d.entries()
	d.settle(entries)
	if len(entries) == 0 {
		return entry{}, false
	}
	return entries[d.index], true
}

func (d *dashboard) move(by int) {
	entries := d.entries()
	d.settle(entries)
	if len(entries) > 0 {
		d.index = min(max(d.index+by, 0), len(entries)-1)
		d.selected = entryID(entries[d.index])
		d.reveals = true
	}
}

func (d *dashboard) toFirst() { d.selected, d.index, d.scrolled = "", 0, scroller{} }

type openSession struct {
	entry entry
}

func msgCmd(msg tea.Msg) tea.Cmd { return func() tea.Msg { return msg } }

func (d *dashboard) key(msg tea.KeyPressMsg) tea.Cmd {
	name := msg.String()
	if d.panel != nil {
		open := d.panel
		done, cmd := open.key(msg)
		if done && d.panel == open {
			d.panel = nil
		}
		return cmd
	}
	d.notice = ""
	switch name {
	case "up", "ctrl+p":
		d.move(-1)
		return nil
	case "down", "ctrl+n":
		d.move(1)
		return nil
	case "pgup":
		d.move(-10)
		return nil
	case "pgdown":
		d.move(10)
		return nil
	case "enter":
		if e, ok := d.current(); ok {
			return msgCmd(openSession{e})
		}
		return nil
	case "tab":
		d.goTo((d.place + 1) % place(len(placeNames)))
		return nil
	case "shift+tab":
		d.goTo((d.place + place(len(placeNames)) - 1) % place(len(placeNames)))
		return nil
	case "esc":
		switch {
		case d.searching || d.query() != "":
			d.searching = false
			d.search.SetValue("")
			d.hits, d.hitsFor = map[*runnerLink][]hit{}, ""
			d.toFirst()
		case d.days.kind != anyDay:
			d.days = dayRange{}
			d.toFirst()
		case d.runner != nil:
			d.narrow(nil, project{})
		}
		return nil
	}
	if d.searching {
		return d.edit(msg)
	}
	switch name {
	case "/", "ctrl+f":
		d.searching = true
	case "k":
		d.move(-1)
	case "j":
		d.move(1)
	case "g", "home":
		d.toFirst()
	case "G", "end":
		d.move(1 << 30)
	case "1", "2", "3", "4", "5":
		d.goTo(place(name[0] - '1'))
	case "f":
		d.pickNarrowing()
	case "t":
		d.pickDays()
	case "s", ",":
		return msgCmd(settingsWanted{link: d.runner})
	case "w":
		d.panel = &noticeList{of: d}
	case "n":
		return msgCmd(newSessionWanted{})
	case "c":
		d.askForCode()
	default:
		if e, ok := d.current(); ok {
			return d.organize(name, e)
		}
	}
	return nil
}

func (d *dashboard) goTo(p place) {
	d.place = p
	d.toFirst()
}

func (d *dashboard) paste(text string) tea.Cmd {
	if d.panel != nil {
		return d.panel.paste(text)
	}
	if d.searching {
		return d.edit(tea.PasteMsg{Content: text})
	}
	return nil
}

func (d *dashboard) edit(msg tea.Msg) tea.Cmd {
	before := d.query()
	var cmd tea.Cmd
	d.search, cmd = d.search.Update(msg)
	query := d.query()
	if query == before {
		return cmd
	}
	d.toFirst()
	if query == "" {
		d.hits, d.hitsFor = map[*runnerLink][]hit{}, ""
		return cmd
	}
	return tea.Batch(cmd, tea.Tick(searchAfter, func(time.Time) tea.Msg { return searchDue{query, d.days} }))
}

// askAgain searches again once the days to search in changed.
func (d *dashboard) askAgain() tea.Cmd {
	if d.query() == "" {
		return nil
	}
	return msgCmd(searchDue{d.query(), d.days})
}

// ask sends a search to every runner, once typing has paused on it.
func (d *dashboard) ask(msg searchDue) tea.Cmd {
	if msg.query != d.query() || msg.days != d.days {
		return nil
	}
	params := map[string]any{"query": msg.query}
	if msg.days.kind != anyDay {
		params["since"], params["until"] = msg.days.interval(time.Now())
	}
	var cmds []tea.Cmd
	for _, l := range d.links {
		if l.client == nil || d.runner != nil && d.runner != l {
			continue
		}
		type page struct {
			Hits []hit `json:"hits"`
		}
		cmds = append(cmds, call(l.client, "sessions/search", params, func(p page, err error) tea.Msg {
			return found{l, msg.query, msg.days, p.Hits, err}
		}))
	}
	return tea.Batch(cmds...)
}

func (d *dashboard) took(msg found) {
	if msg.query != d.query() || msg.days != d.days {
		return
	}
	if d.hitsFor != msg.query {
		d.hits, d.hitsFor = map[*runnerLink][]hit{}, msg.query
	}
	if msg.err != nil {
		d.notice = msg.link.name + " couldn’t search: " + errorText(msg.err)
		return
	}
	d.hits[msg.link] = msg.hits
}

func (d *dashboard) narrow(l *runnerLink, p project) {
	d.runner, d.projectID, d.project = l, p.ProjectID, p.Name.line()
	d.toFirst()
}

func (d *dashboard) pickNarrowing() {
	rows := []pickerRow{{title: "Every runner", marked: d.runner == nil, pick: func() tea.Cmd { d.narrow(nil, project{}); return nil }}}
	for _, l := range d.links {
		rows = append(rows, pickerRow{title: l.name, detail: "runner", marked: d.runner == l && d.projectID == "", pick: func() tea.Cmd {
			d.narrow(l, project{})
			return nil
		}})
	}
	for _, l := range d.links {
		for _, p := range recentFirst(l) {
			rows = append(rows, pickerRow{
				title: p.Name.line(), detail: d.at(l, clean(p.Path).line()), marked: d.projectID == p.ProjectID && d.runner == l,
				pick: func() tea.Cmd { d.narrow(l, p); return nil },
			})
		}
	}
	d.panel = newPicker("Show", "runner or project", rows)
}

// recentFirst are a runner's projects: its favorites in their order, then the latest used.
func recentFirst(l *runnerLink) []project {
	latest := map[string]time.Time{}
	for _, s := range l.sessions {
		if s.UpdatedAt.After(latest[s.ProjectID]) {
			latest[s.ProjectID] = s.UpdatedAt
		}
	}
	all := slices.Clone(l.projects)
	slices.SortStableFunc(all, func(a, b project) int {
		switch {
		case a.Favorite && b.Favorite:
			return 0
		case a.Favorite:
			return -1
		case b.Favorite:
			return 1
		}
		return latest[b.ProjectID].Compare(latest[a.ProjectID])
	})
	return all
}

// at names a path with its runner, when there's more than one.
func (d *dashboard) at(l *runnerLink, path string) string {
	if len(d.links) == 1 {
		return path
	}
	return nameWith(l, path)
}

func nameWith(l *runnerLink, path string) string {
	if path == "" {
		return l.name
	}
	return l.name + " · " + path
}

// draftPlace is where a new session starts, as far as what's shown says.
func (d *dashboard) draftPlace() draftPlace {
	p := draftPlace{link: d.runner}
	if d.runner != nil && d.projectID != "" {
		for _, each := range d.runner.projects {
			if each.ProjectID == d.projectID {
				p.folder = each.Path
			}
		}
	}
	return p
}

type pairWith struct{ code string }

// askForCode pairs the app, and so this, with another runner.
func (d *dashboard) askForCode() {
	d.panel = newCodePrompt()
}

func newCodePrompt() *textPrompt {
	return &textPrompt{
		title: "Pair with another computer’s runner. Paste the code it shows after trestle pair, or from the app there.",
		input: newInput("trestle-pair-1.…"),
		enter: func(text string) tea.Cmd { return msgCmd(pairWith{text}) },
	}
}

type organized struct{ err error }

func (d *dashboard) organize(key string, e entry) tea.Cmd {
	send := func(method string, params map[string]any) tea.Cmd {
		params["sessionId"] = e.session.SessionID
		return call(e.link.client, method, params, func(_ struct{}, err error) tea.Msg { return organized{err} })
	}
	title := "“" + cut(e.session.title(), 60) + "”"
	switch key {
	case "p":
		return send("session/organize", map[string]any{"pinned": !e.session.Pinned})
	case "u":
		return send("session/organize", map[string]any{"read": e.session.Unread})
	case "a":
		return send("session/organize", map[string]any{"archived": !e.session.Archived})
	case "r":
		if e.session.ImportedFrom != "" {
			d.notice = "An imported session keeps the title it came with."
			return nil
		}
		prompt := &textPrompt{title: "Rename " + title, input: newInput(""), enter: func(text string) tea.Cmd {
			return send("session/setTitle", map[string]any{"title": text})
		}}
		prompt.input.SetValue(e.session.Title.line())
		d.panel = prompt
	case "d", "delete":
		warning := "This deletes the harness’s own transcript, and can’t be undone."
		if e.session.ImportedFrom != "" {
			warning = "This deletes the copy Trestle imported, and nothing where it came from."
		}
		d.panel = &confirmation{
			question: "Delete " + title + "? " + warning,
			yes:      func() tea.Cmd { return send("session/delete", map[string]any{}) },
		}
	}
	return nil
}

func (d *dashboard) hints() string {
	switch {
	case d.panel != nil:
		return d.panel.hints()
	case d.searching:
		return "⏎ open · ↑↓ choose · Esc done"
	}
	hints := "⏎ open · n new · / search · Tab filter · f runner or project · t days · "
	if len(d.notices(time.Now())) > 0 {
		hints += "w notices · "
	}
	return hints + "s settings · ? help"
}

// widestList keeps a session's details near its title in a wide terminal.
const widestList = 120

func (d *dashboard) draw(width, height int, now time.Time) block {
	column := min(width, widestList+boxWidth)
	margin := (width - column) / 2
	inside := column - boxWidth

	var filters buttons
	for i, name := range placeNames {
		filters.add(tabFor(name, place(i) == d.place), func() tea.Cmd { d.goTo(place(i)); return nil })
	}
	head := filters.done()
	right := d.corner(inside-ansi.StringWidth(head.rows[0])-2, now)
	room := inside - ansi.StringWidth(right.rows[0])
	head.take(right, room, 0)
	head.rows[0] = spread(head.rows[0], right.rows[0], inside)
	head.add("")
	fixed := len(head.rows)
	if d.searching || d.query() != "" {
		d.search.SetWidth(max(inside-4, 10))
		if d.searching {
			d.search.Focus()
		} else {
			d.search.Blur()
		}
		head.add(accent.Render("/") + " " + d.search.View())
	}
	if used := d.filtersInUse(now); used != nil {
		head.stack(*used)
	}
	if d.isPairing {
		head.add(dim.Render("Pairing…"))
	}
	if d.notice != "" {
		head.add(rowTexts(words(red, d.notice, inside))...)
	}
	if len(head.rows) > fixed {
		head.add("")
	}

	var foot block
	if d.panel != nil {
		foot = d.panel.view(inside, max(height/2, 6)).boxed(column, roleAccent)
	}
	out := head.movedRight(margin + 2)
	out.stack(d.list(width, margin, inside, max(height-len(head.rows)-len(foot.rows), 1), now))
	out.stack(foot.movedRight(margin))
	return out
}

// corner has the notices, when there are any, and the runners.
func (d *dashboard) corner(width int, now time.Time) block {
	var out buttons
	if n := len(d.notices(now)); n > 0 {
		text := counted(n, "notice", "notices")
		if width < 40 {
			text = strconv.Itoa(n)
		}
		drawn := markedButton(yellow.Bold(true).Render("!"), text)
		out.add(drawn, func() tea.Cmd { d.panel = &noticeList{of: d}; return nil })
		width -= ansi.StringWidth(drawn) + 1
	}
	out.add(d.runnerButton(width), func() tea.Cmd { d.pickNarrowing(); return nil })
	return out.done()
}

// filtersInUse are the filters that leave sessions out of the list, each with a way to clear it.
func (d *dashboard) filtersInUse(now time.Time) *block {
	var out buttons
	out.text = dim.Render("Only")
	if d.runner != nil {
		name := d.runner.name
		if d.projectID != "" {
			name = d.project + " on " + name
		}
		out.add(button(name+" ✕"), func() tea.Cmd { d.narrow(nil, project{}); return nil })
	}
	if d.days.kind != anyDay {
		out.add(button(d.days.title(now)+" ✕"), func() tea.Cmd { return d.showDays(dayRange{}) })
	}
	switch len(out.presses) {
	case 0:
		return nil
	case 1:
		out.text += dim.Render("  Esc clears it")
	default:
		out.text += dim.Render("  Esc clears the last")
	}
	b := out.done()
	return &b
}

func (d *dashboard) runnerStates() string {
	var out []string
	for _, l := range d.links {
		mark := dim.Render("●")
		switch {
		case l.client == nil && l.err != nil:
			mark = red.Render("○")
		case l.client == nil:
			mark = dim.Render("○")
		}
		out = append(out, mark+" "+l.name)
	}
	return strings.Join(out, "  ")
}

// runnerButton shows the runners, and picks the one or the project to show only.
func (d *dashboard) runnerButton(width int) string {
	text := d.runnerStates()
	if ansi.StringWidth(text)+6 > width {
		text = counted(len(d.links), "runner", "runners")
	}
	fill := fillButton
	if d.runner != nil {
		fill = fillChosen
	}
	return chip(plain, fill, " "+text+" ▾ ")
}

// list draws the sessions. Its bar is in the terminal's last column.
func (d *dashboard) list(width, margin, inside, height int, now time.Time) block {
	sections := d.sections(now)
	var entries []entry
	for _, s := range sections {
		entries = append(entries, s.entries...)
	}
	d.settle(entries)

	var rows []row
	var presses []press
	i := 0
	for n, s := range sections {
		if n > 0 {
			rows = append(rows, row{})
		}
		header := len(rows)
		rows = append(rows, textRow("  "+dim.Bold(true).Render(s.name)))
		for j, e := range s.entries {
			from, chosen := len(rows), i == d.index
			rows = append(rows, d.row(e, chosen, inside, now)...)
			presses = append(presses, press{y: from, width: inside, height: len(rows) - from, do: func() tea.Cmd {
				d.selected = entryID(e)
				return msgCmd(openSession{e})
			}})
			if chosen && d.reveals {
				if j == 0 {
					from = header
				}
				d.scrolled.reveal(from, len(rows))
			}
			i++
		}
	}
	d.reveals = false
	if len(entries) == 0 {
		rows = []row{textRow("  " + dim.Render(d.emptyText()))}
	}
	out := d.scrolled.scrolling("sessions", prefixed(rows, strings.Repeat(" ", margin+2), strings.Repeat(" ", margin+2)), width, height)
	for _, p := range presses {
		top := max(p.y-d.scrolled.top, 0)
		if end := min(p.y+p.height-d.scrolled.top, height); end > top {
			out.presses = append(out.presses, press{margin + 2, top, p.width, end - top, p.do})
		}
	}
	return out
}

func (d *dashboard) emptyText() string {
	connecting := slices.ContainsFunc(d.links, func(l *runnerLink) bool { return l.client == nil && l.err == nil })
	switch {
	case connecting:
		return "Connecting…"
	case !slices.ContainsFunc(d.links, func(l *runnerLink) bool { return l.client != nil }):
		return "No runner is connected. Press w to see why."
	case d.query() != "":
		return "Nothing found."
	case d.place == placeNeedsYou:
		return "Nothing needs you."
	case d.days.kind != anyDay:
		return "No sessions from then. Esc shows every day."
	}
	return "No sessions here. Press n to start one."
}

func (d *dashboard) row(e entry, chosen bool, width int, now time.Time) []row {
	st := statusOf(e.session)
	var facts []string
	if e.session.Pinned && d.place != placePinned {
		facts = append(facts, "Pinned")
	}
	if e.session.Archived && d.place != placeArchived {
		facts = append(facts, "Archived")
	}
	if e.session.ImportedFrom != "" {
		facts = append(facts, "Imported from "+e.session.ImportedFrom.line())
	}
	where := path.Base(e.session.Cwd.line())
	if len(d.links) > 1 {
		where += " on " + e.link.name
	}
	right := dim.Render(strings.Join(append(facts, where, when(e.session.UpdatedAt.Local(), now)), " · "))
	if st.name != "" {
		right = st.style.Render(st.name) + dim.Render(" · ") + right
	}
	title := e.session.title()
	if st.needsYou {
		title = bold.Render(title)
	}
	rows := []row{listRow(st.style.Render(st.mark)+" "+title, right, width, chosen)}
	if len(e.snippet) > 0 {
		var text strings.Builder
		for _, p := range e.snippet {
			style := dim
			if p.Match {
				style = bold
			}
			text.WriteString(style.Render(strings.ReplaceAll(string(p.Text), "\n", " ")))
		}
		rows = append(rows, listRow("  "+cut(text.String(), width-2*rowPadding-2), "", width, chosen))
	}
	return rows
}

func when(t, now time.Time) string {
	if dayName(t, now) == "Today" {
		return t.Format("15:04")
	}
	if t.Year() == now.Year() {
		return t.Format("Jan 2")
	}
	return t.Format("Jan 2006")
}

type sessionsChanged struct {
	Changed []summary `json:"changed"`
	Removed []string  `json:"removed"`
}

// changed takes the session list's news.
func (d *dashboard) changed(l *runnerLink, n client.Notification) {
	var p struct {
		sessionsChanged
		Projects []project `json:"projects"`
		Line     *line     `json:"line"`
	}
	if json.Unmarshal(n.Params, &p) != nil {
		return
	}
	switch n.Method {
	case "sessions/changed":
		for _, s := range p.Changed {
			l.sessions[s.SessionID] = s
		}
		for _, id := range p.Removed {
			delete(l.sessions, id)
		}
	case "projects/changed":
		l.projects = p.Projects
	case "line/changed":
		if p.Line == nil {
			return
		}
		for i := range l.lines {
			if l.lines[i].LineID == p.Line.LineID {
				l.lines[i] = *p.Line
			}
		}
	}
}
