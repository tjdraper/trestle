// Package settings is the runner's settings, kept in its store (Protocol/spec.md §6).
package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"sync"
)

// Settings are every setting the runner has.
type Settings struct {
	// CloseIdleSessionsAfter is how many seconds a session stays open in its line while it's
	// idle and nobody follows it.
	CloseIdleSessionsAfter int `json:"closeIdleSessionsAfter"`
}

// Defaults are the settings of a runner nobody has changed.
var Defaults = Settings{CloseIdleSessionsAfter: 600}

// InvalidError is returned for a setting the runner doesn't know, or a value out of range.
type InvalidError struct {
	Message string
}

func (e *InvalidError) Error() string { return e.Message }

// Store is where the settings are kept.
type Store interface {
	Setting(ctx context.Context, key string) (string, bool, error)
	SetSettings(ctx context.Context, values map[string]string) error
}

// Keeper holds the current settings and tells subscribers when they change.
type Keeper struct {
	store Store

	mu      sync.Mutex
	current Settings
}

// Load reads the settings from the store. A stored value this runner can't read is left at its
// default, so a hand-edited database never keeps the runner from starting.
func Load(ctx context.Context, store Store) (*Keeper, error) {
	k := &Keeper{store: store, current: Defaults}
	value, ok, err := store.Setting(ctx, "closeIdleSessionsAfter")
	if err != nil {
		return nil, err
	}
	if n, err := strconv.Atoi(value); ok && err == nil && validIdle(n) {
		k.current.CloseIdleSessionsAfter = n
	}
	return k, nil
}

func validIdle(n int) bool {
	return n >= 60 && n <= 86400
}

// Get returns the current settings.
func (k *Keeper) Get() Settings {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.current
}

// Update checks every setting in changes before changing any, stores them, and returns the
// settings after the change.
func (k *Keeper) Update(ctx context.Context, changes map[string]json.RawMessage) (Settings, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	next := k.current
	values := map[string]string{}
	for key, raw := range changes {
		switch key {
		case "closeIdleSessionsAfter":
			var n int
			if json.Unmarshal(raw, &n) != nil || !validIdle(n) {
				return Settings{}, &InvalidError{"closeIdleSessionsAfter must be from 60 to 86400 seconds."}
			}
			next.CloseIdleSessionsAfter = n
			values[key] = strconv.Itoa(n)
		default:
			return Settings{}, &InvalidError{fmt.Sprintf("The runner has no setting %q.", key)}
		}
	}
	if err := k.store.SetSettings(ctx, values); err != nil {
		return Settings{}, err
	}
	k.current = next
	return next, nil
}
