package sessions

import (
	"context"
	"encoding/json"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/store"
)

// A session's mode and options, such as its model and effort, are kept in the store whenever they
// change and when the runner closes the session, since closing an idle one would otherwise lose
// what Claude Code keeps no record of, such as its effort. Opening the session read only shows
// them, and loading it again sets back any the line came back without.

// keptGrace is how much later than the options were kept the session can have changed and still
// be the one they were kept for. Past it, something else, such as a terminal, used the session
// since, and its own choices stand.
const keptGrace = 10 * time.Second

// keepOptionsLocked records the session's mode and options as they are now, when the line has
// told the runner them.
func (s *Session) keepOptionsLocked() {
	// A load brings the line's own values, which the kept ones are set back over once it's done.
	if s.loading || s.m.store == nil {
		return
	}
	k, ok := s.currentOptionsLocked()
	if !ok {
		return
	}
	k.KeptAt = time.Now()
	// The store outlives the coordinator's context during shutdown, when a line stopping keeps
	// its sessions' options.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.m.store.KeepSessionOptions(ctx, s.id, k); err != nil {
		s.m.log.Warn("couldn't keep a session's options", "error", err)
	}
}

// currentOptionsLocked is the session's mode and options in the order the line lists them.
func (s *Session) currentOptionsLocked() (store.KeptOptions, bool) {
	var listed []struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(s.acp["configOptions"], &listed) != nil || len(listed) == 0 {
		return store.KeptOptions{}, false
	}
	k := store.KeptOptions{ModeID: s.modeID}
	for _, o := range listed {
		if value, ok := s.options[o.ID]; ok {
			k.Options = append(k.Options, store.SessionOption{ID: o.ID, Value: value})
		}
	}
	return k, len(k.Options) > 0 || k.ModeID != ""
}

// keptOptions returns the session's kept mode and options, unless the session changed well after
// they were kept.
func (m *Coordinator) keptOptions(ctx context.Context, s *Session) (store.KeptOptions, bool) {
	k, found, err := m.store.SessionOptions(ctx, s.id)
	if err != nil {
		m.log.Warn("couldn't read a session's kept options", "error", err)
		return store.KeptOptions{}, false
	}
	if !found {
		return store.KeptOptions{}, false
	}
	s.mu.Lock()
	updated := s.updatedAt
	s.mu.Unlock()
	if t, err := time.Parse(time.RFC3339Nano, updated); err == nil && t.After(k.KeptAt.Add(keptGrace)) {
		return store.KeptOptions{}, false
	}
	return k, true
}

// showKeptOptions gives a session that isn't open in its line its kept mode and options, on the
// line's last offer, so a client opening it read only shows what it had rather than the defaults.
func (m *Coordinator) showKeptOptions(ctx context.Context, s *Session) {
	k, ok := m.keptOptions(ctx, s)
	if !ok {
		return
	}
	offered := s.line.Info().Offered
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.inLine || len(s.acp["configOptions"]) > 0 || offered == nil {
		return
	}
	var acp map[string]json.RawMessage
	if json.Unmarshal(offered.ACP, &acp) != nil {
		return
	}
	s.acp = acp
	if s.options == nil {
		s.options = map[string]string{}
	}
	for _, o := range k.Options {
		s.options[o.ID] = o.Value
	}
	if k.ModeID != "" {
		s.modeID = k.ModeID
	}
}

// restoreKeptOptions sets back the kept options and mode a session came back from its line
// without, model first, since effort depends on it.
func (m *Coordinator) restoreKeptOptions(ctx context.Context, s *Session) {
	k, ok := m.keptOptions(ctx, s)
	if !ok {
		return
	}
	restored := 0
	for _, o := range k.Options {
		s.mu.Lock()
		current, offered := s.options[o.ID]
		s.mu.Unlock()
		if !offered || current == o.Value {
			continue
		}
		var res struct {
			ConfigOptions json.RawMessage `json:"configOptions"`
		}
		params := map[string]any{"sessionId": s.harnessID, "configId": o.ID, "value": o.Value}
		if err := s.line.Call(ctx, "session/set_config_option", params, &res); err != nil {
			m.log.Warn("couldn't set back a session's option", "configId", o.ID, "error", fromLine(s.line.ID(), err).Message)
			continue
		}
		s.mu.Lock()
		s.optionChangedLocked(o.ID, o.Value, res.ConfigOptions)
		s.mu.Unlock()
		restored++
	}
	s.mu.Lock()
	mode := s.modeID
	s.mu.Unlock()
	if k.ModeID != "" && k.ModeID != mode {
		if err := s.line.Call(ctx, "session/set_mode", map[string]any{"sessionId": s.harnessID, "modeId": k.ModeID}, nil); err != nil {
			m.log.Warn("couldn't set back a session's mode", "error", fromLine(s.line.ID(), err).Message)
		} else {
			s.mu.Lock()
			s.modeChangedLocked(k.ModeID)
			s.mu.Unlock()
			restored++
		}
	}
	if restored > 0 {
		m.log.Info("set back a session's options", "lineId", s.line.ID(), "count", restored)
	}
}
