package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// PairedRunner is a runner this runner paired with as a device (Protocol/spec.md §12).
type PairedRunner struct {
	Name      string
	Addresses []string
	// KeyHash is the other runner's key hash, in base64, which its connections are pinned to.
	KeyHash  string
	DeviceID string
	PairedAt time.Time
}

// SavePairedRunner records a pairing, replacing any with the same runner or the same name, and
// returns those it replaced.
func (s *Store) SavePairedRunner(ctx context.Context, r PairedRunner) ([]PairedRunner, error) {
	addresses, err := json.Marshal(r.Addresses)
	if err != nil {
		return nil, fmt.Errorf("store: recording a paired runner: %w", err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("store: recording a paired runner: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	all, err := pairedRunners(ctx, tx)
	if err != nil {
		return nil, err
	}
	var replaced []PairedRunner
	for _, old := range all {
		if old.KeyHash == r.KeyHash || strings.EqualFold(old.Name, r.Name) {
			replaced = append(replaced, old)
			if _, err := tx.ExecContext(ctx, "DELETE FROM paired_runners WHERE key_hash = ?", old.KeyHash); err != nil {
				return nil, fmt.Errorf("store: replacing a paired runner: %w", err)
			}
		}
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO paired_runners (key_hash, name, addresses, device_id, paired_at) VALUES (?, ?, ?, ?, ?)",
		r.KeyHash, r.Name, string(addresses), r.DeviceID, r.PairedAt.Unix()); err != nil {
		return nil, fmt.Errorf("store: recording a paired runner: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("store: recording a paired runner: %w", err)
	}
	return replaced, nil
}

// PairedRunners returns every runner this runner paired with, by name.
func (s *Store) PairedRunners(ctx context.Context) ([]PairedRunner, error) {
	return pairedRunners(ctx, s.db)
}

// RemovePairedRunner forgets a pairing by its key hash.
func (s *Store) RemovePairedRunner(ctx context.Context, keyHash string) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM paired_runners WHERE key_hash = ?", keyHash); err != nil {
		return fmt.Errorf("store: forgetting a paired runner: %w", err)
	}
	return nil
}

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func pairedRunners(ctx context.Context, q querier) ([]PairedRunner, error) {
	rows, err := q.QueryContext(ctx, "SELECT key_hash, name, addresses, device_id, paired_at FROM paired_runners ORDER BY name COLLATE NOCASE")
	if err != nil {
		return nil, fmt.Errorf("store: listing paired runners: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var list []PairedRunner
	for rows.Next() {
		var r PairedRunner
		var addresses string
		var paired int64
		if err := rows.Scan(&r.KeyHash, &r.Name, &addresses, &r.DeviceID, &paired); err != nil {
			return nil, fmt.Errorf("store: listing paired runners: %w", err)
		}
		if err := json.Unmarshal([]byte(addresses), &r.Addresses); err != nil {
			return nil, fmt.Errorf("store: reading a paired runner's addresses: %w", err)
		}
		r.PairedAt = time.Unix(paired, 0).UTC()
		list = append(list, r)
	}
	return list, rows.Err()
}
