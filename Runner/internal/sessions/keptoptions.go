package sessions

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/store"
)

// A session's mode and options, such as its model and effort, are kept in the store when it starts,
// whenever they change, and when the runner closes it. Claude Code keeps no effort with a session,
// and the Claude adapter loads one with the model from Claude Code's settings, when they name one,
// whatever model it had. Opening the session read only shows the kept ones, and loading it again
// sets back any the line came back without.

// keptGrace is how much later than the options were kept the session can have changed for its kept
// oversight to be set back. Past it, a terminal may have used the session with more oversight.
// The rest are set back however long ago they were kept, since the line has nothing better.
const keptGrace = 10 * time.Second

// keepOptionsLocked records the session's mode and options as they are now, when the line has
// told the runner them.
func (s *Session) keepOptionsLocked() {
	// A load brings the line's own values, which the kept ones are set back over once it's done.
	if s.loading || s.restoring || s.m.store == nil {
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

// keptOptions returns the session's kept mode and options, without those that change oversight when
// the session changed well after they were kept.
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
	if changedSince(k, updated) {
		oversight := s.line.Manifest().Oversight
		k.ModeID = ""
		k.Options = slices.DeleteFunc(k.Options, func(o store.SessionOption) bool {
			_, changesOversight := oversight.ConfigOptions[o.ID]
			return changesOversight
		})
	}
	return k, true
}

// changedSince is whether a session last updated at updated changed well after k was kept.
func changedSince(k store.KeptOptions, updated string) bool {
	t, err := time.Parse(time.RFC3339Nano, updated)
	return err == nil && t.After(k.KeptAt.Add(keptGrace))
}

// keptThroughTitle returns what keeps a closed session's options current once its title is set,
// since the harness counts a new title as a change to the session.
func (m *Coordinator) keptThroughTitle(ctx context.Context, s *Session) func() {
	nothing := func() {}
	s.mu.Lock()
	inLine := s.inLine
	s.mu.Unlock()
	if inLine {
		return nothing
	}
	k, found, err := m.store.SessionOptions(ctx, s.id)
	if err != nil || !found {
		return nothing
	}
	r, found, e := m.indexRow(ctx, s.line, s.harnessID)
	if e != nil || !found || changedSince(k, r.UpdatedAt) {
		return nothing
	}
	return func() {
		k.KeptAt = time.Now()
		if err := m.store.KeepSessionOptions(ctx, s.id, k); err != nil {
			m.log.Warn("couldn't keep a session's options", "error", err)
		}
	}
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
// without, model first, since effort depends on it. It returns whether the session has them all.
func (m *Coordinator) restoreKeptOptions(ctx context.Context, s *Session) bool {
	k, ok := m.keptOptions(ctx, s)
	if !ok {
		return true
	}
	restored, complete := 0, true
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
			complete = false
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
			complete = false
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
	return complete
}
