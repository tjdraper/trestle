package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// SessionOption is one of a session's options, such as its model, and the value it had.
type SessionOption struct {
	ID    string `json:"id"`
	Value string `json:"value"`
}

// KeptOptions are a session's mode and options as the runner last had them.
type KeptOptions struct {
	ModeID string
	// Options are in the order the line lists them, which is the order they're set back in, since
	// one can depend on another, as effort does on the model.
	Options []SessionOption
	KeptAt  time.Time
}

// KeepSessionOptions records a session's mode and options as they are now.
func (s *Store) KeepSessionOptions(ctx context.Context, sessionID string, k KeptOptions) error {
	options, err := json.Marshal(k.Options)
	if err != nil {
		return fmt.Errorf("store: keeping a session's options: %w", err)
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO session_options (session_id, mode_id, options, kept_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (session_id) DO UPDATE SET mode_id = excluded.mode_id, options = excluded.options, kept_at = excluded.kept_at`,
		sessionID, sql.NullString{String: k.ModeID, Valid: k.ModeID != ""}, string(options), k.KeptAt.UnixMilli())
	if err != nil {
		return fmt.Errorf("store: keeping a session's options: %w", err)
	}
	return nil
}

// SessionOptions returns what KeepSessionOptions last recorded for a session, and false when it
// recorded nothing.
func (s *Store) SessionOptions(ctx context.Context, sessionID string) (KeptOptions, bool, error) {
	var mode sql.NullString
	var options string
	var keptAt int64
	err := s.db.QueryRowContext(ctx, "SELECT mode_id, options, kept_at FROM session_options WHERE session_id = ?", sessionID).
		Scan(&mode, &options, &keptAt)
	if errors.Is(err, sql.ErrNoRows) {
		return KeptOptions{}, false, nil
	}
	if err != nil {
		return KeptOptions{}, false, fmt.Errorf("store: reading a session's options: %w", err)
	}
	k := KeptOptions{ModeID: mode.String, KeptAt: time.UnixMilli(keptAt)}
	if err := json.Unmarshal([]byte(options), &k.Options); err != nil {
		return KeptOptions{}, false, fmt.Errorf("store: reading a session's options: %w", err)
	}
	return k, true, nil
}
