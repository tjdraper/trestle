package store

import (
	"bytes"
	"compress/flate"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Imported is a session brought in from a harness Trestle has no line for, which the runner keeps
// itself (§14 of the plan).
type Imported struct {
	SessionID string
	// Source is where it came from, such as amp, and SourceName that name for a person.
	Source     string
	SourceName string
	// SourceID is its ID there, and Revision what the importer compares to tell whether it changed.
	SourceID  string
	Revision  string
	Title     string
	Cwd       string
	UpdatedAt string
	// Deleted is whether a person deleted it here, so importing again doesn't bring it back.
	Deleted bool
}

const importedColumns = "session_id, source, source_name, source_id, revision, title, cwd, updated_at, deleted"

func scanImported(row interface{ Scan(dest ...any) error }) (Imported, error) {
	var i Imported
	err := row.Scan(&i.SessionID, &i.Source, &i.SourceName, &i.SourceID, &i.Revision, &i.Title, &i.Cwd, &i.UpdatedAt, &i.Deleted)
	return i, err
}

// ImportedSessions returns every imported session, those deleted here included.
func (s *Store) ImportedSessions(ctx context.Context) ([]Imported, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+importedColumns+" FROM imported_sessions")
	if err != nil {
		return nil, fmt.Errorf("store: listing imported sessions: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var all []Imported
	for rows.Next() {
		i, err := scanImported(rows)
		if err != nil {
			return nil, fmt.Errorf("store: listing imported sessions: %w", err)
		}
		all = append(all, i)
	}
	return all, rows.Err()
}

// ImportedSession returns an imported session, and whether there is one that isn't deleted.
func (s *Store) ImportedSession(ctx context.Context, sessionID string) (Imported, bool, error) {
	i, err := scanImported(s.db.QueryRowContext(ctx, "SELECT "+importedColumns+" FROM imported_sessions WHERE session_id = ? AND NOT deleted", sessionID))
	if errors.Is(err, sql.ErrNoRows) {
		return Imported{}, false, nil
	}
	if err != nil {
		return Imported{}, false, fmt.Errorf("store: reading an imported session: %w", err)
	}
	return i, true, nil
}

// StageImport adds updates to an import under way, after those it has.
func (s *Store) StageImport(ctx context.Context, importID string, updates []json.RawMessage) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: importing a session: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, u := range updates {
		packed, err := pack(u)
		if err != nil {
			return fmt.Errorf("store: importing a session: %w", err)
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO import_staging (import_id, body) VALUES (?, ?)", importID, packed); err != nil {
			return fmt.Errorf("store: importing a session: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: importing a session: %w", err)
	}
	return nil
}

// FinishImport makes what was staged the whole of the session, in place of any it had.
func (s *Store) FinishImport(ctx context.Context, importID string, i Imported) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: finishing an import: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, step := range []struct {
		query string
		args  []any
	}{
		{"DELETE FROM imported_updates WHERE session_id = ?", []any{i.SessionID}},
		{"INSERT INTO imported_updates (session_id, body) SELECT ?, body FROM import_staging WHERE import_id = ? ORDER BY id", []any{i.SessionID, importID}},
		{"DELETE FROM import_staging WHERE import_id = ?", []any{importID}},
		{"INSERT OR REPLACE INTO imported_sessions (" + importedColumns + ") VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0)",
			[]any{i.SessionID, i.Source, i.SourceName, i.SourceID, i.Revision, i.Title, i.Cwd, i.UpdatedAt}},
	} {
		if _, err := tx.ExecContext(ctx, step.query, step.args...); err != nil {
			return fmt.Errorf("store: finishing an import: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: finishing an import: %w", err)
	}
	return nil
}

// DropStagedImports forgets every import that never finished, such as one the last runner was
// stopped in the middle of.
func (s *Store) DropStagedImports(ctx context.Context) error {
	return s.dropStaged(ctx, "DELETE FROM import_staging")
}

// DropStagedImport forgets one import that won't finish.
func (s *Store) DropStagedImport(ctx context.Context, importID string) error {
	return s.dropStaged(ctx, "DELETE FROM import_staging WHERE import_id = ?", importID)
}

func (s *Store) dropStaged(ctx context.Context, query string, args ...any) error {
	if _, err := s.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("store: dropping unfinished imports: %w", err)
	}
	return nil
}

// ImportedUpdates hands each of an imported session's ACP updates to use, in order.
func (s *Store) ImportedUpdates(ctx context.Context, sessionID string, use func(json.RawMessage)) error {
	rows, err := s.db.QueryContext(ctx, "SELECT body FROM imported_updates WHERE session_id = ? ORDER BY id", sessionID)
	if err != nil {
		return fmt.Errorf("store: reading an imported session: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var packed sql.RawBytes
		if err := rows.Scan(&packed); err != nil {
			return fmt.Errorf("store: reading an imported session: %w", err)
		}
		update, err := io.ReadAll(flate.NewReader(bytes.NewReader(packed)))
		if err != nil {
			return fmt.Errorf("store: reading an imported session: %w", err)
		}
		use(update)
	}
	return rows.Err()
}

// DeleteImported deletes an imported session's content, and keeps that it was deleted.
func (s *Store) DeleteImported(ctx context.Context, sessionID string) error {
	for _, q := range []string{
		"DELETE FROM imported_updates WHERE session_id = ?",
		"UPDATE imported_sessions SET deleted = 1, title = '', cwd = '' WHERE session_id = ?",
	} {
		if _, err := s.db.ExecContext(ctx, q, sessionID); err != nil {
			return fmt.Errorf("store: deleting an imported session: %w", err)
		}
	}
	return nil
}

// pack compresses an update, since a session's images are kept as base64 and its tool output as
// text.
func pack(update json.RawMessage) ([]byte, error) {
	var b bytes.Buffer
	w, err := flate.NewWriter(&b, flate.BestSpeed)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(update); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
