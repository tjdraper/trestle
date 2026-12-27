package tui

import (
	"encoding/json"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/tjdraper/trestle/Runner/internal/client"
)

// How much of a session to ask for at a time, in bytes (spec §9, In pieces).
const (
	tailSize    = 256 * 1024
	earlierSize = 512 * 1024
	searchSize  = 1024 * 1024
)

// stopWithin is how soon a second Escape has to follow the first to stop a turn.
const stopWithin = 3 * time.Second

type focus int

const (
	onComposer focus = iota
	onRequest
	onTranscript
)

// session is one open session: its transcript, its prompt box, and what it waits on.
type session struct {
	link *runnerLink
	id   string
	// keptPlace is where its tab was among those kept from last time, or -1.
	keptPlace int
	summary   summary
	view      *transcriptView
	prompt    composer
	focus     focus
	panel     panel
	// settings is the list of options while it's open, which each option's own picker goes back to.
	settings *picker

	state         string
	turnStartedAt *time.Time
	canTakeOver   bool
	queued        int
	background    int
	failure       *problem

	// draft is set until the session has started.
	draft *draft
	// changes are the choices the next prompt makes before it's sent.
	changes []change
	// suggestion is the prompt the harness predicts comes next.
	suggestion string

	acp       sessionACP
	used      int
	size      int
	requests  []request
	notice    string
	isProblem bool

	// openInLine is whether the session was opened to send to, not only to read, so a terminal can
	// still resume one that's only looked at.
	openInLine bool
	// opening is set while session/open is on its way. What comes meanwhile is held, since whether it
	// adds to the transcript or replaces it is in the answer.
	opening   bool
	held      []client.Notification
	thenDo    []func() tea.Cmd
	loaded    bool
	loading   bool
	lookFor   string
	stopUntil time.Time
	// newRequest is set until the keyboard has had its chance to move to a request that just came.
	newRequest bool
	reading    bool
	unsent     *outgoing
	// seeking is how far down the whole session the scroll bar was dragged to, from 0 to 1, while
	// what's there loads.
	seeking *float64
	// downloads are files being read from another computer, for something a person chose.
	downloads []*download
}

type sessionOpened struct {
	session *session
	client  *client.Client
	answer  opened
	err     error
}

type earlierLoaded struct {
	session *session
	from    *transcript
	piece   piece
	err     error
}

type piece struct {
	Events      []client.Notification `json:"events"`
	Earlier     *string               `json:"earlier"`
	EarlierSize *int                  `json:"earlierSize"`
}

// sessionFailed is a request about a session that failed, with nothing to do but say so.
type sessionFailed struct {
	session *session
	what    string
	err     error
}

func newSession(link *runnerLink, s summary) *session {
	screen := &session{link: link, id: s.SessionID, keptPlace: -1, summary: s, view: newTranscriptView(), prompt: newComposer()}
	screen.state, screen.turnStartedAt, screen.failure = s.State, s.TurnStartedAt, s.Error
	if l := screen.line(); l != nil {
		screen.prompt.commands = l.Offered.Commands
	}
	screen.prompt.find = screen.findFiles
	return screen
}

func (s *session) disconnected() {
	s.opening, s.held, s.loading, s.seeking = false, nil, false, nil
}

// isImported is whether the session came from a harness Trestle has no line for, so it has no prompt
// box, and the keyboard stays on the transcript.
func (s *session) isImported() bool { return s.summary.ImportedFrom != "" }

func (s *session) busy() bool { return s.state == "running" || s.state == "waitingOnPerson" }

// open follows the session, from where it left off when it already has some of it.
func (s *session) open() tea.Cmd {
	if s.link.client == nil || s.draft != nil {
		return nil
	}
	params := map[string]any{"sessionId": s.id, "tail": tailSize, "reading": s.reading}
	if !s.openInLine {
		params["readOnly"] = true
	}
	if s.view.last != "" {
		params["after"] = s.view.last
	}
	s.opening, s.held = true, nil
	c := s.link.client
	return call(c, "session/open", params, func(answer opened, err error) tea.Msg {
		return sessionOpened{s, c, answer, err}
	})
}

func (s *session) opened(msg sessionOpened) tea.Cmd {
	if msg.client != s.link.client {
		return nil
	}
	s.opening = false
	if msg.err != nil {
		held := s.held
		s.held, s.thenDo, s.openInLine = nil, nil, false
		s.say("Couldn’t open the session: "+errorText(msg.err), true)
		s.apply(held)
		s.unsendable()
		return nil
	}
	s.take(msg.answer)
	held := s.held
	s.held, s.loaded = nil, true
	s.apply(held)
	var cmds []tea.Cmd
	for _, do := range s.thenDo {
		cmds = append(cmds, do())
	}
	s.thenDo = nil
	if s.lookFor != "" {
		cmds = append(cmds, s.look())
	}
	return tea.Batch(cmds...)
}

func (s *session) take(answer opened) {
	if answer.Replay != "resumed" {
		s.view.restart(answer.Earlier, answer.EarlierSize)
		s.view.opened(answer.Session.Title.line())
		s.seeking = nil
		s.requests, s.suggestion = nil, ""
	}
	s.summary, s.acp = answer.Session, answer.ACP
	s.state, s.turnStartedAt, s.failure = answer.Session.State, answer.Session.TurnStartedAt, answer.Session.Error
	s.canTakeOver = false
	s.view.elements.folder = s.summary.Cwd.line()
	s.view.modeNames, s.view.options = map[string]string{}, map[string]string{}
	if s.acp.Modes != nil {
		for _, m := range s.acp.Modes.AvailableModes {
			s.view.modeNames[m.ID] = m.Name.line()
		}
	}
	for _, n := range answer.Standing {
		s.control(n)
	}
	s.settleFocus()
}

func (s *session) say(text string, isProblem bool) { s.notice, s.isProblem = text, isProblem }

// inLine runs do once the session is open to send to.
func (s *session) inLine(do func() tea.Cmd) tea.Cmd {
	if s.openInLine && !s.opening {
		return do()
	}
	s.thenDo = append(s.thenDo, do)
	if s.opening && s.openInLine {
		return nil
	}
	s.openInLine = true
	return s.open()
}

// apply takes the session's notifications, in order.
func (s *session) apply(list []client.Notification) {
	if s.opening {
		s.held = append(s.held, list...)
		return
	}
	for _, n := range list {
		if n.Method == "session/reset" {
			var p sessionNews
			if json.Unmarshal(n.Params, &p) != nil {
				continue
			}
			s.take(opened{Session: p.Session, ACP: p.ACP, Earlier: p.Earlier, EarlierSize: p.EarlierSize, Standing: p.Standing})
			continue
		}
		s.control(n)
		s.view.apply(n)
	}
	s.settleFocus()
}

// control takes what a notification says about everything but the transcript.
func (s *session) control(n client.Notification) {
	var p sessionNews
	if json.Unmarshal(n.Params, &p) != nil {
		return
	}
	switch n.Method {
	case "session/event":
		s.controlUpdate(p)
	case "session/state":
		if p.StopReason != "" || p.Error != nil || p.State == "running" {
			s.failure = p.Error
		}
		if p.State == "running" && !s.busy() {
			s.notice = ""
		}
		s.state, s.turnStartedAt, s.canTakeOver = p.State, p.TurnStartedAt, p.CanTakeOver
		s.queued, s.background = p.Queued, len(p.Background)
	case "permission/requested":
		if !slices.ContainsFunc(s.requests, func(r request) bool { return r.id() == p.PermissionID }) {
			s.requests = append(s.requests, &permissionRequest{
				permissionID: p.PermissionID, details: readPermission(p.Request), subagent: p.Subagent,
			})
			s.newRequest = true
		}
	case "form/requested":
		if !slices.ContainsFunc(s.requests, func(r request) bool { return r.id() == p.FormID }) {
			s.requests = append(s.requests, newFormPanel(p.FormID, p.Request))
			s.newRequest = true
		}
	case "permission/resolved", "form/resolved":
		s.requests = slices.DeleteFunc(s.requests, func(r request) bool {
			return r.id() == p.PermissionID || r.id() == p.FormID
		})
	}
}

func (s *session) controlUpdate(p sessionNews) {
	if p.Subagent != "" {
		return
	}
	var u struct {
		SessionUpdate string         `json:"sessionUpdate"`
		Commands      []slashCommand `json:"availableCommands"`
		Used          int            `json:"used"`
		Size          int            `json:"size"`
		ModeID        string         `json:"currentModeId"`
		ConfigOptions []configOption `json:"configOptions"`
		Suggestions   []struct {
			Prompt []struct {
				Text cleanText `json:"text"`
			} `json:"prompt"`
		} `json:"suggestions"`
	}
	if json.Unmarshal(p.Update, &u) != nil {
		return
	}
	switch u.SessionUpdate {
	case "available_commands_update":
		s.prompt.commands = u.Commands
	case "usage_update":
		s.used, s.size = u.Used, u.Size
	case "current_mode_update":
		if s.acp.Modes != nil {
			s.acp.Modes.CurrentModeID = u.ModeID
		}
	case "config_option_update":
		s.acp.ConfigOptions = u.ConfigOptions
	case "prompt_suggestions_update":
		s.suggestion = ""
		if len(u.Suggestions) > 0 {
			for _, part := range u.Suggestions[0].Prompt {
				s.suggestion += string(part.Text)
			}
		}
	}
}

// suggested is the suggestion to show, which needs an empty box and nothing else to answer.
func (s *session) suggested() string {
	if s.prompt.area.Value() != "" || len(s.prompt.files) > 0 || len(s.requests) > 0 || s.state == "heldByTerminal" {
		return ""
	}
	return strings.TrimSpace(s.suggestion)
}

// settleFocus puts the keyboard on a new request only while the prompt box is empty, so typing is
// never taken as an answer, and off one that's gone.
func (s *session) settleFocus() {
	switch {
	case s.isImported():
		s.focus = onTranscript
	case len(s.requests) == 0 && s.focus == onRequest:
		s.focus = onComposer
	case s.newRequest && s.panel == nil:
		s.newRequest = false
		if len(s.requests) > 0 && s.focus == onComposer && s.prompt.isEmpty() {
			s.focus = onRequest
		}
	}
}

// loadEarlier asks for the events before those it has.
func (s *session) loadEarlier(size int) tea.Cmd {
	if s.loading || s.opening || s.view.earlier == nil || s.link.client == nil {
		return nil
	}
	s.loading = true
	from := s.view.transcript
	params := map[string]any{"sessionId": s.id, "before": *from.earlier, "limit": size}
	return call(s.link.client, "session/earlier", params, func(p piece, err error) tea.Msg {
		return earlierLoaded{s, from, p, err}
	})
}

func (s *session) tookEarlier(msg earlierLoaded) tea.Cmd {
	s.loading = false
	if msg.from != s.view.transcript {
		return nil
	}
	if msg.err != nil {
		s.lookFor = ""
		s.stopSeeking()
		s.say("Couldn’t load earlier messages: "+errorText(msg.err), true)
		return nil
	}
	if s.seeking != nil {
		s.view.wait(msg.piece.Events, msg.piece.Earlier, msg.piece.EarlierSize)
		return s.seek()
	}
	s.view.addEarlier(msg.piece.Events, msg.piece.Earlier, msg.piece.EarlierSize)
	if s.lookFor != "" {
		return s.look()
	}
	return nil
}

// look shows the message a search found, loading earlier events until it's there.
func (s *session) look() tea.Cmd {
	found := s.view.showItem(func(it *item) bool { return it.kind == itemMessage && it.messageID == s.lookFor })
	if found || s.view.earlier == nil {
		if found {
			s.focus = onTranscript
		}
		s.lookFor = ""
		return nil
	}
	return s.loadEarlier(searchSize)
}

func (s *session) request(method, what string, params map[string]any) tea.Cmd {
	if params == nil {
		params = map[string]any{}
	}
	params["sessionId"] = s.id
	return call(s.link.client, method, params, func(_ json.RawMessage, err error) tea.Msg {
		if err == nil {
			return nil
		}
		return sessionFailed{s, what, err}
	})
}

func (s *session) setReading(reading bool) tea.Cmd {
	if s.reading == reading {
		return nil
	}
	s.reading = reading
	if !s.loaded || s.link.client == nil {
		return nil
	}
	return s.request("session/setReading", "", map[string]any{"reading": reading})
}

func (s *session) takeOverHint() string {
	if s.canTakeOver {
		return " Press Ctrl+T to take it over once you’ve quit it there."
	}
	return ""
}

func (s *session) takeOver() tea.Cmd {
	if s.state != "heldByTerminal" {
		return nil
	}
	if !s.canTakeOver {
		s.say("The terminal is still in a turn.", false)
		return nil
	}
	return call(s.link.client, "session/takeOver", map[string]any{"sessionId": s.id}, func(_ json.RawMessage, err error) tea.Msg {
		if err != nil {
			return sessionFailed{s, "Couldn’t take the session over", err}
		}
		return tookOver{s}
	})
}

type tookOver struct{ session *session }

// key handles a key, after the app's own.
func (s *session) key(msg tea.KeyPressMsg) tea.Cmd {
	name := msg.String()
	if s.panel != nil {
		open := s.panel
		done, cmd := open.key(msg)
		// Picking a row can open the next panel in this one's place.
		if done && s.panel == open {
			if open == panel(s.settings) {
				s.settings = nil
			}
			s.panel = nil
			if s.settings != nil {
				s.panel = s.settings
			}
			s.settleFocus()
		}
		return cmd
	}
	if s.isImported() {
		switch name {
		case "ctrl+s", "ctrl+f", "ctrl+t", "ctrl+v", "shift+tab", "tab", "i":
			return nil
		}
		defer s.settleFocus()
	}
	switch name {
	case "ctrl+s":
		s.pickSettings()
		return nil
	case "ctrl+f":
		s.panel = newFilePrompt(func(path string) { s.attach(path) })
		return nil
	case "ctrl+t":
		return s.takeOver()
	case "ctrl+r":
		return msgCmd(newSessionWanted{like: s})
	}

	if s.focus == onRequest && len(s.requests) > 0 {
		r := s.requests[0]
		p, isPermission := r.(*permissionRequest)
		scrolls := (name == "pgup" || name == "pgdown") && (!isPermission || p.overflow == 0)
		switch {
		case name == "tab":
			s.toTranscript()
			return nil
		case name == "esc" && !isConfirming(r):
			return s.escape()
		case !scrolls:
			return r.key(s.link.client, msg)
		}
	}

	switch name {
	case "pgup":
		return s.scroll(-(s.view.height - 2))
	case "pgdown":
		return s.scroll(s.view.height - 2)
	case "shift+up":
		return s.scroll(-1)
	case "shift+down":
		return s.scroll(1)
	}
	if name == "ctrl+v" {
		// What Muxy sends for a paste when the clipboard holds only an image.
		s.focus = onComposer
		return msgCmd(lookInClipboard{session: s})
	}
	if s.focus == onTranscript {
		if s.draft != nil {
			return s.draftKey(name)
		}
		return s.transcriptKey(name)
	}

	switch name {
	case "ctrl+y":
		if text := s.prompt.area.Value(); text != "" {
			return msgCmd(copyRequested{text})
		}
		if !s.prompt.bringBack() {
			s.say("There’s no prompt to copy or bring back.", false)
		}
		return nil
	case "tab", "right":
		if text := s.suggested(); text != "" {
			s.prompt.area.SetValue(text)
			s.prompt.area.MoveToEnd()
			return nil
		}
		if name == "tab" && !s.prompt.takes() {
			if len(s.requests) > 0 {
				s.focus = onRequest
			} else {
				s.toTranscript()
			}
			return nil
		}
	case "shift+tab":
		s.pickMode()
		return nil
	case "esc":
		switch {
		case s.prompt.takes():
		case s.suggested() != "" && !s.busy():
			s.suggestion = ""
			return nil
		default:
			return s.escape()
		}
	case "enter":
		switch {
		case s.prompt.takes():
		case s.prompt.isInFence():
			return s.prompt.insert("\n")
		default:
			return s.send()
		}
	}
	return s.prompt.key(msg)
}

func (s *session) toTranscript() {
	s.focus, s.view.selected = onTranscript, ""
	s.view.selectNext(0)
}

// isConfirming is whether a request asks to confirm an answer, which Escape goes back from.
func isConfirming(r request) bool {
	switch r := r.(type) {
	case *permissionRequest:
		return r.confirming
	case *formRequestPanel:
		return r.action != ""
	}
	return false
}

// escape stops the turn when pressed twice.
func (s *session) escape() tea.Cmd {
	if n := len(s.downloads); n > 0 {
		s.stopDownload(s.downloads[n-1])
		return nil
	}
	if !s.busy() {
		s.notice = ""
		return nil
	}
	if time.Now().Before(s.stopUntil) {
		return s.stop()
	}
	s.stopUntil = time.Now().Add(stopWithin)
	s.say("Press Esc again to stop the agent.", false)
	return nil
}

func (s *session) stop() tea.Cmd {
	s.stopUntil = time.Time{}
	s.notice = ""
	return s.request("session/cancel", "Couldn’t stop the turn", nil)
}

// scrollTo scrolls to a row of the whole session, most of which may only be an estimate, and loads
// what's there first when it hasn't been.
func (s *session) scrollTo(top int) tea.Cmd {
	_, unloaded, total := s.view.extent(s.view.shown())
	if top >= unloaded {
		s.stopSeeking()
		if top >= total-s.view.height {
			s.view.toEnd()
		} else {
			s.view.showRow(top - unloaded)
		}
		return nil
	}
	to := float64(top) / float64(max(total, 1))
	s.seeking = &to
	return s.seek()
}

func (s *session) seek() tea.Cmd {
	v := s.view
	loaded := 0
	items := v.shown()
	for i := range items {
		loaded += v.tall(items, i)
	}
	// What has come but isn't in the transcript yet is there to scroll to.
	left := 0
	if v.earlier != nil {
		left = v.unloadedRows(loaded)
		if v.size > 0 && v.earlierSize != nil {
			left = loaded * *v.earlierSize / v.size
		}
	}
	total := loaded + v.unloadedRows(loaded)
	if v.earlier != nil && (*s.seeking == 0 || int(*s.seeking*float64(total)) < left) && s.link.client != nil {
		return s.loadEarlier(searchSize)
	}
	to := *s.seeking
	s.stopSeeking()
	_, unloaded, total := v.extent(v.shown())
	v.showRow(max(int(to*float64(total))-unloaded, 0))
	return nil
}

// stopSeeking puts what came while seeking in the transcript.
func (s *session) stopSeeking() {
	s.seeking = nil
	if len(s.view.waiting) > 0 {
		s.view.addEarlier(nil, s.view.earlier, s.view.earlierSize)
	}
}

func (s *session) scroll(by int) tea.Cmd {
	s.stopSeeking()
	if s.view.scroll(by) && by <= 0 {
		return s.loadEarlier(earlierSize)
	}
	return nil
}

func (s *session) transcriptKey(name string) tea.Cmd {
	s.stopSeeking()
	move := func(by int) tea.Cmd {
		if s.view.selectNext(by) && by < 0 {
			return s.loadEarlier(earlierSize)
		}
		return nil
	}
	switch name {
	case "esc":
		if len(s.downloads) > 0 {
			return s.escape()
		}
		s.view.selected = ""
		s.focus = onComposer
		if s.busy() {
			return s.escape()
		}
	case "tab", "i":
		s.view.selected = ""
		s.focus = onComposer
	case "up", "k":
		return move(-1)
	case "down", "j":
		return move(1)
	case "home", "g":
		s.view.toStart()
		s.view.selected = s.view.topID
		return s.loadEarlier(earlierSize)
	case "end", "G":
		s.view.toEnd()
		s.view.selected = ""
		s.view.selectNext(0)
	case "enter", "space":
		if it := s.view.selectedItem(); it != nil {
			if !it.expands() {
				return s.chooseFrom(it, s.choose)
			}
			s.view.expanded[it.id] = !s.view.expanded[it.id]
			s.view.selectNext(0)
		}
	case "o":
		if it := s.view.selectedItem(); it != nil {
			return s.chooseFrom(it, s.menuFor)
		}
	case "y", "c":
		if it := s.view.selectedItem(); it != nil {
			return msgCmd(copyRequested{it.copyText()})
		}
	}
	return nil
}

// copyRequested asks the app to copy.
type copyRequested struct{ text string }

func (s *session) paste(text string) tea.Cmd {
	switch {
	case s.panel != nil:
		return s.panel.paste(text)
	case s.focus == onRequest && len(s.requests) > 0:
		s.requests[0].paste(text)
		return nil
	}
	if s.isImported() {
		return nil
	}
	s.focus = onComposer
	if files := droppedFiles(text); len(files) > 0 {
		s.attach(files...)
		return nil
	}
	switch {
	case text == "":
		// A terminal pastes nothing when the clipboard holds only what isn't text.
		return msgCmd(lookInClipboard{session: s})
	case mayBeFileNames(text):
		return msgCmd(lookInClipboard{s, text})
	case namesFilesElsewhere(text):
		return tea.Batch(s.prompt.insert(text), msgCmd(pathNotHere{s}))
	}
	return s.prompt.insert(text)
}

func (s *session) attach(paths ...string) {
	s.notice = ""
	if err := s.prompt.attach(paths...); err != nil {
		s.say(sentence(err), true)
	}
}

func (s *session) answered(msg answered) {
	for i, r := range s.requests {
		if r.id() != msg.id || msg.err == nil {
			continue
		}
		text, isProblem := answerProblem(msg.err)
		s.say(text, isProblem)
		if !isProblem {
			s.requests = slices.Delete(s.requests, i, i+1)
			s.settleFocus()
			return
		}
		switch r := r.(type) {
		case *permissionRequest:
			r.sent, r.confirming = false, false
		case *formRequestPanel:
			r.sent, r.action = false, ""
		}
		return
	}
}
