package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Device is a client or runner paired with this runner (Protocol/spec.md §12).
type Device struct {
	ID       string
	Name     string
	Kind     string
	Platform string
	// PublicKey signs the device in, and PresenceKey, when it has one, proves a person is there.
	// Both are P-256 keys in X9.63 form.
	PublicKey   []byte
	PresenceKey []byte
	PairedAt    time.Time
	LastSeenAt  time.Time
}

// AddDevice records a newly paired device.
func (s *Store) AddDevice(ctx context.Context, d Device) error {
	_, err := s.db.ExecContext(ctx,
		"INSERT INTO devices (device_id, name, kind, platform, public_key, presence_key, paired_at, last_seen_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
		d.ID, d.Name, d.Kind, d.Platform, d.PublicKey, d.PresenceKey, d.PairedAt.Unix(), d.LastSeenAt.Unix())
	if err != nil {
		return fmt.Errorf("store: recording a device: %w", err)
	}
	return nil
}

// Device returns the device with the ID, and whether there is one.
func (s *Store) Device(ctx context.Context, id string) (Device, bool, error) {
	row := s.db.QueryRowContext(ctx,
		"SELECT device_id, name, kind, platform, public_key, presence_key, paired_at, last_seen_at FROM devices WHERE device_id = ?", id)
	d, err := scanDevice(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Device{}, false, nil
	}
	if err != nil {
		return Device{}, false, fmt.Errorf("store: reading a device: %w", err)
	}
	return d, true, nil
}

// Devices returns every paired device, oldest first.
func (s *Store) Devices(ctx context.Context) ([]Device, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT device_id, name, kind, platform, public_key, presence_key, paired_at, last_seen_at FROM devices ORDER BY paired_at, device_id")
	if err != nil {
		return nil, fmt.Errorf("store: listing devices: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var devices []Device
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, fmt.Errorf("store: listing devices: %w", err)
		}
		devices = append(devices, d)
	}
	return devices, rows.Err()
}

// DeviceSeen records when a device was last seen.
func (s *Store) DeviceSeen(ctx context.Context, id string, at time.Time) error {
	if _, err := s.db.ExecContext(ctx, "UPDATE devices SET last_seen_at = ? WHERE device_id = ?", at.Unix(), id); err != nil {
		return fmt.Errorf("store: recording when a device was seen: %w", err)
	}
	return nil
}

// RemoveDevice forgets a device and its notifications, and reports whether there was one to forget.
func (s *Store) RemoveDevice(ctx context.Context, id string) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("store: removing a device: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, "DELETE FROM devices WHERE device_id = ?", id)
	if err != nil {
		return false, fmt.Errorf("store: removing a device: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: removing a device: %w", err)
	}
	if n == 0 {
		return false, nil
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM device_notifications WHERE device_id = ?", id); err != nil {
		return false, fmt.Errorf("store: removing a device: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("store: removing a device: %w", err)
	}
	return true, nil
}

func scanDevice(row interface{ Scan(...any) error }) (Device, error) {
	var d Device
	var paired, seen int64
	if err := row.Scan(&d.ID, &d.Name, &d.Kind, &d.Platform, &d.PublicKey, &d.PresenceKey, &paired, &seen); err != nil {
		return Device{}, err
	}
	d.PairedAt = time.Unix(paired, 0).UTC()
	d.LastSeenAt = time.Unix(seen, 0).UTC()
	return d, nil
}
