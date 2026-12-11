package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Attachment is a file a client uploaded for a session's prompts, saved in the session's folder.
type Attachment struct {
	ID        string
	SessionID string
	Name      string
	MimeType  string
	Size      int64
	// File is the saved file's name in the session's folder.
	File    string
	SavedAt time.Time
}

// AddAttachment records a saved attachment.
func (s *Store) AddAttachment(ctx context.Context, a Attachment) error {
	_, err := s.db.ExecContext(ctx,
		"INSERT INTO attachments (attachment_id, session_id, name, mime_type, size, file, saved_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
		a.ID, a.SessionID, a.Name, a.MimeType, a.Size, a.File, a.SavedAt.Unix())
	if err != nil {
		return fmt.Errorf("store: recording an attachment: %w", err)
	}
	return nil
}

// Attachment returns the attachment with the ID, and whether there is one.
func (s *Store) Attachment(ctx context.Context, id string) (Attachment, bool, error) {
	a := Attachment{ID: id}
	var saved int64
	err := s.db.QueryRowContext(ctx,
		"SELECT session_id, name, mime_type, size, file, saved_at FROM attachments WHERE attachment_id = ?", id).
		Scan(&a.SessionID, &a.Name, &a.MimeType, &a.Size, &a.File, &saved)
	if errors.Is(err, sql.ErrNoRows) {
		return Attachment{}, false, nil
	}
	if err != nil {
		return Attachment{}, false, fmt.Errorf("store: reading an attachment: %w", err)
	}
	a.SavedAt = time.Unix(saved, 0)
	return a, true, nil
}

// AttachmentsSavedBefore returns every attachment saved before t.
func (s *Store) AttachmentsSavedBefore(ctx context.Context, t time.Time) ([]Attachment, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT attachment_id, session_id, name, mime_type, size, file, saved_at FROM attachments WHERE saved_at < ?", t.Unix())
	if err != nil {
		return nil, fmt.Errorf("store: listing attachments: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var all []Attachment
	for rows.Next() {
		var a Attachment
		var saved int64
		if err := rows.Scan(&a.ID, &a.SessionID, &a.Name, &a.MimeType, &a.Size, &a.File, &saved); err != nil {
			return nil, fmt.Errorf("store: listing attachments: %w", err)
		}
		a.SavedAt = time.Unix(saved, 0)
		all = append(all, a)
	}
	return all, rows.Err()
}

// RemoveAttachment forgets an attachment.
func (s *Store) RemoveAttachment(ctx context.Context, id string) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM attachments WHERE attachment_id = ?", id); err != nil {
		return fmt.Errorf("store: removing an attachment: %w", err)
	}
	return nil
}

// AttachmentUsage returns how many attachments are saved, and their bytes.
func (s *Store) AttachmentUsage(ctx context.Context) (files int, bytes int64, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT count(*), coalesce(sum(size), 0) FROM attachments").Scan(&files, &bytes)
	if err != nil {
		return 0, 0, fmt.Errorf("store: measuring attachments: %w", err)
	}
	return files, bytes, nil
}
