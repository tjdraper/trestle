package store

import (
	"context"
	"fmt"
	"time"
)

// ExpiringBuild is a build that stops opening, with the devices that last signed in with it.
type ExpiringBuild struct {
	Version   string
	Build     string
	ExpiresAt time.Time
	Devices   []Device
}

// ExpiringBuilds returns every build a paired device last signed in with that stops opening.
func (s *Store) ExpiringBuilds(ctx context.Context) ([]ExpiringBuild, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT app_version, app_build, app_expires_at, device_id, name FROM devices
		WHERE app_version IS NOT NULL AND app_build IS NOT NULL AND app_expires_at IS NOT NULL
		ORDER BY app_version, app_build, paired_at, device_id`)
	if err != nil {
		return nil, fmt.Errorf("store: listing expiring builds: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var builds []ExpiringBuild
	for rows.Next() {
		var version, build string
		var expires int64
		var d Device
		if err := rows.Scan(&version, &build, &expires, &d.ID, &d.Name); err != nil {
			return nil, fmt.Errorf("store: listing expiring builds: %w", err)
		}
		at := time.Unix(expires, 0).UTC()
		if n := len(builds); n > 0 && builds[n-1].Version == version && builds[n-1].Build == build {
			last := &builds[n-1]
			last.Devices = append(last.Devices, d)
			// Devices only work the expiry out for themselves, and the build stops opening for all
			// of them at once.
			if at.Before(last.ExpiresAt) {
				last.ExpiresAt = at
			}
			continue
		}
		builds = append(builds, ExpiringBuild{Version: version, Build: build, ExpiresAt: at, Devices: []Device{d}})
	}
	return builds, rows.Err()
}

// BuildWarned is whether a warning this close to the build's expiry, or closer, was sent.
func (s *Store) BuildWarned(ctx context.Context, version, build string, days int) (bool, error) {
	var warned bool
	if err := s.db.QueryRowContext(ctx,
		"SELECT EXISTS (SELECT 1 FROM build_warnings WHERE version = ? AND build = ? AND days <= ?)", version, build, days).
		Scan(&warned); err != nil {
		return false, fmt.Errorf("store: reading a build's warnings: %w", err)
	}
	return warned, nil
}

// WarnBuild records a warning about a build, and reports whether it wasn't recorded already, so
// only one caller sends it.
func (s *Store) WarnBuild(ctx context.Context, version, build string, days int) (bool, error) {
	result, err := s.db.ExecContext(ctx,
		"INSERT OR IGNORE INTO build_warnings (version, build, days) VALUES (?, ?, ?)", version, build, days)
	if err != nil {
		return false, fmt.Errorf("store: recording a build's warning: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: recording a build's warning: %w", err)
	}
	return n == 1, nil
}

// ForgetBuildWarnings forgets the warnings about builds no paired device signed in with last.
func (s *Store) ForgetBuildWarnings(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM build_warnings WHERE NOT EXISTS (
		SELECT 1 FROM devices WHERE app_version = build_warnings.version AND app_build = build_warnings.build)`); err != nil {
		return fmt.Errorf("store: forgetting old builds' warnings: %w", err)
	}
	return nil
}
