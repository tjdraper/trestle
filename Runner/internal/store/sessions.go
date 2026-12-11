package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// SessionMeta is Trestle's own data about a session: where it shows, and its title for a line
// that can't keep one.
type SessionMeta struct {
	FolderID *int64
	Pinned   bool
	Title    string
}

// Folder is one of Trestle's own folders for organizing sessions.
type Folder struct {
	ID   int64
	Name string
}

// SessionMetas returns what the store holds about each of ids that it holds anything about.
func (s *Store) SessionMetas(ctx context.Context, ids []string) (map[string]SessionMeta, error) {
	metas := map[string]SessionMeta{}
	if len(ids) == 0 {
		return metas, nil
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	placeholders := "?" + strings.Repeat(", ?", len(ids)-1)
	query := "SELECT session_id, folder_id, pinned, coalesce(title, '') FROM sessions WHERE session_id IN (" + placeholders + ")" //nolint:gosec // G202: only placeholders are joined in, one per ID.
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: reading sessions: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id string
		var m SessionMeta
		var folder sql.NullInt64
		if err := rows.Scan(&id, &folder, &m.Pinned, &m.Title); err != nil {
			return nil, fmt.Errorf("store: reading sessions: %w", err)
		}
		if folder.Valid {
			m.FolderID = &folder.Int64
		}
		metas[id] = m
	}
	return metas, rows.Err()
}

// OrganizedSessions returns the sessions in the folder, or every pinned session when folderID is
// nil.
func (s *Store) OrganizedSessions(ctx context.Context, folderID *int64) ([]string, error) {
	query, args := "SELECT session_id FROM sessions WHERE pinned = 1", []any{}
	if folderID != nil {
		query, args = "SELECT session_id FROM sessions WHERE folder_id = ?", []any{*folderID}
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: reading sessions: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("store: reading sessions: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// ErrNoFolder is returned for a folder the store doesn't have.
var ErrNoFolder = errors.New("store: no such folder")

// Organize moves the session to folderID, or to no folder when it's nil, when moveFolder is set,
// and pins or unpins it when pinned isn't nil.
func (s *Store) Organize(ctx context.Context, sessionID string, moveFolder bool, folderID *int64, pinned *bool) error {
	if _, err := s.db.ExecContext(ctx, "INSERT INTO sessions (session_id) VALUES (?) ON CONFLICT DO NOTHING", sessionID); err != nil {
		return fmt.Errorf("store: organizing a session: %w", err)
	}
	if moveFolder {
		_, err := s.db.ExecContext(ctx, "UPDATE sessions SET folder_id = ? WHERE session_id = ?", folderID, sessionID)
		if err != nil && strings.Contains(err.Error(), "FOREIGN KEY") {
			return ErrNoFolder
		}
		if err != nil {
			return fmt.Errorf("store: organizing a session: %w", err)
		}
	}
	if pinned != nil {
		if _, err := s.db.ExecContext(ctx, "UPDATE sessions SET pinned = ? WHERE session_id = ?", *pinned, sessionID); err != nil {
			return fmt.Errorf("store: organizing a session: %w", err)
		}
	}
	return nil
}

// SetSessionTitle keeps Trestle's own title for a session whose line can't keep one.
func (s *Store) SetSessionTitle(ctx context.Context, sessionID, title string) error {
	_, err := s.db.ExecContext(ctx,
		"INSERT INTO sessions (session_id, title) VALUES (?, ?) ON CONFLICT (session_id) DO UPDATE SET title = excluded.title",
		sessionID, title)
	if err != nil {
		return fmt.Errorf("store: setting a title: %w", err)
	}
	return nil
}

// ForgetSession removes everything the store holds about a deleted session.
func (s *Store) ForgetSession(ctx context.Context, sessionID string) error {
	for _, q := range []string{
		"DELETE FROM sessions WHERE session_id = ?", "DELETE FROM prompt_keys WHERE session_id = ?",
		"DELETE FROM search_messages WHERE session_id = ?", "DELETE FROM search_sessions WHERE session_id = ?",
		"DELETE FROM attachments WHERE session_id = ?",
	} {
		if _, err := s.db.ExecContext(ctx, q, sessionID); err != nil {
			return fmt.Errorf("store: forgetting a session: %w", err)
		}
	}
	return nil
}

// Folders returns every folder, by name.
func (s *Store) Folders(ctx context.Context) ([]Folder, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, name FROM session_folders ORDER BY name")
	if err != nil {
		return nil, fmt.Errorf("store: listing folders: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var folders []Folder
	for rows.Next() {
		var f Folder
		if err := rows.Scan(&f.ID, &f.Name); err != nil {
			return nil, fmt.Errorf("store: listing folders: %w", err)
		}
		folders = append(folders, f)
	}
	return folders, rows.Err()
}

// SaveFolder adds a folder when id is nil, and renames the folder with id otherwise.
func (s *Store) SaveFolder(ctx context.Context, id *int64, name string) (Folder, error) {
	if id == nil {
		f := Folder{Name: name}
		if err := s.db.QueryRowContext(ctx, "INSERT INTO session_folders (name) VALUES (?) RETURNING id", name).Scan(&f.ID); err != nil {
			return Folder{}, fmt.Errorf("store: adding a folder: %w", err)
		}
		return f, nil
	}
	res, err := s.db.ExecContext(ctx, "UPDATE session_folders SET name = ? WHERE id = ?", name, *id)
	if err != nil {
		return Folder{}, fmt.Errorf("store: renaming a folder: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Folder{}, ErrNoFolder
	}
	return Folder{ID: *id, Name: name}, nil
}

// DeleteFolder deletes the folder, and its sessions go back to no folder.
func (s *Store) DeleteFolder(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM session_folders WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("store: deleting a folder: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoFolder
	}
	return nil
}

// promptKeyLife is how long a prompt's idempotency key is remembered (Protocol/spec.md §9).
const promptKeyLife = 24 * time.Hour

// ReservePromptKey records a prompt's idempotency key, and reports whether the session already
// had it. Keys older than a day are forgotten first.
func (s *Store) ReservePromptKey(ctx context.Context, sessionID, key string, now time.Time) (seen bool, err error) {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM prompt_keys WHERE sent_at < ?", now.Add(-promptKeyLife).Unix()); err != nil {
		return false, fmt.Errorf("store: forgetting old prompt keys: %w", err)
	}
	res, err := s.db.ExecContext(ctx,
		"INSERT INTO prompt_keys (session_id, key, sent_at) VALUES (?, ?, ?) ON CONFLICT DO NOTHING", sessionID, key, now.Unix())
	if err != nil {
		return false, fmt.Errorf("store: recording a prompt key: %w", err)
	}
	n, err := res.RowsAffected()
	return n == 0, err
}

// ReleasePromptKey forgets a key whose prompt never reached the line, so sending it again works.
func (s *Store) ReleasePromptKey(ctx context.Context, sessionID, key string) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM prompt_keys WHERE session_id = ? AND key = ?", sessionID, key); err != nil {
		return fmt.Errorf("store: releasing a prompt key: %w", err)
	}
	return nil
}
