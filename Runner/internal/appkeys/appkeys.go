// Package appkeys is the pairings of the Trestle app on this computer, which the TUI shares, since
// it's the app with a different interface (§13 of the plan). They stay out of reach until a person
// proves they're there.
package appkeys

import (
	"context"
	"crypto"
	"errors"
	"io"

	"github.com/tjdraper/trestle/Runner/internal/pairedrunners"
)

var (
	// ErrLocked is returned for anything asked before a person unlocked the keys.
	ErrLocked = errors.New("locked")
	// ErrWrongPassword is returned for a password the account doesn't have.
	ErrWrongPassword = errors.New("that isn't this account's password")
	// ErrNotConfirmed is returned when nobody answered the system's own dialog.
	ErrNotConfirmed = errors.New("nobody confirmed it")
)

// Keys are the app's pairings.
type Keys interface {
	// SystemAsks is whether Unlock can ask for Touch ID in the system's own dialog, which needs the
	// person to be at this computer's screen.
	SystemAsks() bool
	// Unlock checks the account password, or asks in the system's dialog when it's empty.
	Unlock(ctx context.Context, password string) error
	Lock()
	// Runners are the runners the app paired with.
	Runners(ctx context.Context) ([]pairedrunners.Runner, error)
	// Signer signs in to a runner as the app.
	Signer(r pairedrunners.Runner) crypto.Signer
	// Presence signs what opens a pairing window on a runner, and proves a person is there again each
	// time: in the system's own dialog on the Mac, which takes no password, and with the account
	// password on Linux.
	Presence(r pairedrunners.Runner, password string) crypto.Signer
	// Forget deletes the app's keys for a runner.
	Forget(ctx context.Context, r pairedrunners.Runner) error
	// NewDevice makes the keys for pairing with another runner.
	NewDevice(ctx context.Context) (NewDevice, error)
}

// NewDevice is keys that aren't kept until they've paired.
type NewDevice interface {
	// Points are the public keys, as uncompressed points. The second proves a person is there.
	Points() (key, presence []byte)
	// Keep saves them for the runner they paired with, in place of any it replaces.
	Keep(ctx context.Context, r pairedrunners.Runner, replaces []pairedrunners.Runner) error
}

// signer is a key held somewhere else. crypto.SignMessage hands it the whole message, so what
// holds the key can check what it signs.
type signer struct {
	public crypto.PublicKey
	sign   func(message []byte) ([]byte, error)
}

func (s signer) Public() crypto.PublicKey { return s.public }

func (s signer) Sign(io.Reader, []byte, crypto.SignerOpts) ([]byte, error) {
	return nil, errors.New("appkeys: the key signs messages, not digests")
}

func (s signer) SignMessage(_ io.Reader, message []byte, _ crypto.SignerOpts) ([]byte, error) {
	return s.sign(message)
}
