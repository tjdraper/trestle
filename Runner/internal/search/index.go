// Package search keeps the runner's full-text index of its sessions' messages, and answers
// sessions/search from it (Protocol/spec.md §8, Search).
package search

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/sessions"
	"github.com/tjdraper/trestle/Runner/internal/store"
)

// Index keeps the search index up to date.
type Index struct {
	store    *store.Store
	sessions *sessions.Coordinator
	log      *slog.Logger

	// every is how often the index looks for sessions that changed outside the runner, such as
	// in a terminal.
	every time.Duration

	indexing atomic.Bool
	wake     chan struct{}

	mu    sync.Mutex
	ended map[string]bool
}

// New makes an index of the coordinator's sessions, kept in db.
func New(db *store.Store, coordinator *sessions.Coordinator, log *slog.Logger) *Index {
	return &Index{
		store: db, sessions: coordinator, log: log,
		every: 30 * time.Second,
		wake:  make(chan struct{}, 1),
		ended: map[string]bool{},
	}
}

// TurnEnded learns that a turn of a session the runner has open has ended, so its messages are
// indexed from what the runner holds.
func (x *Index) TurnEnded(sessionID string) {
	x.mu.Lock()
	x.ended[sessionID] = true
	x.mu.Unlock()
	select {
	case x.wake <- struct{}{}:
	default:
	}
}

// Run keeps the index up to date until ctx is cancelled.
func (x *Index) Run(ctx context.Context) {
	t := time.NewTicker(x.every)
	defer t.Stop()
	x.indexStored(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-x.wake:
			x.indexEnded(ctx)
		case <-t.C:
			x.indexEnded(ctx)
			x.indexStored(ctx)
		}
	}
}

// indexEnded indexes the sessions whose turns ended, from the events the runner holds of them.
// One whose oldest events the runner has dropped is indexed once it's closed and read again.
func (x *Index) indexEnded(ctx context.Context) {
	x.mu.Lock()
	ended := x.ended
	x.ended = map[string]bool{}
	x.mu.Unlock()
	for id := range ended {
		updates, all := x.sessions.HeldUpdates(id)
		if !all {
			continue
		}
		var c collector
		for _, u := range updates {
			var kind struct {
				SessionUpdate string `json:"sessionUpdate"`
			}
			_ = json.Unmarshal(u, &kind)
			c.add(kind.SessionUpdate, u)
		}
		// No updatedAt or cursor, so the session is read again from the start once it's closed.
		if err := x.store.IndexSession(ctx, id, true, c.messages(), store.IndexedSession{}); err != nil {
			x.log.Warn("couldn't index a session", "error", err)
		}
	}
}

// indexStored reads into the index every session that changed since its last read, and drops
// those their line no longer lists.
func (x *Index) indexStored(ctx context.Context) {
	stored, listed := x.sessions.StoredSessions(ctx)
	indexed, err := x.store.IndexedSessions(ctx)
	if err != nil {
		x.log.Warn("couldn't read the search index", "error", err)
		return
	}
	present := map[string]bool{}
	var todo []sessions.Stored
	for _, s := range stored {
		present[s.SessionID] = true
		at, ok := indexed[s.SessionID]
		if s.Open || ok && s.UpdatedAt != "" && at.UpdatedAt == s.UpdatedAt {
			continue
		}
		todo = append(todo, s)
	}
	for id := range indexed {
		lineID, _, _ := strings.Cut(id, ":")
		if slices.Contains(listed, lineID) && !present[id] {
			if err := x.store.ForgetIndexed(ctx, id); err != nil {
				x.log.Warn("couldn't remove a session from the search index", "error", err)
			}
		}
	}
	if len(todo) == 0 {
		return
	}

	x.indexing.Store(true)
	defer x.indexing.Store(false)
	started, read := time.Now(), 0
	for _, s := range todo {
		if ctx.Err() != nil {
			return
		}
		if x.read(ctx, s, indexed[s.SessionID].Cursor) {
			read++
		}
	}
	x.log.Info("indexed sessions", "changed", len(todo), "read", read, "duration", time.Since(started).Round(time.Millisecond))
}

// read reads what a session gained since cursor into the index, or all of it when there's no
// cursor or the line can't read on from it, and reports whether it did.
func (x *Index) read(ctx context.Context, s sessions.Stored, cursor string) bool {
	var c collector
	next, err := x.sessions.ReadStored(ctx, s.SessionID, cursor, c.add)
	if errors.Is(err, sessions.ErrInvalidCursor) {
		c, cursor = collector{}, ""
		next, err = x.sessions.ReadStored(ctx, s.SessionID, "", c.add)
	}
	lineID, _, _ := strings.Cut(s.SessionID, ":")
	var e *sessions.Error
	switch {
	case errors.Is(err, sessions.ErrOpen):
		return false
	case errors.As(err, &e):
		x.log.Warn("couldn't read a session to index it", "lineId", lineID, "code", e.Code)
		return false
	case err != nil:
		x.log.Warn("couldn't read a session to index it", "lineId", lineID, "error", err)
		return false
	}
	// A read that gives no cursor sent the session from the start, even when asked to read on.
	replace := cursor == "" || next == ""
	at := store.IndexedSession{UpdatedAt: s.UpdatedAt, Cursor: next}
	if err := x.store.IndexSession(ctx, s.SessionID, replace, c.messages(), at); err != nil {
		x.log.Warn("couldn't index a session", "error", err)
		return false
	}
	return true
}

// collector gathers a session's user and agent messages from its ACP updates, joining each
// message's chunks.
type collector struct {
	msgs []store.IndexedMessage
	// broken is whether something other than a message came since the last chunk, so a chunk
	// without a messageId starts a new message.
	broken bool
}

var roles = map[string]string{"user_message_chunk": "user", "agent_message_chunk": "agent"}

func (c *collector) add(kind string, update json.RawMessage) {
	role := roles[kind]
	if role == "" {
		c.broken = true
		return
	}
	var u struct {
		MessageID string `json:"messageId"`
		Content   struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if json.Unmarshal(update, &u) != nil || u.Content.Type != "text" {
		return
	}
	if n := len(c.msgs); n > 0 {
		last := &c.msgs[n-1]
		sameID := u.MessageID != "" && u.MessageID == last.MessageID
		unnamed := u.MessageID == "" && last.MessageID == "" && !c.broken
		if last.Role == role && (sameID || unnamed) {
			last.Text += u.Content.Text
			c.broken = false
			return
		}
	}
	c.msgs = append(c.msgs, store.IndexedMessage{MessageID: u.MessageID, Role: role, Text: u.Content.Text})
	c.broken = false
}

// messages are the messages gathered, without those that hold no text.
func (c *collector) messages() []store.IndexedMessage {
	return slices.DeleteFunc(c.msgs, func(m store.IndexedMessage) bool { return strings.TrimSpace(m.Text) == "" })
}
