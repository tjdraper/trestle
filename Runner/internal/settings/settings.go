// Package settings is the runner's settings, kept in its store (Protocol/spec.md §6).
package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"sync"
)

// ListenEverywhere is the listen address that means every address the computer has.
const ListenEverywhere = "all"

// maxListenAddresses keeps the list to what a person chooses by hand.
const maxListenAddresses = 16

// Settings are every setting the runner has.
type Settings struct {
	// AllowRunners is whether other runners can pair with this one and drive its sessions.
	AllowRunners bool `json:"allowRunners"`
	// BuildExpiryWarnings is whether the runner warns devices before an app build they run stops
	// opening. With several runners, one is enough.
	BuildExpiryWarnings bool `json:"buildExpiryWarnings"`
	// CloseIdleSessionsAfter is how many seconds a session stays open in its line while it's
	// idle and nobody follows it.
	CloseIdleSessionsAfter int `json:"closeIdleSessionsAfter"`
	// ListenAddresses are the IP addresses the runner serves TLS on, beyond its Unix socket, or
	// ListenEverywhere alone. An address the computer doesn't have yet is listened on once it does.
	ListenAddresses []string `json:"listenAddresses"`
	ListenPort      int      `json:"listenPort"`
}

// Defaults are the settings of a runner nobody has changed. It listens on no network address
// until a person chooses one.
var Defaults = Settings{BuildExpiryWarnings: true, CloseIdleSessionsAfter: 600, ListenAddresses: []string{}, ListenPort: 4485}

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
	for _, key := range []string{"allowRunners", "buildExpiryWarnings", "closeIdleSessionsAfter", "listenAddresses", "listenPort"} {
		value, ok, err := store.Setting(ctx, key)
		if err != nil {
			return nil, err
		}
		if ok {
			_, _ = k.current.set(key, json.RawMessage(value))
		}
	}
	return k, nil
}

// set checks and changes one setting, and returns its value as the store keeps it.
func (s *Settings) set(key string, raw json.RawMessage) (string, error) {
	switch key {
	case "allowRunners":
		var allow bool
		if json.Unmarshal(raw, &allow) != nil {
			return "", &InvalidError{"allowRunners must be true or false."}
		}
		s.AllowRunners = allow
		return strconv.FormatBool(allow), nil
	case "buildExpiryWarnings":
		var warn bool
		if json.Unmarshal(raw, &warn) != nil {
			return "", &InvalidError{"buildExpiryWarnings must be true or false."}
		}
		s.BuildExpiryWarnings = warn
		return strconv.FormatBool(warn), nil
	case "closeIdleSessionsAfter":
		var n int
		if json.Unmarshal(raw, &n) != nil || n < 60 || n > 86400 {
			return "", &InvalidError{"closeIdleSessionsAfter must be from 60 to 86400 seconds."}
		}
		s.CloseIdleSessionsAfter = n
		return strconv.Itoa(n), nil
	case "listenPort":
		var n int
		if json.Unmarshal(raw, &n) != nil || n < 1024 || n > 65535 {
			return "", &InvalidError{"listenPort must be from 1024 to 65535."}
		}
		s.ListenPort = n
		return strconv.Itoa(n), nil
	case "listenAddresses":
		addresses, err := listenAddresses(raw)
		if err != nil {
			return "", err
		}
		s.ListenAddresses = addresses
		stored, _ := json.Marshal(addresses)
		return string(stored), nil
	default:
		return "", &InvalidError{fmt.Sprintf("The runner has no setting %q.", key)}
	}
}

func listenAddresses(raw json.RawMessage) ([]string, error) {
	invalid := &InvalidError{`listenAddresses must be IP addresses of this computer, or "all" alone.`}
	var given []string
	if json.Unmarshal(raw, &given) != nil || given == nil || len(given) > maxListenAddresses {
		return nil, invalid
	}
	if slices.Contains(given, ListenEverywhere) {
		if len(given) != 1 {
			return nil, invalid
		}
		return given, nil
	}
	addresses := []string{}
	for _, a := range given {
		ip, err := netip.ParseAddr(a)
		if err != nil || ip.Zone() != "" || ip.IsUnspecified() || ip.IsMulticast() {
			return nil, invalid
		}
		if s := ip.Unmap().String(); !slices.Contains(addresses, s) {
			addresses = append(addresses, s)
		}
	}
	return addresses, nil
}

// Get returns the current settings.
func (k *Keeper) Get() Settings {
	k.mu.Lock()
	defer k.mu.Unlock()
	current := k.current
	current.ListenAddresses = slices.Clone(current.ListenAddresses)
	return current
}

// Update checks every setting in changes before changing any, stores them, and returns the
// settings after the change.
func (k *Keeper) Update(ctx context.Context, changes map[string]json.RawMessage) (Settings, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	next := k.current
	values := map[string]string{}
	for key, raw := range changes {
		value, err := next.set(key, raw)
		if err != nil {
			return Settings{}, err
		}
		values[key] = value
	}
	if err := k.store.SetSettings(ctx, values); err != nil {
		return Settings{}, err
	}
	k.current = next
	next.ListenAddresses = slices.Clone(next.ListenAddresses)
	return next, nil
}
