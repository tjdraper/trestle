package tui

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/tjdraper/trestle/Runner/internal/client"
)

// app is the whole TUI: the dashboard, and the sessions open beside it.
type app struct {
	ctx  context.Context
	env  Env
	news chan tea.Msg

	links     []*runnerLink
	dashboard *dashboard
	open      []*session
	// showing is the open session on screen, or nil for the dashboard.
	showing *session

	// lineForms are forms outside any session, such as an MCP server's login, answered from the
	// dashboard.
	lineForms []lineForm

	// lock covers everything until a person proves they're there, or is nil.
	lock *lockScreen
	// usedAt is when a person last did something here.
	usedAt time.Time

	width, height int
	// focused is whether the terminal's window is the one in use, so a session behind another
	// window isn't marked read.
	focused bool
	help    bool
	// helpFrom is the first row of the help on screen, when it's taller than the terminal.
	helpFrom int
	tabs     []tabSpan
}

type lineForm struct {
	link *runnerLink
	form *formRequestPanel
}

// tabSpan is where a tab was last drawn, for the mouse.
type tabSpan struct {
	from, to int
	session  *session
}

type tick time.Time

func newApp(ctx context.Context, env Env) *app {
	links := env.links(nil, nil)
	a := &app{ctx: ctx, env: env, news: make(chan tea.Msg), focused: true, width: 80, height: 24, lock: newLockScreen(env.Keys)}
	links[0].send = a.news
	a.links, a.dashboard = links, newDashboard(links)
	return a
}

func (a *app) Init() tea.Cmd { return tea.Batch(a.next(), everySecond()) }

// next waits for what the runners send. Update asks again after each.
func (a *app) next() tea.Cmd {
	return func() tea.Msg {
		select {
		case msg := <-a.news:
			return fromRunner{msg}
		case <-a.ctx.Done():
			return nil
		}
	}
}

type fromRunner struct{ msg tea.Msg }

func everySecond() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tick(t) })
}

func (a *app) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg, tea.PasteMsg, tea.MouseClickMsg, tea.MouseWheelMsg:
		a.usedAt = time.Now()
		if a.lock != nil {
			return a, a.lock.input(msg)
		}
	case unlocked:
		a.unlock(msg)
		return a, nil
	}
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case fromRunner:
		cmd = tea.Batch(a.fromRunner(msg.msg), a.next())
	case tick:
		cmd = everySecond()
		if a.lock == nil && time.Since(a.usedAt) > lockAfter {
			a.lockNow()
		}
	case tea.WindowSizeMsg:
		a.width, a.height = msg.Width, msg.Height
	case tea.FocusMsg:
		a.focused = true
	case tea.BlurMsg:
		a.focused = false
	case tea.KeyPressMsg:
		cmd = a.key(msg)
	case tea.PasteMsg:
		switch {
		case a.help:
		case a.showing != nil:
			cmd = a.showing.paste(msg.Content)
		case len(a.lineForms) > 0:
			a.lineForms[0].form.paste(msg.Content)
		default:
			cmd = a.dashboard.paste(msg.Content)
		}
	case tea.MouseWheelMsg:
		cmd = a.wheel(msg)
	case tea.MouseClickMsg:
		cmd = a.click(msg)
	default:
		cmd = a.result(msg)
	}
	return a, tea.Batch(cmd, a.updateReading())
}

// updateReading marks only the session on screen, in the window in use, as being read.
func (a *app) updateReading() tea.Cmd {
	var cmds []tea.Cmd
	for _, s := range a.open {
		cmds = append(cmds, s.setReading(s == a.showing && a.focused && a.lock == nil))
	}
	return tea.Batch(cmds...)
}

func (a *app) fromRunner(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case linkUp:
		l := msg.link
		if msg.run != l.run {
			return nil
		}
		l.client, l.err, l.lines, l.projects = msg.client, nil, msg.lines, msg.projects
		r := msg.client.Runner()
		if name := clean(r.Name).line(); name != "" {
			l.name = name
		}
		if r.KeyHash != "" {
			l.keyHash = r.KeyHash
		}
		l.sessions = map[string]summary{}
		for _, s := range msg.sessions {
			l.sessions[s.SessionID] = s
		}
		a.dropForms(func(f lineForm) bool { return f.link == l })
		for _, f := range msg.forms {
			a.addForm(l, f)
		}
		var cmds []tea.Cmd
		for _, s := range a.open {
			if s.link == l {
				cmds = append(cmds, s.open())
			}
		}
		return tea.Batch(cmds...)
	case linkDown:
		if msg.run != msg.link.run {
			return nil
		}
		msg.link.client, msg.link.err, msg.link.gaveUp = nil, msg.err, msg.gaveUp
		for _, s := range a.open {
			if s.link == msg.link {
				s.disconnected()
			}
		}
	case linkNews:
		if msg.run != msg.link.run {
			return nil
		}
		return a.linkNews(msg)
	}
	return nil
}

func (a *app) linkNews(msg linkNews) tea.Cmd {
	bySession := map[string][]client.Notification{}
	for _, n := range msg.list {
		switch n.Method {
		case "sessions/changed", "projects/changed", "line/changed":
			a.dashboard.changed(msg.link, n)
			continue
		}
		p := readNews(n)
		switch {
		case p.SessionID != "":
			bySession[p.SessionID] = append(bySession[p.SessionID], n)
		case n.Method == "form/requested":
			a.addForm(msg.link, p)
		case n.Method == "form/resolved":
			a.dropForms(func(f lineForm) bool { return f.form.formID == p.FormID })
		}
	}
	for _, s := range a.open {
		if s.link != msg.link {
			continue
		}
		if list := bySession[s.id]; len(list) > 0 {
			s.apply(list)
		}
		if known, ok := s.link.sessions[s.id]; ok {
			s.summary = known
		}
	}
	return nil
}

func (a *app) addForm(l *runnerLink, p sessionNews) {
	if !slices.ContainsFunc(a.lineForms, func(f lineForm) bool { return f.form.formID == p.FormID }) {
		a.lineForms = append(a.lineForms, lineForm{l, newFormPanel(p.FormID, p.Request)})
	}
}

func (a *app) dropForms(match func(lineForm) bool) {
	a.lineForms = slices.DeleteFunc(a.lineForms, match)
}

// result takes the answers to requests.
func (a *app) result(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case pairWith:
		return a.pair(msg.code)
	case paired:
		return a.tookPairing(msg)
	case openSession:
		return a.show(msg.entry)
	case foldersListed:
		msg.take()
	case searchDue:
		return a.dashboard.ask(msg)
	case found:
		a.dashboard.took(msg)
	case organized:
		if msg.err != nil {
			a.dashboard.notice = "That didn’t work: " + errorText(msg.err)
		}
	case sessionStarted:
		if msg.err != nil {
			a.dashboard.notice = "Couldn’t start the session: " + errorText(msg.err)
			return nil
		}
		s := newSession(msg.link, msg.answer.Session)
		// Starting a session also follows it, open to send to. Opening it again gets the events
		// that came before this did.
		s.openInLine = true
		a.open = append(a.open, s)
		a.showing = s
		s.reading = a.focused
		return s.open()
	case sessionOpened:
		return msg.session.opened(msg)
	case earlierLoaded:
		return msg.session.tookEarlier(msg)
	case promptSent:
		msg.session.sent(msg)
	case optionSet:
		msg.session.optionWasSet(msg)
	case tookOver:
		msg.session.openInLine = true
	case sessionFailed:
		if msg.what != "" {
			msg.session.say(msg.what+": "+errorText(msg.err), true)
		}
	case answered:
		for _, s := range a.open {
			s.answered(msg)
		}
		a.formAnswered(msg)
	}
	return nil
}

func (a *app) formAnswered(msg answered) {
	for _, f := range a.lineForms {
		if f.form.formID != msg.id {
			continue
		}
		if msg.err == nil {
			a.dropForms(func(other lineForm) bool { return other == f })
			return
		}
		text, isProblem := answerProblem(msg.err)
		a.dashboard.notice = text
		if isProblem {
			f.form.sent, f.form.action = false, ""
		} else {
			a.dropForms(func(other lineForm) bool { return other == f })
		}
		return
	}
}

// show opens a session, or goes to it when it's already open.
func (a *app) show(e entry) tea.Cmd {
	for _, s := range a.open {
		if s.link == e.link && s.id == e.session.SessionID {
			a.showing = s
			if e.messageID != "" {
				s.lookFor = e.messageID
				return s.look()
			}
			return nil
		}
	}
	s := newSession(e.link, e.session)
	s.lookFor, s.reading = e.messageID, a.focused
	a.open = append(a.open, s)
	a.showing = s
	return s.open()
}

func (a *app) close(s *session) tea.Cmd {
	i := slices.Index(a.open, s)
	a.open = slices.Delete(a.open, i, i+1)
	a.showing = nil
	if s.link.client == nil {
		return nil
	}
	return s.request("session/unfollow", "", nil)
}

// step goes to the next open session, or the one before, passing through the dashboard.
func (a *app) step(by int) {
	i := slices.Index(a.open, a.showing) + 1
	n := len(a.open) + 1
	if i = (i + by + n) % n; i == 0 {
		a.showing = nil
	} else {
		a.showing = a.open[i-1]
	}
}

func (a *app) key(msg tea.KeyPressMsg) tea.Cmd {
	name := msg.String()
	if a.help {
		switch name {
		case "down", "j", "pgdown":
			a.helpFrom++
			return nil
		case "up", "k", "pgup":
			a.helpFrom = max(a.helpFrom-1, 0)
			return nil
		}
		a.help, a.helpFrom = false, 0
		if name != "ctrl+c" {
			return nil
		}
	}
	switch name {
	case "ctrl+c":
		if s := a.showing; s != nil && s.panel == nil && s.focus == onComposer && !s.prompt.isEmpty() {
			s.prompt.clear()
			return nil
		}
		return tea.Quit
	case "ctrl+g":
		a.help = true
		return nil
	case "ctrl+z":
		return tea.Suspend
	case "ctrl+l":
		a.lockNow()
		return nil
	}
	if n, ok := strings.CutPrefix(name, "alt+"); ok {
		if i, err := strconv.Atoi(n); err == nil {
			switch {
			case i == 0:
				a.showing = nil
			case i <= len(a.open):
				a.showing = a.open[i-1]
			}
			return nil
		}
	}

	if s := a.showing; s != nil {
		if s.panel == nil {
			switch name {
			case "ctrl+o":
				a.showing = nil
				return nil
			case "ctrl+n", "ctrl+pgdown":
				a.step(1)
				return nil
			case "ctrl+p", "ctrl+pgup":
				a.step(-1)
				return nil
			case "ctrl+x":
				return a.close(s)
			}
		}
		return s.key(msg)
	}

	if len(a.lineForms) > 0 && a.dashboard.panel == nil {
		f := a.lineForms[0]
		return f.form.key(f.link.client, msg)
	}
	if a.dashboard.panel == nil {
		switch {
		case name == "ctrl+pgdown":
			a.step(1)
			return nil
		case name == "ctrl+pgup":
			a.step(-1)
			return nil
		case name == "ctrl+o" && len(a.open) > 0:
			a.showing = a.open[len(a.open)-1]
			return nil
		case name == "q" && !a.dashboard.searching:
			return tea.Quit
		case name == "?" && !a.dashboard.searching:
			a.help = true
			return nil
		}
	}
	return a.dashboard.key(msg)
}

// bodyTop is the screen row under the tabs, where the dashboard or session starts.
const bodyTop = 2

// wheelRows is how far one step of the mouse wheel scrolls.
const wheelRows = 3

func (a *app) wheel(msg tea.MouseWheelMsg) tea.Cmd {
	by := wheelRows
	switch msg.Button {
	case tea.MouseWheelUp:
		by = -wheelRows
	case tea.MouseWheelDown:
	default:
		return nil
	}
	if a.showing != nil {
		return a.showing.scroll(by)
	}
	a.dashboard.move(by / wheelRows)
	return nil
}

func (a *app) click(msg tea.MouseClickMsg) tea.Cmd {
	if msg.Button != tea.MouseLeft || a.help {
		return nil
	}
	if msg.Y == 0 {
		for _, t := range a.tabs {
			if msg.X >= t.from && msg.X < t.to {
				a.showing = t.session
			}
		}
		return nil
	}
	if a.showing == nil && a.dashboard.panel == nil && len(a.lineForms) == 0 {
		if e, ok := a.dashboard.clickable[msg.Y-bodyTop]; ok {
			a.dashboard.selected = entryID(e)
			return a.show(e)
		}
	}
	return nil
}

func (a *app) tabBar() string {
	a.tabs = nil
	at := 0
	var out strings.Builder
	add := func(s *session, text string, chosen bool) {
		style := button
		if chosen {
			style = chosenButton
		}
		drawn := style.Render(text)
		width := ansi.StringWidth(drawn)
		a.tabs = append(a.tabs, tabSpan{at, at + width, s})
		out.WriteString(drawn + " ")
		at += width + 1
	}
	add(nil, "Trestle", a.showing == nil)
	// Each tab gets a fair share of the row, so every open session shows.
	share := 30
	if n := len(a.open); n > 0 {
		share = max(min((a.width-10)/n-8, 30), 3)
	}
	for i, s := range a.open {
		live := s.summary
		live.State, live.Error = s.state, s.failure
		mark := ""
		if st := statusOf(live); st.name != "" && s != a.showing {
			mark = st.mark + " "
		}
		add(s, strconv.Itoa(i+1)+" "+mark+cut(s.summary.title(), share), s == a.showing)
	}
	return padded(out.String(), a.width)
}

func (a *app) View() tea.View {
	if a.lock != nil {
		v := tea.NewView(a.lock.view(a.width, a.height))
		v.AltScreen, v.ReportFocus, v.WindowTitle = true, true, "Trestle"
		return v
	}
	height := max(a.height-bodyTop-1, 5)
	var body []string
	hints := ""
	switch {
	case a.help:
		body, hints = helpText(), "any key closes this"
		if over := len(body) - height; over > 0 {
			a.helpFrom = min(a.helpFrom, over)
			body, hints = body[a.helpFrom:], "↑↓ scroll · any other key closes this"
		}
	case a.showing != nil:
		body, hints = a.showing.render(a.width, height), a.showing.hints()
	case len(a.lineForms) > 0:
		f := a.lineForms[0]
		text := yellow.Bold(true).Render("A form from "+f.link.name) + "\n" + f.form.view(a.width-4, max(height/2, 8))
		foot := strings.Split(boxed(text, a.width, true), "\n")
		body = append(a.dashboard.render(a.width, max(height-len(foot), 3), time.Now()), foot...)
		hints = f.form.hints()
	default:
		body, hints = a.dashboard.render(a.width, height, time.Now()), a.dashboard.hints()
	}
	for len(body) < height {
		body = append(body, "")
	}
	rows := append([]string{a.tabBar(), ""}, body[:height]...)
	rows = append(rows, faint.Render(cut(" "+hints, a.width)))

	v := tea.NewView(strings.Join(rows, "\n"))
	v.AltScreen, v.ReportFocus, v.MouseMode = true, true, tea.MouseModeCellMotion
	v.WindowTitle = "Trestle"
	if a.showing != nil {
		v.WindowTitle = a.showing.summary.title()
	}
	return v
}
