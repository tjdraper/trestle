package store

import (
	"context"
	"fmt"
	"time"
)

// HeldPush is a push held back for a session that finished.
type HeldPush struct {
	SessionID string
	// What is how the session ended, in a word or two.
	What       string
	FinishedAt time.Time
}

// HoldPush keeps a push held back, replacing any the session had.
func (s *Store) HoldPush(ctx context.Context, p HeldPush) error {
	if _, err := s.db.ExecContext(ctx, `INSERT INTO held_pushes (session_id, what, finished_at) VALUES (?, ?, ?)
		ON CONFLICT (session_id) DO UPDATE SET what = excluded.what, finished_at = excluded.finished_at`,
		p.SessionID, p.What, p.FinishedAt.UnixMilli()); err != nil {
		return fmt.Errorf("store: keeping a held push: %w", err)
	}
	return nil
}

// DropHeldPush forgets the push held back for a session, unless it's for a turn that ended after
// finishedAt.
func (s *Store) DropHeldPush(ctx context.Context, sessionID string, finishedAt time.Time) error {
	if _, err := s.db.ExecContext(ctx,
		"DELETE FROM held_pushes WHERE session_id = ? AND finished_at <= ?", sessionID, finishedAt.UnixMilli()); err != nil {
		return fmt.Errorf("store: forgetting a held push: %w", err)
	}
	return nil
}

// HeldPushes returns every push held back, the oldest first.
func (s *Store) HeldPushes(ctx context.Context) ([]HeldPush, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT session_id, what, finished_at FROM held_pushes ORDER BY finished_at")
	if err != nil {
		return nil, fmt.Errorf("store: listing held pushes: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var held []HeldPush
	for rows.Next() {
		var p HeldPush
		var finishedAt int64
		if err := rows.Scan(&p.SessionID, &p.What, &finishedAt); err != nil {
			return nil, fmt.Errorf("store: listing held pushes: %w", err)
		}
		p.FinishedAt = time.UnixMilli(finishedAt)
		held = append(held, p)
	}
	return held, rows.Err()
}
