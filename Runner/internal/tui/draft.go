package tui

import (
	"encoding/json"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// draft is a session that hasn't started. A harness keeps a session only once it has a prompt, so its
// runner, agent, folder, and options are chosen first, and its first prompt starts it.
type draft struct {
	lineID string
	folder string
	// like are the options of the session this one was opened from, whose efforts are its own model's.
	like     *sessionACP
	starting bool
	// cursor is the choice the keyboard is on.
	cursor int
}

// change is a choice of a mode, or of an option, that the next prompt makes before it's sent.
type change struct {
	// option is the option's ID, or empty for ACP's own modes.
	option string
	value  string
	name   string
	// byPerson is set once a person confirmed it, since it gives the agent less oversight.
	byPerson bool
	// inherited is set for one taken from the session this was opened from.
	inherited bool
}

// draftPlace is where a new session starts, as far as it's known.
type draftPlace struct {
	link   *runnerLink
	folder string
	lineID string
	like   *sessionACP
}

func newDraft(p draftPlace) *session {
	s := newSession(p.link, summary{})
	s.draft = &draft{lineID: p.lineID, folder: p.folder, like: p.like}
	if p.like != nil {
		s.changes = p.like.inheritedChanges()
	}
	s.settleDraft()
	return s
}

// place is where a session like this one starts: its runner, agent, folder, and options.
func (s *session) place() draftPlace {
	p := draftPlace{link: s.link, folder: string(s.summary.Cwd), lineID: s.summary.LineID}
	if acp := s.acp; acp.Modes != nil || len(acp.ConfigOptions) > 0 {
		p.like = &acp
	} else if l := s.line(); l != nil {
		p.like = &l.Offered.ACP
	}
	return p
}

func (s *session) line() *line {
	for i := range s.link.lines {
		if s.link.lines[i].LineID == s.summary.LineID {
			return &s.link.lines[i]
		}
	}
	return nil
}

func (l line) isUsable() bool { return l.State == "running" && l.Login.State != "unauthenticated" }

// settleDraft brings what the draft shows up to date with its choices and its runner.
func (s *session) settleDraft() {
	d := s.draft
	if d.starting {
		return
	}
	if !slices.ContainsFunc(s.link.lines, func(l line) bool { return l.LineID == d.lineID }) && len(s.link.lines) > 0 {
		i := max(slices.IndexFunc(s.link.lines, line.isUsable), 0)
		s.useLine(s.link.lines[i].LineID)
	}
	s.summary.LineID, s.summary.Cwd = d.lineID, cleanText(d.folder)
	l := s.line()
	if l == nil {
		s.acp, s.prompt.commands = sessionACP{}, nil
		return
	}
	s.prompt.commands = l.Offered.Commands
	acp := l.Offered.ACP
	if d.like != nil {
		acp = acp.withModelAndEffort(*d.like)
	}
	s.acp = acp.with(l.taken(acp, s.changes))
}

// useLine changes the agent, which has models and modes of its own.
func (s *session) useLine(lineID string) {
	if d := s.draft; d.lineID != lineID {
		if d.lineID != "" {
			d.like, s.changes = nil, nil
		}
		d.lineID = lineID
	}
}

func (s *session) useRunner(l *runnerLink) {
	if s.link != l {
		s.link, s.changes = l, nil
		s.draft.lineID, s.draft.folder, s.draft.like = "", "", nil
	}
}

func (s *session) useFolder(l *runnerLink, folder string) {
	s.useRunner(l)
	s.draft.folder = folder
	s.focus = onComposer
}

func (s *session) hold(c change) {
	i := slices.IndexFunc(s.changes, func(h change) bool { return h.option == c.option })
	isModel := slices.ContainsFunc(s.acp.ConfigOptions, func(o configOption) bool { return o.ID == c.option && o.isModel() })
	switch {
	case i >= 0:
		s.changes[i] = c
	case isModel:
		// The efforts there are to choose from depend on it.
		s.changes = slices.Insert(s.changes, 0, c)
	default:
		s.changes = append(s.changes, c)
	}
}

// chooseHeld holds a choice for the first prompt to make, once it's confirmed when it gives the agent
// less oversight.
func (s *session) chooseHeld(c change) {
	if l := s.line(); l == nil || !l.lowers(s.acp, c) {
		s.hold(c)
		return
	}
	s.panel = lessOversight(c.name, func() tea.Cmd {
		c.byPerson = true
		s.hold(c)
		return nil
	}, nil)
}

type sessionStarted struct {
	session *session
	answer  opened
	err     error
}

func (s *session) start() tea.Cmd {
	s.draft.starting = true
	params := map[string]any{"lineId": s.draft.lineID, "cwd": s.draft.folder}
	return call(s.link.client, "session/new", params, func(answer opened, err error) tea.Msg {
		return sessionStarted{s, answer, err}
	})
}

// startToSend starts the draft's session, and sends its first prompt once it has.
func (s *session) startToSend(p *outgoing) tea.Cmd {
	s.thenDo = []func() tea.Cmd{func() tea.Cmd { return s.deliver(p, false) }}
	return s.start()
}

func (s *session) started(msg sessionStarted) tea.Cmd {
	s.draft.starting = false
	if msg.err != nil {
		s.thenDo = nil
		s.unsendable()
		s.say("Couldn’t start the session: "+errorText(msg.err)+s.loginHint(msg.err), true)
		return nil
	}
	s.draft = nil
	s.id, s.summary = msg.answer.Session.SessionID, msg.answer.Session
	if l := s.line(); l != nil {
		s.changes = l.taken(msg.answer.ACP, s.changes)
	}
	s.changes = slices.DeleteFunc(s.changes, func(c change) bool { return msg.answer.ACP.valueOf(c.option) == c.value })
	if s.focus == onTranscript {
		s.focus = onComposer
	}
	// Starting a session also follows it, open to send to. Opening it again gets the events that came
	// before this did.
	s.openInLine = true
	return s.open()
}

// taken are the changes to make to a session with these options. A person confirms lowering a
// session's oversight for that session alone, so one opened from it starts without that.
func (l *line) taken(acp sessionACP, changes []change) []change {
	var out []change
	for _, c := range changes {
		if !c.inherited || !l.lowers(acp, c) {
			out = append(out, c)
		}
	}
	return out
}

// lowers is whether a change gives the agent less oversight, by the line's own order of its values.
// One the order leaves out counts as the least (Protocol/spec.md §5).
func (l *line) lowers(acp sessionACP, c change) bool {
	order := l.Oversight.Modes
	if c.option != "" {
		var counts bool
		if order, counts = l.Oversight.ConfigOptions[c.option]; !counts {
			return false
		}
	}
	current := acp.valueOf(c.option)
	if len(order) == 0 {
		return c.value != current
	}
	rank := slices.Index(order, c.value)
	if rank < 0 {
		rank = len(order)
	}
	return rank > max(slices.Index(order, current), 0)
}

// valueOf is an option's value now, or the mode for an empty ID.
func (a sessionACP) valueOf(option string) string {
	if option == "" {
		if a.Modes == nil {
			return ""
		}
		return a.Modes.CurrentModeID
	}
	for _, o := range a.ConfigOptions {
		if o.ID == option {
			return o.current()
		}
	}
	return ""
}

// with is what the options will be once the changes are made.
func (a sessionACP) with(changes []change) sessionACP {
	a.ConfigOptions = slices.Clone(a.ConfigOptions)
	if a.Modes != nil {
		modes := *a.Modes
		a.Modes = &modes
	}
	for _, c := range changes {
		isMode := c.option == ""
		for i := range a.ConfigOptions {
			if o := &a.ConfigOptions[i]; o.ID == c.option || isMode && o.isMode() {
				o.CurrentValue, _ = json.Marshal(c.value)
				isMode = isMode || o.isMode()
			}
		}
		if isMode && a.Modes != nil {
			a.Modes.CurrentModeID = c.value
		}
	}
	return a
}

func (a sessionACP) withModelAndEffort(like sessionACP) sessionACP {
	picked := func(o configOption) bool { return o.isModel() || o.isEffort() }
	if !slices.ContainsFunc(like.ConfigOptions, picked) {
		return a
	}
	a.ConfigOptions = slices.DeleteFunc(slices.Clone(a.ConfigOptions), picked)
	for _, o := range like.ConfigOptions {
		if picked(o) {
			a.ConfigOptions = append(a.ConfigOptions, o)
		}
	}
	return a
}

// inheritedChanges give a new session this one's model, effort, and mode.
func (a sessionACP) inheritedChanges() []change {
	var out []change
	add := func(is func(configOption) bool) {
		for _, o := range a.ConfigOptions {
			if is(o) {
				out = append(out, change{option: o.ID, value: o.current(), name: o.currentName(), inherited: true})
			}
		}
	}
	add(configOption.isModel)
	add(configOption.isEffort)
	if a.Modes != nil {
		out = append(out, change{value: a.Modes.CurrentModeID, name: a.Modes.CurrentModeID, inherited: true})
	} else {
		add(configOption.isMode)
	}
	return out
}

// draftChoice is one of the rows above a draft's prompt.
type draftChoice struct {
	label, value string
	open         func() tea.Cmd
}

func (s *session) draftChoices() []draftChoice {
	picks := func(open func()) func() tea.Cmd { return func() tea.Cmd { open(); return nil } }
	runner := s.link.name
	if s.link.client == nil {
		runner += ", not connected"
	}
	out := []draftChoice{{"Runner", runner, func() tea.Cmd { return msgCmd(pickRunner{s}) }}}
	if l := s.line(); l != nil && len(s.link.lines) > 1 {
		out = append(out, draftChoice{"Agent", l.Name.line(), picks(s.pickLine)})
	}
	folder := "Choose a folder"
	if s.draft.folder != "" {
		folder = clean(s.draft.folder).line()
	}
	out = append(out, draftChoice{"Folder", folder, func() tea.Cmd { return msgCmd(pickFolder{s, []*runnerLink{s.link}}) }})
	for _, is := range []func(configOption) bool{configOption.isModel, configOption.isEffort} {
		for _, o := range s.options() {
			if is(o) {
				out = append(out, draftChoice{o.Name.line(), o.currentName(), picks(func() { s.pickOption(o) })})
			}
		}
	}
	if m := s.modeName(); m != "" {
		out = append(out, draftChoice{"Mode", m, picks(s.pickMode)})
	}
	return out
}

func (s *session) draftKey(name string) tea.Cmd {
	d, choices := s.draft, s.draftChoices()
	d.cursor = min(d.cursor, len(choices)-1)
	switch name {
	case "tab", "esc", "i":
		s.focus = onComposer
	case "up", "k":
		d.cursor = max(d.cursor-1, 0)
	case "down", "j":
		if d.cursor == len(choices)-1 {
			s.focus = onComposer
		}
		d.cursor = min(d.cursor+1, len(choices)-1)
	case "enter", "space":
		return choices[d.cursor].open()
	}
	return nil
}

// labelWidth is the column of the names of a draft's choices.
const labelWidth = 10

func (s *session) drawDraft(width, height int) block {
	choices := s.draftChoices()
	out := blockOf(bold.Render("New session"))
	if height > len(choices)+2 {
		out.add("")
	}
	for i, c := range choices {
		label := dim.Render(padded(c.label, labelWidth))
		drawn := buttonFor(cut(c.value, width-labelWidth-4), s.focus == onTranscript && i == s.draft.cursor)
		out.presses = append(out.presses, press{x: labelWidth, y: len(out.rows), width: ansi.StringWidth(drawn), height: 1, do: c.open})
		out.add(label + drawn)
	}
	for len(out.rows) < height {
		out.add("")
	}
	out.rows = out.rows[:height]
	out.presses = slices.DeleteFunc(out.presses, func(p press) bool { return p.y >= height })
	return out
}

func (s *session) pickLine() {
	var rows []pickerRow
	for _, l := range s.link.lines {
		detail := ""
		if !l.isUsable() {
			detail = "not ready"
		}
		rows = append(rows, pickerRow{title: l.Name.line(), detail: detail, marked: l.LineID == s.draft.lineID, pick: func() tea.Cmd {
			s.useLine(l.LineID)
			return nil
		}})
	}
	s.panel = newPicker("Agent", "", rows)
}

// pickRunner and pickFolder ask the app, which has every runner, to open a picker in a draft.
type pickRunner struct{ draft *session }

type pickFolder struct {
	draft *session
	links []*runnerLink
}

func (a *app) pickRunner(s *session) {
	if s.draft == nil {
		return
	}
	var rows []pickerRow
	for _, l := range a.links {
		if l.client != nil {
			rows = append(rows, pickerRow{title: l.name, marked: l == s.link, pick: func() tea.Cmd {
				s.useRunner(l)
				return nil
			}})
		}
	}
	s.panel = newPicker("Runner", "", rows)
}

// startDraft opens a new session, asking for its folder when that isn't known.
func (a *app) startDraft(p draftPlace) {
	links := []*runnerLink{p.link}
	if p.link == nil {
		links = slices.DeleteFunc(slices.Clone(a.links), func(l *runnerLink) bool { return l.client == nil })
		p.link = a.links[0]
		if p.link.client == nil && len(links) > 0 {
			p.link = links[0]
		}
	}
	s := newDraft(p)
	a.open = append(a.open, s)
	a.showing = s
	if p.folder == "" && len(links) > 0 {
		s.pickFolder(links)
	}
}

func (s *session) loginHint(err error) string {
	if !isCode(err, codeLoginRequired) {
		return ""
	}
	return " Log in with: " + strings.TrimSpace(s.link.loginCommand(s.summary.LineID))
}
