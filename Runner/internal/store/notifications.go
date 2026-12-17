package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// LocalDevice stands for the apps on the runner's own computer, which reach it without pairing and
// share one set of notification choices.
const LocalDevice = ""

// NotificationChoices are which notifications a device gets (Protocol/spec.md §12).
type NotificationChoices struct {
	NeedsYou    bool `json:"needsYou"`
	Finished    bool `json:"finished"`
	BuildExpiry bool `json:"buildExpiry"`
}

// ChoiceChanges are the choices to change, leaving a nil one as it was.
type ChoiceChanges struct {
	NeedsYou    *bool
	Finished    *bool
	BuildExpiry *bool
}

// PushToken is where Apple's push service reaches an app on a device.
type PushToken struct {
	Token       string
	Environment string
	Topic       string
}

// PushDevice is a paired device that registered a push token.
type PushDevice struct {
	DeviceID string
	Choices  NotificationChoices
	Push     PushToken
	// App is the build the device last signed in with, or nil when it didn't say.
	App *AppBuild
}

// NotificationChoices returns a device's choices, and whether it registered a push token. A device
// that never chose gets every notification.
func (s *Store) NotificationChoices(ctx context.Context, deviceID string) (NotificationChoices, bool, error) {
	choices, registered := NotificationChoices{NeedsYou: true, Finished: true, BuildExpiry: true}, false
	err := s.db.QueryRowContext(ctx,
		"SELECT needs_you, finished, build_expiry, push_token IS NOT NULL FROM device_notifications WHERE device_id = ?", deviceID).
		Scan(&choices.NeedsYou, &choices.Finished, &choices.BuildExpiry, &registered)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return NotificationChoices{}, false, fmt.Errorf("store: reading a device's notifications: %w", err)
	}
	return choices, registered, nil
}

// ChooseNotifications changes a device's choices.
func (s *Store) ChooseNotifications(ctx context.Context, deviceID string, changes ChoiceChanges) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO device_notifications (device_id, needs_you, finished, build_expiry)
		VALUES (?1, COALESCE(?2, 1), COALESCE(?3, 1), COALESCE(?4, 1))
		ON CONFLICT (device_id) DO UPDATE SET needs_you = COALESCE(?2, needs_you), finished = COALESCE(?3, finished),
		build_expiry = COALESCE(?4, build_expiry)`,
		deviceID, changes.NeedsYou, changes.Finished, changes.BuildExpiry)
	if err != nil {
		return fmt.Errorf("store: changing a device's notifications: %w", err)
	}
	return nil
}

// RegisterPush keeps a device's push token, and takes it from any other device that had it: a
// phone that pairs again is a new device with the same token, and would get everything twice.
func (s *Store) RegisterPush(ctx context.Context, deviceID string, push PushToken) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: registering a push token: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx,
		"UPDATE device_notifications SET push_token = NULL WHERE push_token = ? AND device_id <> ?", push.Token, deviceID); err != nil {
		return fmt.Errorf("store: registering a push token: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO device_notifications (device_id, push_token, push_environment, push_topic)
		VALUES (?, ?, ?, ?) ON CONFLICT (device_id) DO UPDATE SET
		push_token = excluded.push_token, push_environment = excluded.push_environment, push_topic = excluded.push_topic`,
		deviceID, push.Token, push.Environment, push.Topic); err != nil {
		return fmt.Errorf("store: registering a push token: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: registering a push token: %w", err)
	}
	return nil
}

// ForgetPush forgets a push token that no longer works, unless the device registered another since.
func (s *Store) ForgetPush(ctx context.Context, deviceID, token string) error {
	if _, err := s.db.ExecContext(ctx,
		"UPDATE device_notifications SET push_token = NULL WHERE device_id = ? AND push_token = ?", deviceID, token); err != nil {
		return fmt.Errorf("store: forgetting a push token: %w", err)
	}
	return nil
}

// PushDevices returns every paired device with a push token.
func (s *Store) PushDevices(ctx context.Context) ([]PushDevice, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT device_id, needs_you, finished, build_expiry, push_token, push_environment, push_topic,
		app_version, app_build
		FROM device_notifications JOIN devices USING (device_id) WHERE push_token IS NOT NULL ORDER BY device_id`)
	if err != nil {
		return nil, fmt.Errorf("store: listing devices to notify: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var devices []PushDevice
	for rows.Next() {
		var d PushDevice
		var version, build sql.NullString
		if err := rows.Scan(&d.DeviceID, &d.Choices.NeedsYou, &d.Choices.Finished, &d.Choices.BuildExpiry,
			&d.Push.Token, &d.Push.Environment, &d.Push.Topic, &version, &build); err != nil {
			return nil, fmt.Errorf("store: listing devices to notify: %w", err)
		}
		if version.Valid && build.Valid {
			d.App = &AppBuild{Version: version.String, Build: build.String}
		}
		devices = append(devices, d)
	}
	return devices, rows.Err()
}
