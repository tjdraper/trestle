package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// IndexedSession is where the search index's last read of a session ended: the session's
// updatedAt as its line listed it then, and the line's cursor to read on from, which is "" when
// the next read starts again from the beginning.
type IndexedSession struct {
	UpdatedAt string
	Cursor    string
}

// IndexedMessage is one message in the search index.
type IndexedMessage struct {
	// MessageID is the line's ID for the message, or "" when it gave none.
	MessageID string
	Role      string
	Text      string
}

// Match is a session's best matching message.
type Match struct {
	SessionID string
	message   int64
}

// SnippetPart is part of a snippet, which matched the query or didn't.
type SnippetPart struct {
	Text  string `json:"text"`
	Match bool   `json:"match,omitempty"`
}

// The marks around a match in a snippet. Indexed text has its control characters replaced, so
// neither can come from a message.
const (
	matchStart = "\x01"
	matchEnd   = "\x02"
)

// IndexedSessions returns where the index's last read of each session it holds ended.
func (s *Store) IndexedSessions(ctx context.Context) (map[string]IndexedSession, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT session_id, updated_at, cursor FROM search_sessions")
	if err != nil {
		return nil, fmt.Errorf("store: reading the search index: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]IndexedSession{}
	for rows.Next() {
		var id string
		var is IndexedSession
		if err := rows.Scan(&id, &is.UpdatedAt, &is.Cursor); err != nil {
			return nil, fmt.Errorf("store: reading the search index: %w", err)
		}
		out[id] = is
	}
	return out, rows.Err()
}

// IndexSession adds a session's messages to the index, replacing those it had when replace is
// set, and records where the read ended.
func (s *Store) IndexSession(ctx context.Context, sessionID string, replace bool, messages []IndexedMessage, at IndexedSession) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: indexing a session: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if replace {
		if _, err := tx.ExecContext(ctx, "DELETE FROM search_messages WHERE session_id = ?", sessionID); err != nil {
			return fmt.Errorf("store: indexing a session: %w", err)
		}
	}
	for _, m := range messages {
		var messageID any
		if m.MessageID != "" {
			messageID = m.MessageID
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO search_messages (session_id, message_id, role, text) VALUES (?, ?, ?, ?)",
			sessionID, messageID, m.Role, withoutControls(m.Text)); err != nil {
			return fmt.Errorf("store: indexing a session: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO search_sessions (session_id, updated_at, cursor) VALUES (?, ?, ?)
		ON CONFLICT (session_id) DO UPDATE SET updated_at = excluded.updated_at, cursor = excluded.cursor`,
		sessionID, at.UpdatedAt, at.Cursor); err != nil {
		return fmt.Errorf("store: indexing a session: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: indexing a session: %w", err)
	}
	return nil
}

// ForgetIndexed removes a session from the search index.
func (s *Store) ForgetIndexed(ctx context.Context, sessionID string) error {
	for _, q := range []string{"DELETE FROM search_messages WHERE session_id = ?", "DELETE FROM search_sessions WHERE session_id = ?"} {
		if _, err := s.db.ExecContext(ctx, q, sessionID); err != nil {
			return fmt.Errorf("store: removing a session from the search index: %w", err)
		}
	}
	return nil
}

// withoutControls replaces control characters other than tabs and line breaks with spaces, so
// none can be taken for a snippet's marks.
func withoutControls(text string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\t' && r != '\n' && r != '\r' {
			return ' '
		}
		return r
	}, text)
}

// Search returns the best matching message of each session with one, best first, for an FTS5
// query.
func (s *Store) Search(ctx context.Context, query string) ([]Match, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT m.session_id, m.id FROM search_text
		JOIN search_messages m ON m.id = search_text.rowid
		WHERE search_text MATCH ? ORDER BY search_text.rank`, query)
	if err != nil {
		return nil, fmt.Errorf("store: searching: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var matches []Match
	seen := map[string]bool{}
	for rows.Next() {
		var m Match
		if err := rows.Scan(&m.SessionID, &m.message); err != nil {
			return nil, fmt.Errorf("store: searching: %w", err)
		}
		if !seen[m.SessionID] {
			seen[m.SessionID] = true
			matches = append(matches, m)
		}
	}
	return matches, rows.Err()
}

// Snippet returns a match's message ID, which is "" when the line gave none, its role, and the
// part of it that matched the query.
func (s *Store) Snippet(ctx context.Context, query string, m Match) (messageID, role string, snippet []SnippetPart, err error) {
	var id sql.NullString
	var marked string
	err = s.db.QueryRowContext(ctx, `SELECT m.message_id, m.role, snippet(search_text, 0, ?, ?, '…', 24) FROM search_text
		JOIN search_messages m ON m.id = search_text.rowid
		WHERE search_text MATCH ? AND search_text.rowid = ?`, matchStart, matchEnd, query, m.message).Scan(&id, &role, &marked)
	if err != nil {
		return "", "", nil, fmt.Errorf("store: making a snippet: %w", err)
	}
	return id.String, role, snippetParts(marked), nil
}

// snippetParts splits a snippet at its marks.
func snippetParts(marked string) []SnippetPart {
	parts := []SnippetPart{}
	for marked != "" {
		before, rest, found := strings.Cut(marked, matchStart)
		if before != "" {
			parts = append(parts, SnippetPart{Text: before})
		}
		if !found {
			break
		}
		match, after, _ := strings.Cut(rest, matchEnd)
		if match != "" {
			parts = append(parts, SnippetPart{Text: match, Match: true})
		}
		marked = after
	}
	return parts
}
