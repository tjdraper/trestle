package tui

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/tjdraper/trestle/Runner/internal/client"
)

// app is the whole TUI: the dashboard, and the sessions open beside it.
type app struct {
	ctx  context.Context
	env  Env
	news chan tea.Msg

	links     []*runnerLink
	dashboard *dashboard
	// settings are in place of the list of sessions while they're open, or nil.
	settings *settingsPage
	open     []*session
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
	// helped is how far the help is scrolled, when it's taller than the terminal.
	helped scroller

	theme theme
	// around is what every session's transcript draws with.
	around *around
	// pictures are where they were last drawn, and drawsMore whether a frame for the rest of one is on
	// its way.
	pictures  []placedPicture
	drawsMore bool
	// panes and presses are what the mouse can act on, where they were last drawn.
	panes     []*pane
	presses   []press
	pointer   pointer
	selection *selection
	// shape is the mouse pointer's, as the terminal was last told.
	shape string
	// said is a passing word on the last row, until saidUntil.
	said      string
	saidUntil time.Time
	ticks     int

	// notifies is whether the terminal shows notifications, and alerted what each one sent is about.
	notifies bool
	alerted  map[string]alert
	tabs     *tabKeeper
}

type lineForm struct {
	link *runnerLink
	form *formRequestPanel
}

type tick time.Time

func newApp(ctx context.Context, env Env) *app {
	links := env.links(nil, nil)
	a := &app{ctx: ctx, env: env, news: make(chan tea.Msg), focused: true, width: 80, height: 24, lock: newLockScreen(env.Keys), alerted: map[string]alert{}, tabs: newTabKeeper(env.Tabs)}
	links[0].send = a.news
	a.links, a.dashboard = links, newDashboard(links)
	a.around = &around{env: &a.env, trusted: readTrustedImages(env.TrustedImages), describeLink: a.describeLink}
	return a
}

func (a *app) Init() tea.Cmd {
	return tea.Batch(a.next(), everySecond(), askForColors(), tea.RequestTerminalVersion)
}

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

// colorsEvery is how many seconds pass before the terminal is asked for its colors again.
const colorsEvery = 3

// settingsEvery is how many seconds pass before the settings on screen are asked for again, since a
// runner says nothing when a device is seen or revoked elsewhere.
const settingsEvery = 15

func (a *app) flash(text string) { a.said, a.saidUntil = text, time.Now().Add(3*time.Second) }

func (a *app) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if a.theme.take(msg) {
		return a, nil
	}
	if _, ok := msg.(tea.TerminalVersionMsg); ok {
		// Apple's Terminal, which gives no version, could print the questions this asks.
		return a, tea.Batch(a.theme.askForTrueColor(), tea.RequestImageSupport, tea.RequestNotificationSupport)
	}
	switch msg := msg.(type) {
	case tea.KeyPressMsg, tea.PasteMsg, tea.MouseClickMsg, tea.MouseWheelMsg:
		a.usedAt = time.Now()
		if a.lock != nil {
			return a, a.lock.input(msg)
		}
		a.went(msg)
	case tea.MouseMotionMsg, tea.MouseReleaseMsg, edgeTick:
		if a.lock != nil {
			a.pointer = pointer{}
			return a, nil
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
		if a.lock != nil {
			cmd = tea.Batch(cmd, a.setPointer(""))
		}
		if a.ticks++; a.ticks%colorsEvery == 0 {
			cmd = tea.Batch(cmd, askForColors())
		}
		if a.said != "" && time.Now().After(a.saidUntil) {
			a.said = ""
		}
		if a.lock == nil && time.Since(a.usedAt) > lockAfter {
			a.lockNow()
		}
		a.keepTabs()
		cmd = tea.Batch(cmd, a.tellInUse())
		if a.settings != nil && a.showing == nil && a.lock == nil && a.ticks%settingsEvery == 0 {
			cmd = tea.Batch(cmd, a.settings.reload())
		}
	case tea.WindowSizeMsg:
		a.width, a.height = msg.Width, msg.Height
		a.deselect()
	case tea.FocusMsg:
		a.focused = true
		cmd = askForColors()
	case tea.BlurMsg:
		a.focused = false
	case tea.KeyPressMsg:
		selected := a.selectedText()
		a.deselect()
		if selected != "" && msg.String() == "ctrl+c" {
			cmd = a.copy(selected)
		} else {
			cmd = a.key(msg)
		}
	case tea.PasteMsg:
		switch {
		case a.help:
		case a.showing != nil:
			cmd = a.showing.paste(msg.Content)
		case a.settings != nil:
			cmd = a.settings.paste(msg.Content)
		case len(a.lineForms) > 0:
			a.lineForms[0].form.paste(msg.Content)
		default:
			cmd = a.dashboard.paste(msg.Content)
		}
	case tea.MouseWheelMsg:
		cmd = a.wheel(msg)
	case tea.MouseClickMsg:
		cmd = a.pressed(msg)
	case tea.MouseMotionMsg:
		cmd = tea.Batch(a.dragged(msg), a.shapePointer(msg.X, msg.Y))
	case tea.MouseReleaseMsg:
		cmd = a.released(msg)
	case edgeTick:
		cmd = a.pastEdge()
	case tea.ImageSupportMsg:
		a.around.images = msg
	case tea.NotificationSupportMsg:
		a.notifies = msg.Supported
	case tea.NotificationClickedMsg:
		cmd = a.choseAlert(msg.ID)
	default:
		cmd = a.result(msg)
	}
	for _, s := range a.open {
		s.view.elements.around = a.around
		if s.draft != nil {
			s.settleDraft()
		}
	}
	return a, tea.Batch(cmd, a.updateReading(), a.tendPictures())
}

func (a *app) tendPictures() tea.Cmd {
	if a.showing == nil || a.lock != nil {
		return nil
	}
	return a.showing.tendPictures()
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
	case moreStrips:
		a.drawsMore = false
	case linkUp:
		l := msg.link
		if msg.run != l.run {
			return nil
		}
		l.client, l.err, l.lines, l.projects, l.pairingFailures = msg.client, nil, msg.lines, msg.projects, msg.failures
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
		a.openWaiting(l, true)
		cmds := []tea.Cmd{a.tellInUse()}
		if a.settings != nil && a.settings.link == l {
			cmds = append(cmds, a.settings.reload())
		}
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
		msg.link.client, msg.link.err, msg.link.gaveUp, msg.link.restarting = nil, msg.err, msg.gaveUp, false
		if a.settings != nil {
			a.settings.disconnected(msg.link)
		}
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
	before := msg.link.statusesBefore(msg.list)
	var cmds []tea.Cmd
	var forSettings []runnerNews
	for _, n := range msg.list {
		switch n.Method {
		case "sessions/changed", "projects/changed", "line/changed":
			a.dashboard.changed(msg.link, n)
			continue
		case "runner/changed":
			msg.link.pairingFailures = readRunnerStatus(n).Runner.PairingFailures
			continue
		case "settings/changed", "line/login/prompt", "line/login/finished", "pairing/completed":
			forSettings = append(forSettings, runnerNews{n.Method, n.Params})
			continue
		}
		p := readNews(n)
		switch {
		case p.SessionID != "":
			bySession[p.SessionID] = append(bySession[p.SessionID], n)
		case n.Method == "form/requested":
			a.addForm(msg.link, p)
			cmds = append(cmds, a.alertForForm(msg.link, p))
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
	if a.settings != nil && len(forSettings) > 0 {
		cmds = append(cmds, a.settings.heard(msg.link, forSettings))
	}
	cmds = append(cmds, a.openLate(msg.link))
	return tea.Batch(append(cmds, a.alertsAfter(msg.link, before))...)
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
	case copyRequested:
		return a.copy(msg.text)
	case copied:
		return a.wasCopied(msg)
	case then:
		return msg()
	case settingsWanted:
		cmd := a.openSettings(msg.link)
		if msg.next != nil {
			cmd = tea.Batch(cmd, msg.next(a.settings))
		}
		return cmd
	case pairWith:
		return a.pair(msg.code)
	case paired:
		return a.tookPairing(msg)
	case openSession:
		return a.show(msg.entry)
	case alertDecided:
		return a.alert(msg)
	case reconnect:
		if msg.link.client == nil && a.lock == nil {
			msg.link.stop()
			msg.link.start(a.ctx)
		}
	case linesListed:
		switch {
		case msg.client != msg.link.client:
		case msg.err != nil:
			a.dashboard.notice = "Couldn’t check again: " + errorText(msg.err)
		default:
			msg.link.lines = msg.lines
		}
	case openLink:
		if e := a.follow(msg); e != nil {
			return a.show(*e)
		}
	case pictureArrived:
		return msg.session.pictureArrived(msg)
	case pictureFitted:
		msg.take()
	case downloaded:
		return msg.session.tookDownload(msg)
	case used:
		msg.session.say(msg.said, msg.err != nil)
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
	case newSessionWanted:
		p := a.dashboard.draftPlace()
		if msg.like != nil {
			p = msg.like.place()
		}
		a.startDraft(p)
	case pickRunner:
		a.pickRunner(msg.draft)
	case pickFolder:
		if msg.draft.draft != nil {
			msg.draft.pickFolder(msg.links)
		}
	case sessionStarted:
		return msg.session.started(msg)
	case mentionDue:
		return msg.session.askForFiles(msg)
	case filesFound:
		msg.session.prompt.tookFiles(msg)
	case lookInClipboard:
		return a.readClipboard(msg)
	case clipboardRead:
		return a.tookClipboard(msg)
	case pathNotHere:
		a.explainPath(msg)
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

// newSessionWanted opens a draft of a session, like the one it's asked for from, if any.
type newSessionWanted struct{ like *session }

func (a *app) close(s *session) tea.Cmd {
	if s.draft != nil && s.draft.starting {
		s.say("The session is starting.", false)
		return nil
	}
	for _, d := range s.downloads {
		d.stop()
	}
	s.downloads = nil
	i := slices.Index(a.open, s)
	a.open = slices.Delete(a.open, i, i+1)
	a.showing = nil
	if s.link.client == nil || s.draft != nil {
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
		case "down", "j":
			a.helped.top++
			return nil
		case "up", "k":
			a.helped.top--
			return nil
		case "pgdown", "space":
			a.helped.top += a.bodyHeight() - 1
			return nil
		case "pgup":
			a.helped.top -= a.bodyHeight() - 1
			return nil
		}
		a.help, a.helped = false, scroller{}
		if name != "ctrl+q" {
			return nil
		}
	}
	switch name {
	case "ctrl+q":
		return tea.Quit
	case "ctrl+c":
		// It never quits, since it's easily pressed once more than there's something to clear.
		if s := a.showing; s != nil && s.panel == nil && s.focus == onComposer && !s.prompt.isEmpty() {
			s.prompt.putAside()
			a.flash("Cleared. Ctrl+Y brings it back.")
			return nil
		}
		if a.panelOnScreen() != nil {
			return a.key(tea.KeyPressMsg{Code: tea.KeyEscape})
		}
		a.flash("Ctrl+Q quits. Sessions go on running.")
		return nil
	case "ctrl+g":
		a.help = true
		return nil
	case "ctrl+z":
		return tea.Sequence(a.setPointer(""), tea.Suspend)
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

	if a.settings != nil {
		if a.settings.panel == nil {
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
			}
		}
		return a.settings.key(msg)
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
		case name == "i" && !a.dashboard.searching:
			a.pickTrusted()
			return nil
		}
	}
	return a.dashboard.key(msg)
}

func (a *app) panelOnScreen() panel {
	switch {
	case a.showing != nil:
		return a.showing.panel
	case a.settings != nil:
		return a.settings.panel
	}
	return a.dashboard.panel
}

// wheelRows is how far one step of the mouse wheel scrolls.
const wheelRows = 3

// wheel scrolls what the mouse is over, or else what the screen is mostly for.
func (a *app) wheel(msg tea.MouseWheelMsg) tea.Cmd {
	by := wheelRows
	switch msg.Button {
	case tea.MouseWheelUp:
		by = -wheelRows
	case tea.MouseWheelDown:
	default:
		return nil
	}
	p := a.paneAt(msg.X, msg.Y)
	if a.pointer.dragging != notDragging {
		p = a.pane(a.pointer.pane)
	}
	if p == nil || !p.scrolls() {
		if len(a.panes) == 0 {
			return nil
		}
		p = a.panes[0]
	}
	return a.scrollPane(p, by)
}

func (a *app) tabBar() block {
	var bar buttons
	goTo := func(s *session) func() tea.Cmd {
		return func() tea.Cmd { a.showing = s; return nil }
	}
	bar.add(tabFor("Trestle", a.showing == nil), goTo(nil))
	// Each tab gets a fair share of the row, so every open session shows.
	share := 30
	if n := len(a.open); n > 0 {
		share = max(min((a.width-24)/n-10, 30), 3)
	}
	for i, s := range a.open {
		live := s.summary
		live.State, live.Error = s.state, s.failure
		number, title := strconv.Itoa(i+1), cut(s.summary.title(), share)
		tab := tabFor(number+" "+title, s == a.showing)
		if st := statusOf(live); st.name != "" && s != a.showing {
			tab = markedButton(" "+number+" "+st.style.Render(st.mark), title+" ")
		}
		bar.add(tab, goTo(s))
	}
	like := a.showing
	bar.add(tabFor("+", false), func() tea.Cmd { return msgCmd(newSessionWanted{like}) })
	return bar.done()
}

const (
	// aboveBody is the tabs, with a gap over and under them.
	aboveBody = 3
	// belowBody is the hints, with a gap over them.
	belowBody = 2
)

func (a *app) bodyHeight() int { return max(a.height-aboveBody-belowBody, 5) }

// draw lays out the screen, and keeps where the mouse can act on it.
func (a *app) draw() []string {
	height := a.bodyHeight()
	var body block
	hints := ""
	switch {
	case a.help:
		column := min(a.width, widestText+boxWidth)
		margin := strings.Repeat(" ", (a.width-column)/2+2)
		body = a.helped.scrolling("help", prefixed(helpText(column-boxWidth), margin, margin), a.width, height)
		hints = "↑↓ scroll · Esc close"
	case a.showing != nil:
		body, hints = a.showing.draw(a.width, height), a.showing.hints()
	case a.settings != nil:
		body, hints = a.settings.draw(a.width, height, time.Now()), a.settings.hints()
	case len(a.lineForms) > 0:
		f := a.lineForms[0]
		column := min(a.width, widestList+boxWidth)
		form := blockOf(yellow.Bold(true).Render("A form from " + f.link.name))
		form.stack(f.form.view(column-boxWidth, max(height/2, 8)))
		foot := form.boxed(column, roleNeedsYou).movedRight((a.width - column) / 2)
		body = a.dashboard.draw(a.width, max(height-len(foot.rows), 3), time.Now())
		body.stack(foot)
		hints = f.form.hints()
	default:
		body, hints = a.dashboard.draw(a.width, height, time.Now()), a.dashboard.hints()
	}
	for len(body.rows) < height {
		body.add("")
	}
	body.rows = body.rows[:height]

	screen := blockOf("")
	screen.stack(a.tabBar().movedRight(2))
	screen.add("")
	screen.stack(body)
	screen.add("", spread("  "+drawHints(hints), dim.Render(a.said)+"  ", a.width))
	a.panes, a.presses, a.pictures = screen.panes, screen.presses, screen.pictures
	return screen.rows[:min(len(screen.rows), max(a.height, 1))]
}

func (a *app) View() tea.View {
	if a.lock != nil {
		v := tea.NewView(a.theme.paint(a.lock.view(a.width, a.height)))
		v.AltScreen, v.ReportFocus, v.WindowTitle = true, true, "Trestle"
		return v
	}
	rows := a.draw()
	a.highlight(rows)
	for i := range rows {
		rows[i] = cut(rows[i], a.width)
	}
	screen := a.theme.paint(strings.Join(rows, "\n"))
	if a.around.images.Protocol == tea.ImageProtocolSixel {
		screen = unlikeEachOther(screen)
	}
	v := tea.NewView(screen)
	var more bool
	if v.Images, more = images(a.pictures); more && !a.drawsMore {
		a.drawsMore = true
		// Only drawing finds out what's left to draw, and it can't return a command.
		time.AfterFunc(nextStripsIn, func() {
			select {
			case a.news <- moreStrips{}:
			case <-a.ctx.Done():
			}
		})
	}
	v.AltScreen, v.ReportFocus, v.MouseMode = true, true, tea.MouseModeAllMotion
	v.WindowTitle = "Trestle"
	if a.showing != nil {
		v.WindowTitle = a.showing.summary.title()
	}
	return v
}
