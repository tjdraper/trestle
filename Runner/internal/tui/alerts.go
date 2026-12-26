package tui

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/tjdraper/trestle/Runner/internal/client"
)

// inUseFor is how long after a person last used this they still count as at it, as the apps count
// using the computer (Protocol/spec.md §12).
const inUseFor = 2 * time.Minute

// alert is something to tell the person while they look at something else.
type alert struct {
	link *runnerLink
	// sessionID is the session it's about, or formID a form outside any session.
	sessionID, formID string
	title, what       string
	needsYou          bool
}

// alertDecided is a runner's answer to whether this, rather than an app, shows an alert.
type alertDecided struct {
	alert alert
	shows bool
}

// news is what a change of a session's status is worth an alert for, as in the apps: a request or a
// form, or a turn that ended with nobody reading it.
func news(old, now status) (what string, needsYou bool) {
	wasTurn := old.name == "Working" || old.asks
	switch {
	case now.name == old.name:
	case now.asks:
		return "Needs you", true
	case wasTurn && now.name == "Unread":
		return "Finished", false
	case wasTurn && now.needsYou:
		return now.name, false
	}
	return "", false
}

// alertsAfter asks whether to show an alert for each session whose status is worth one now, given
// what they were.
func (a *app) alertsAfter(l *runnerLink, before map[string]status) tea.Cmd {
	var cmds []tea.Cmd
	for id, old := range before {
		s, ok := l.sessions[id]
		if !ok {
			continue
		}
		if what, needsYou := news(old, statusOf(s)); what != "" {
			cmds = append(cmds, a.considerAlert(alert{link: l, sessionID: id, title: s.title(), what: what, needsYou: needsYou}))
		}
	}
	return tea.Batch(cmds...)
}

func (a *app) alertForForm(l *runnerLink, p sessionNews) tea.Cmd {
	name := "An agent"
	for _, ln := range l.lines {
		if ln.LineID == p.LineID {
			name = ln.Name.line()
		}
	}
	return a.considerAlert(alert{link: l, formID: p.FormID, title: name, what: "Needs you", needsYou: true})
}

func (a *app) considerAlert(al alert) tea.Cmd {
	if a.isLookingAt(al) {
		return nil
	}
	params := map[string]any{"kind": "finished", "terminal": true}
	if al.needsYou {
		params["kind"] = "needsYou"
	}
	if al.sessionID != "" {
		params["sessionId"] = al.sessionID
	}
	return call(al.link.client, "notifications/shouldShow", params, func(answer struct {
		Show bool `json:"show"`
	}, err error) tea.Msg {
		return alertDecided{al, err != nil || answer.Show}
	})
}

func (a *app) isLookingAt(al alert) bool {
	if !a.focused || a.lock != nil {
		return false
	}
	if al.formID != "" {
		return a.showing == nil
	}
	return a.showing != nil && a.showing.link == al.link && a.showing.id == al.sessionID
}

// stillHolds is whether nobody has dealt with what an alert is about since.
func (a *app) stillHolds(al alert) bool {
	if al.formID != "" {
		for _, f := range a.lineForms {
			if f.form.formID == al.formID {
				return true
			}
		}
		return false
	}
	st := statusOf(al.link.sessions[al.sessionID])
	return st.needsYou && st.asks == al.needsYou
}

func (a *app) alert(msg alertDecided) tea.Cmd {
	al := msg.alert
	if !msg.shows || a.lock != nil || a.isLookingAt(al) || !a.stillHolds(al) {
		return nil
	}
	if a.focused {
		// Some terminals show no notification while their window is the one in use.
		a.flash("“" + cut(al.title, 30) + "”: " + al.what)
	}
	var cmds []tea.Cmd
	if a.notifies {
		id := al.id()
		a.alerted[id] = al
		cmds = append(cmds, tea.SendNotification(tea.Notification{
			ID: id, Title: cut(clean(al.title).line(), longestAlert), Body: al.what + " · " + al.link.name,
		}))
	}
	// A multiplexer can drop a notification without saying so, but passes a bell on.
	if !a.notifies || a.env.InMultiplexer {
		cmds = append(cmds, tea.Raw("\a"))
	}
	return tea.Batch(cmds...)
}

const longestAlert = 100

// id is the same for every alert about a session, so a newer one replaces it, and has only
// characters a terminal passes back.
func (al alert) id() string {
	sum := sha256.Sum256([]byte(al.link.id() + "\x00" + al.sessionID + "\x00" + al.formID))
	return hex.EncodeToString(sum[:16])
}

// choseAlert opens what a notification the person clicked is about.
func (a *app) choseAlert(id string) tea.Cmd {
	al, ok := a.alerted[id]
	if !ok || a.lock != nil {
		return nil
	}
	if al.formID != "" {
		a.showing = nil
		return nil
	}
	if s, ok := al.link.sessions[al.sessionID]; ok {
		return a.show(entry{link: al.link, session: s})
	}
	return nil
}

// tellInUse tells each runner whether a person is using this, which decides whether this or an app
// shows an alert, and holds pushes to their phone.
func (a *app) tellInUse() tea.Cmd {
	inUse := a.lock == nil && time.Since(a.usedAt) < inUseFor
	var cmds []tea.Cmd
	for _, l := range a.links {
		if l.client == nil || l.toldTo == l.client && l.toldInUse == inUse {
			continue
		}
		l.toldTo, l.toldInUse = l.client, inUse
		// An older runner refuses it, and every alert shows.
		cmds = append(cmds, call(l.client, "notifications/setAtComputer", map[string]any{"atComputer": inUse, "terminal": true},
			func(struct{}, error) tea.Msg { return nil }))
	}
	return tea.Batch(cmds...)
}

// statusesBefore are the statuses of the sessions that news is about to change.
func (l *runnerLink) statusesBefore(list []client.Notification) map[string]status {
	before := map[string]status{}
	for _, n := range list {
		if n.Method != "sessions/changed" {
			continue
		}
		var p sessionsChanged
		_ = json.Unmarshal(n.Params, &p)
		for _, s := range p.Changed {
			if known, ok := l.sessions[s.SessionID]; ok {
				before[s.SessionID] = statusOf(known)
			}
		}
	}
	return before
}
