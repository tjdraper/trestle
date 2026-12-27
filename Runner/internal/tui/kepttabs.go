package tui

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/tjdraper/trestle/Runner/internal/devicekeys"
)

// keptTab is an open tab, kept to open again next time. It has only IDs, and the prompt a person
// hadn't sent, never a title, a folder's path, or a message.
type keptTab struct {
	Runner  string `json:"runner"`
	Session string `json:"session,omitempty"`
	// Line and Project are where a session that hasn't started would.
	Line    string `json:"line,omitempty"`
	Project string `json:"project,omitempty"`
	Prompt  string `json:"prompt,omitempty"`
	// place is the tab's among those kept last time, or -1 for one opened since.
	place int
}

type keptState struct {
	Tabs []keptTab `json:"tabs"`
	// Showing is the tab on screen, or -1 for the dashboard.
	Showing int `json:"showing"`
	// DismissedFailures are when the latest failed pairing a person dismissed was, by runner.
	DismissedFailures map[string]time.Time `json:"dismissedFailures,omitempty"`
}

// tabKeeper keeps the open tabs in a file on this device.
type tabKeeper struct {
	path string
	// held keeps another TUI on this computer from keeping its tabs over these.
	held *os.File
	last string
	// waiting are the tabs whose runners haven't listed their sessions yet.
	waiting []keptTab
	// showing is the tab to go back to once it's here, or -1, such as after the person went anywhere.
	showing int
	// restored is set once the tabs were read, since saving before would lose them.
	restored bool
	// failed is set once saving fails, so it is said only once.
	failed bool
}

func newTabKeeper(path string) *tabKeeper { return &tabKeeper{path: path, showing: -1} }

// read takes the file for this TUI, and returns what's in it. While another has it, this one starts
// with no tabs and keeps none, so a prompt is never in two places.
func (k *tabKeeper) read() keptState {
	k.restored = true
	state := keptState{Showing: -1}
	if k.path == "" {
		return state
	}
	held, err := os.OpenFile(k.path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return state
	}
	if err := syscall.Flock(int(held.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil { //nolint:gosec // G115: a file descriptor fits in an int.
		_ = held.Close()
		return state
	}
	k.held = held
	if data, err := os.ReadFile(k.path); err == nil { //nolint:gosec // G304: the TUI's own file.
		var read keptState
		if json.Unmarshal(data, &read) == nil {
			state = read
		}
	}
	for i := range state.Tabs {
		state.Tabs[i].place = i
	}
	return state
}

func (k *tabKeeper) save(state keptState) error {
	if k.held == nil {
		return nil
	}
	data, err := json.Marshal(state)
	if err != nil || string(data) == k.last {
		return err
	}
	if err := devicekeys.WritePrivateFile(k.path, data); err != nil {
		return err
	}
	k.last = string(data)
	return nil
}

func (k *tabKeeper) close() {
	if k.held != nil {
		// Closing it isn't enough while a program being started still has a copy.
		_ = syscall.Flock(int(k.held.Fd()), syscall.LOCK_UN) //nolint:gosec // G115: a file descriptor fits in an int.
		_ = k.held.Close()
		k.held = nil
	}
}

// id is what names a runner from one run to the next. This computer's own has no pairing.
func (l *runnerLink) id() string {
	if l.isLocal {
		return "local"
	}
	return l.keyHash
}

// bringTabsBack reads the kept tabs the first time a person unlocks this. Each opens once its runner
// says it still has the session.
func (a *app) bringTabsBack() {
	if a.tabs.restored {
		return
	}
	state := a.tabs.read()
	for _, t := range state.Tabs {
		if slices.ContainsFunc(a.links, func(l *runnerLink) bool { return l.id() == t.Runner }) {
			a.tabs.waiting = append(a.tabs.waiting, t)
		}
	}
	if state.Showing >= 0 {
		a.tabs.showing = state.Showing
	}
	for _, l := range a.links {
		l.dismissedFailure = state.DismissedFailures[l.id()]
	}
}

// openWaiting opens the kept tabs whose sessions a runner has. When it has just connected, one it
// doesn't have anymore is left out for good.
func (a *app) openWaiting(l *runnerLink, justConnected bool) {
	var left []keptTab
	for _, t := range a.tabs.waiting {
		_, isListed := l.sessions[t.Session]
		// A line that hasn't started yet lists none of its sessions.
		mayStillCome := t.Session != "" && !isListed && (!justConnected || !l.isRunning(t.Session))
		if t.Runner != l.id() || mayStillCome {
			left = append(left, t)
			continue
		}
		s := t.open(l)
		if s == nil || slices.ContainsFunc(a.open, func(o *session) bool { return s.id != "" && o.link == l && o.id == s.id }) {
			continue
		}
		s.keptPlace = t.place
		s.prompt.area.SetValue(t.Prompt)
		s.prompt.area.MoveToEnd()
		places := make([]int, len(a.open))
		for i, o := range a.open {
			places[i] = o.keptPlace
		}
		a.open = slices.Insert(a.open, spotFor(t.place, places), s)
		if t.place == a.tabs.showing {
			a.showing, a.tabs.showing = s, -1
		}
	}
	a.tabs.waiting = left
}

// openLate opens the kept tabs whose sessions came into the list after their runner connected.
func (a *app) openLate(l *runnerLink) tea.Cmd {
	if len(a.tabs.waiting) == 0 {
		return nil
	}
	before := slices.Clone(a.open)
	a.openWaiting(l, false)
	var cmds []tea.Cmd
	for _, s := range a.open {
		if !slices.Contains(before, s) {
			cmds = append(cmds, s.open())
		}
	}
	return tea.Batch(cmds...)
}

// isRunning is whether the line a session belongs to is, by the ID in front of the session's.
func (l *runnerLink) isRunning(sessionID string) bool {
	lineID, _, _ := strings.Cut(sessionID, ":")
	return slices.ContainsFunc(l.lines, func(ln line) bool { return ln.LineID == lineID && ln.State == "running" })
}

func (t keptTab) open(l *runnerLink) *session {
	if t.Session != "" {
		known, ok := l.sessions[t.Session]
		if !ok {
			return nil
		}
		return newSession(l, known)
	}
	p := draftPlace{link: l, lineID: t.Line}
	for _, each := range l.projects {
		if each.ProjectID == t.Project {
			p.folder = each.Path
		}
	}
	return newDraft(p)
}

// spotFor is where a kept tab goes among those open: after the ones that were before it.
func spotFor(place int, places []int) int {
	at := 0
	for i, p := range places {
		if p >= 0 && p < place {
			at = i + 1
		}
	}
	return at
}

func (a *app) kept() keptState {
	state := keptState{Showing: -1, DismissedFailures: map[string]time.Time{}}
	for _, s := range a.open {
		t := keptTab{Runner: s.link.id(), Session: s.id, Prompt: s.prompt.area.Value(), place: s.keptPlace}
		if s.draft != nil {
			if t.Prompt == "" {
				continue
			}
			t.Line = s.draft.lineID
			for _, p := range s.link.projects {
				if p.Path == s.draft.folder {
					t.Project = p.ProjectID
				}
			}
		}
		if s == a.showing {
			state.Showing = len(state.Tabs)
		}
		state.Tabs = append(state.Tabs, t)
	}
	for _, t := range a.tabs.waiting {
		places := make([]int, len(state.Tabs))
		for i, other := range state.Tabs {
			places[i] = other.place
		}
		at := spotFor(t.place, places)
		state.Tabs = slices.Insert(state.Tabs, at, t)
		switch {
		case t.place == a.tabs.showing:
			state.Showing = at
		case state.Showing >= at:
			state.Showing++
		}
	}
	for _, l := range a.links {
		if !l.dismissedFailure.IsZero() {
			state.DismissedFailures[l.id()] = l.dismissedFailure
		}
	}
	return state
}

// keepTabs saves the tabs when they've changed.
func (a *app) keepTabs() {
	if !a.tabs.restored || a.tabs.failed {
		return
	}
	if err := a.tabs.save(a.kept()); err != nil && !errors.Is(err, os.ErrNotExist) {
		a.tabs.failed = true
		a.dashboard.notice = "Your open tabs can’t be kept for next time: " + errorText(err)
	}
}

// went stops going back to the tab shown last time, once a person goes anywhere themselves.
func (a *app) went(msg tea.Msg) {
	switch msg.(type) {
	case tea.KeyPressMsg, tea.MouseClickMsg:
		a.tabs.showing = -1
	}
}
