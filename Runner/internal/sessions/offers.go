package sessions

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/lines"
	"github.com/tjdraper/trestle/Runner/internal/store"
)

// restoreOffers gives each line what it last offered a session, which the store keeps so a client
// can show a session's options and commands before one is open, even after a restart
// (Protocol/spec.md §6).
func (m *Coordinator) restoreOffers() {
	offers, err := m.store.LineOffers(m.ctx)
	if err != nil {
		m.log.Warn("couldn't read what lines offered", "error", err)
		return
	}
	for id, o := range offers {
		if l := m.lines.Line(id); l != nil {
			l.Restore(lines.Offered{ACP: o.ACP, ACPFromNew: o.ACPFromNew, Commands: o.Commands, HarnessVersion: o.HarnessVersion})
		}
	}
}

// offerACP records the line's answer to session/new, fromNew, or session/load.
func (m *Coordinator) offerACP(l *lines.Line, answer map[string]json.RawMessage, fromNew bool) {
	answer = maps.Clone(answer)
	delete(answer, "sessionId")
	if answer == nil {
		answer = map[string]json.RawMessage{}
	}
	raw, err := json.Marshal(answer)
	if err != nil {
		return
	}
	if _, changed := l.OfferACP(raw, fromNew); changed {
		m.keepOffer(l)
	}
}

// offerCommands records the commands of an available_commands_update.
func (m *Coordinator) offerCommands(l *lines.Line, update json.RawMessage) {
	var u struct {
		AvailableCommands json.RawMessage `json:"availableCommands"`
	}
	if json.Unmarshal(update, &u) != nil || len(u.AvailableCommands) == 0 {
		return
	}
	if _, changed := l.OfferCommands(u.AvailableCommands); changed {
		m.keepOffer(l)
	}
}

// keepOffer stores what the line offers now, one line at a time, so an older offer written
// late, such as by commands arriving alongside session/new's answer, can't replace a newer one.
func (m *Coordinator) keepOffer(l *lines.Line) {
	m.keepingOffers.Lock()
	defer m.keepingOffers.Unlock()
	o := l.Info().Offered
	if o == nil {
		return
	}
	if err := m.store.SetLineOffer(m.ctx, l.ID(), store.LineOffer{
		ACP: o.ACP, ACPFromNew: o.ACPFromNew, Commands: o.Commands, HarnessVersion: o.HarnessVersion,
	}); err != nil {
		m.log.Warn("couldn't keep what a line offered", "lineId", l.ID(), "error", err)
	}
}

// commandsWait is how long a refresh waits for the commands the line sends after session/new
// before it closes the session.
const commandsWait = 5 * time.Second

// refreshOfferIfStale refreshes what a running line offers when its harness's version isn't the
// one its offer came from, such as after the harness's own updater added a model, which a client
// would otherwise show only once the next session started. It tries once for each version, so a
// line that can't open a session isn't asked again on each of its changes.
func (m *Coordinator) refreshOfferIfStale(l *lines.Line, info lines.Info) {
	if m.OfferFolder == "" || info.State != lines.StateRunning || info.Harness == nil || info.Harness.Version == "" {
		return
	}
	if info.Offered != nil && info.Offered.ACPFromNew && info.Offered.HarnessVersion == info.Harness.Version {
		return
	}
	if _, support, ok := l.Capabilities(); !ok || !support.Close {
		return
	}
	m.mu.Lock()
	if m.offersTried[l] == info.Harness.Version {
		m.mu.Unlock()
		return
	}
	m.offersTried[l] = info.Harness.Version
	m.mu.Unlock()
	m.wg.Go(func() { m.refreshOffer(l) })
}

// offerRefresh is a session the runner opened to refresh what its line offers. Its commands can
// come before session/new's answer gives its ID.
type offerRefresh struct {
	harnessID string
	commands  chan struct{}
	got       bool
}

// refreshOffer opens a session in an empty folder and closes it without a prompt, so the line
// offers what its harness does now. No prompt means no model is asked anything. Claude Code keeps
// no transcript of such a session, but does keep an empty folder for each folder one ran in, so
// every refresh uses the same one.
func (m *Coordinator) refreshOffer(l *lines.Line) {
	started := time.Now()
	ctx, cancel := context.WithTimeout(m.ctx, time.Minute)
	defer cancel()
	if err := os.MkdirAll(m.OfferFolder, 0o700); err != nil {
		m.log.Warn("couldn't refresh what a line offers", "lineId", l.ID(), "error", err)
		return
	}

	r := &offerRefresh{commands: make(chan struct{})}
	m.mu.Lock()
	m.refreshing[l] = r
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.refreshing, l)
		m.mu.Unlock()
	}()

	var res map[string]json.RawMessage
	if err := l.Call(ctx, "session/new", withSessionMeta(l, map[string]any{"cwd": m.OfferFolder, "mcpServers": []any{}}), &res); err != nil {
		m.log.Warn("couldn't refresh what a line offers", "lineId", l.ID(), "error", err)
		return
	}
	var harnessID string
	if json.Unmarshal(res["sessionId"], &harnessID) != nil || harnessID == "" {
		m.log.Warn("couldn't refresh what a line offers, since session/new answered no session", "lineId", l.ID())
		return
	}
	m.mu.Lock()
	r.harnessID = harnessID
	m.mu.Unlock()
	m.offerACP(l, res, true)

	select {
	case <-r.commands:
	case <-time.After(commandsWait):
	case <-ctx.Done():
	}
	if err := l.Call(ctx, "session/close", map[string]any{"sessionId": harnessID}, nil); err != nil {
		m.log.Warn("couldn't close the session that refreshed what a line offers", "lineId", l.ID(), "error", err)
	}
	m.log.Info("refreshed what a line offers", "lineId", l.ID(), "duration", time.Since(started).Round(time.Millisecond))
}

// refreshNotified takes the commands of a session opened to refresh what the line offers, and
// reports whether the notification was about that session, which no client sees. Before
// session/new answers, a session the runner doesn't know may be it.
func (m *Coordinator) refreshNotified(l *lines.Line, harnessID, kind string, update json.RawMessage) bool {
	m.mu.Lock()
	r := m.refreshing[l]
	if r == nil || r.harnessID != "" && r.harnessID != harnessID {
		m.mu.Unlock()
		return false
	}
	known := m.sessions[l.ID()+":"+harnessID] != nil
	take := kind == "available_commands_update" && !r.got && !known
	if take {
		r.got = true
	}
	ours := r.harnessID == harnessID
	m.mu.Unlock()
	if take {
		m.offerCommands(l, update)
		close(r.commands)
	}
	return ours
}
