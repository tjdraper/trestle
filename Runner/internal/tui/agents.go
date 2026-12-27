package tui

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/tjdraper/trestle/Runner/internal/client"
)

const codeUpdateFailed = 1025

// updateWithin is longer than the 5 minutes a runner gives a harness's updater.
const updateWithin = 6 * time.Minute

// shownOutput is how many of a failed update's last lines show.
const shownOutput = 8

// harnessUpdate is an update a person started here, or how it failed.
type harnessUpdate struct {
	since   time.Time
	failure string
}

func (l line) needsLogin() bool {
	return l.State == "running" && (l.Login.State == "unauthenticated" || l.Login.State == "unknown")
}

func (l line) canUpdate() bool {
	return l.Harness.Updatable && (l.Harness.Latest != "" || l.State == "harnessTooOld")
}

func (l line) summary() string {
	h := l.Harness
	switch l.State {
	case "starting":
		return "Starting…"
	case "restarting":
		return "Restarting after a crash…"
	case "crashed":
		return "Crashed, and keeps crashing"
	case "harnessMissing":
		return "Not found"
	case "harnessTooOld":
		return "Too old"
	}
	var facts []string
	if v := h.Version.line(); v != "" {
		facts = append(facts, "Version "+v)
	}
	switch l.Login.State {
	case "authenticated":
		facts = append(facts, "Logged in")
	case "unauthenticated":
		facts = append(facts, "Not logged in")
	case "not_required":
		facts = append(facts, "No login needed")
	default:
		facts = append(facts, "Login not checked yet")
	}
	return strings.Join(facts, " · ")
}

func (p *settingsPage) agentRows(now time.Time) []settingRow {
	l := p.link
	if len(l.lines) == 0 {
		return []settingRow{{id: "agents", title: "This runner has no agents."}}
	}
	var rows []settingRow
	for _, ln := range l.lines {
		id := "agent/" + ln.LineID
		r := settingRow{id: id, title: ln.Name.line(), value: ln.summary()}
		if ln.State == "harnessMissing" || ln.State == "harnessTooOld" || ln.State == "crashed" {
			for _, n := range l.lineNotices(ln, id, now) {
				r.about, r.does, r.do = n.detail, n.does, n.do
			}
		}
		if ln.needsLogin() {
			r.does, r.do = "Log in…", func() tea.Cmd { return p.logIn(ln) }
		}
		rows = append(rows, r)

		u := l.updates[ln.LineID]
		if ln.State == "harnessTooOld" || u == nil && !ln.canUpdate() {
			continue
		}
		update := settingRow{id: id + "/update", title: "  Update available", value: ln.Harness.Latest.line()}
		switch {
		case u != nil && u.failure == "":
			update.title, update.value = "  Updating…", now.Sub(u.since).Truncate(time.Second).String()
		case ln.canUpdate():
			update.does, update.do = "Update…", func() tea.Cmd { return p.askToUpdate(ln) }
		}
		if u != nil {
			update.failure = u.failure
		}
		rows = append(rows, update)
	}
	return rows
}

func (p *settingsPage) askToUpdate(ln line) tea.Cmd {
	l := p.link
	to := ""
	if latest := ln.Harness.Latest.line(); latest != "" {
		to = " to " + latest
	}
	return p.confirm("Update "+ln.Name.line()+" on "+l.name+to+"? It runs "+ln.Name.line()+"’s own updater there.", func() tea.Cmd { return l.update(ln) })
}

func (l *runnerLink) update(ln line) tea.Cmd {
	if u := l.updates[ln.LineID]; u != nil && u.failure == "" {
		return nil
	}
	if l.updates == nil {
		l.updates = map[string]*harnessUpdate{}
	}
	u := &harnessUpdate{since: time.Now()}
	l.updates[ln.LineID] = u
	c := l.client
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), updateWithin)
		defer cancel()
		err := client.ErrClosed
		if c != nil {
			err = c.Call(ctx, "line/harness/update", map[string]any{"lineId": ln.LineID, "byPerson": true}, nil)
		}
		return then(func() tea.Cmd {
			switch {
			case l.updates[ln.LineID] != u:
			case err == nil, errors.Is(err, client.ErrClosed):
				// The updater goes on without this connection, and the line says its version once it's back.
				delete(l.updates, ln.LineID)
			default:
				u.failure = updateFailure(ln.Name.line(), err)
			}
			return nil
		})
	}
}

func updateFailure(name string, err error) string {
	var e *client.Error
	if !errors.As(err, &e) || e.Code != codeUpdateFailed {
		return name + " didn’t update: " + reason(err)
	}
	var data struct {
		Output cleanText `json:"output"`
	}
	_ = json.Unmarshal(e.Data, &data)
	said := strings.Split(strings.TrimSpace(string(data.Output)), "\n")
	if said[0] == "" {
		return name + " didn’t update: " + reason(err)
	}
	return name + " didn’t update. It said:\n" + strings.Join(said[max(len(said)-shownOutput, 0):], "\n")
}
