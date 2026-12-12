// Package authentication signs paired devices in over TLS: challenges, signatures, and short-lived
// session tokens, with failures rate limited per address and per device (Protocol/spec.md §4).
package authentication

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/store"
)

// The purposes a challenge can be for.
const (
	PurposeSignIn   = "signIn"
	PurposePresence = "presence"
)

const (
	challengeLifetime = time.Minute
	// TokenLifetime is how long a session token works.
	TokenLifetime = time.Hour
	// maxChallenges is how many a connection can hold at once.
	maxChallenges = 4
)

// ErrFailed is every sign-in failure, whatever went wrong, so a failure tells nobody which
// devices exist or why it failed.
var ErrFailed = errors.New("authentication: signing in failed")

// RateLimitedError is returned without checking a request from an address past its limit, or for
// a failed attempt from a device past its limit.
type RateLimitedError struct {
	RetryAfter time.Duration
}

func (e *RateLimitedError) Error() string {
	return fmt.Sprintf("authentication: too many attempts, retry in %s", e.RetryAfter)
}

// Devices is where the paired devices are kept.
type Devices interface {
	Device(ctx context.Context, id string) (store.Device, bool, error)
	DeviceSeen(ctx context.Context, id string, at time.Time) error
}

// Authority checks sign-ins and keeps the session tokens it handed out, by their hashes only.
type Authority struct {
	devices Devices
	keyHash string
	limiter *Limiter
	now     func() time.Time
	// dummy stands in for an unknown device's key, so checking its signature takes as long as
	// checking a real one.
	dummy *ecdsa.PublicKey

	mu     sync.Mutex
	tokens map[[32]byte]token
}

type token struct {
	deviceID string
	expires  time.Time
}

// Session is a signed-in device and its token.
type Session struct {
	Device  store.Device
	Token   string
	Expires time.Time
}

// New makes an authority for the runner whose key hash, in base64, devices sign.
func New(devices Devices, keyHash string, limiter *Limiter, now func() time.Time) *Authority {
	dummy, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		// crypto/rand never fails on the systems Trestle runs on.
		panic(fmt.Sprintf("authentication: making the dummy key: %v", err))
	}
	return &Authority{devices: devices, keyHash: keyHash, limiter: limiter, now: now, dummy: &dummy.PublicKey, tokens: map[[32]byte]token{}}
}

// Limiter is the authority's rate limiter, which pairing shares.
func (a *Authority) Limiter() *Limiter { return a.limiter }

// Challenge is a nonce a device signs.
type Challenge struct {
	ID       string
	Nonce    string
	DeviceID string
	Purpose  string
	Expires  time.Time
}

// Challenges are one connection's challenges, which work only on that connection.
type Challenges struct {
	mu   sync.Mutex
	list []Challenge
}

// Challenge issues a challenge for any device ID, known or not, so asking tells nobody which
// devices exist. A connection holding the most it can has its oldest dropped.
func (a *Authority) Challenge(cs *Challenges, deviceID, purpose string) Challenge {
	c := Challenge{
		ID:       "c_" + random(12),
		Nonce:    base64.StdEncoding.EncodeToString(randomBytes(32)),
		DeviceID: deviceID,
		Purpose:  purpose,
		Expires:  a.now().Add(challengeLifetime),
	}
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if len(cs.list) >= maxChallenges {
		cs.list = cs.list[1:]
	}
	cs.list = append(cs.list, c)
	return c
}

// take removes and returns the challenge, whether or not it has expired, so it's used once.
func (cs *Challenges) take(id string) (Challenge, bool) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	for i, c := range cs.list {
		if c.ID == id {
			cs.list = append(cs.list[:i], cs.list[i+1:]...)
			return c, true
		}
	}
	return Challenge{}, false
}

// SignIn checks a signature over a sign-in challenge from this connection, and hands out a token.
func (a *Authority) SignIn(ctx context.Context, cs *Challenges, address, deviceID, challengeID string, signature []byte) (Session, error) {
	if wait := a.limiter.AddressBlocked(address); wait > 0 {
		return Session{}, &RateLimitedError{RetryAfter: wait}
	}
	device, known, err := a.devices.Device(ctx, deviceID)
	if err != nil {
		return Session{}, err
	}
	challenge, found := cs.take(challengeID)
	ok := a.verify(device.PublicKey, known, signature, "trestle-sign-in-v1", deviceID, challenge.Nonce) &&
		found && challenge.DeviceID == deviceID && challenge.Purpose == PurposeSignIn && a.now().Before(challenge.Expires)
	if !ok {
		return Session{}, a.failed(address, device, known)
	}
	return a.startSession(ctx, device)
}

// Token signs a new connection in with a token that hasn't expired.
func (a *Authority) Token(ctx context.Context, address, deviceID, presented string) (Session, error) {
	if wait := a.limiter.AddressBlocked(address); wait > 0 {
		return Session{}, &RateLimitedError{RetryAfter: wait}
	}
	device, known, err := a.devices.Device(ctx, deviceID)
	if err != nil {
		return Session{}, err
	}
	hash := sha256.Sum256([]byte(presented))
	a.mu.Lock()
	t, found := a.tokens[hash]
	a.mu.Unlock()
	if !known || !found || t.deviceID != deviceID || !a.now().Before(t.expires) {
		return Session{}, a.failed(address, device, known)
	}
	if err := a.devices.DeviceSeen(ctx, deviceID, a.now()); err != nil {
		return Session{}, err
	}
	return Session{Device: device, Token: presented, Expires: t.expires}, nil
}

// CheckPresence checks a device's proof that a person is there for action, signed by its presence
// key over a presence challenge from this connection (spec §5).
func (a *Authority) CheckPresence(cs *Challenges, address string, device store.Device, challengeID string, signature []byte, action string) error {
	challenge, found := cs.take(challengeID)
	hasKey := len(device.PresenceKey) > 0
	ok := a.verify(device.PresenceKey, hasKey, signature, "trestle-presence-v1", device.ID, challenge.Nonce, action) &&
		found && challenge.DeviceID == device.ID && challenge.Purpose == PurposePresence && a.now().Before(challenge.Expires)
	if !ok {
		a.limiter.Failed(address, device.ID)
		return ErrFailed
	}
	return nil
}

// Revoke stops every token the device holds.
func (a *Authority) Revoke(deviceID string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for hash, t := range a.tokens {
		if t.deviceID == deviceID {
			delete(a.tokens, hash)
		}
	}
}

func (a *Authority) failed(address string, device store.Device, known bool) error {
	knownID := ""
	if known {
		knownID = device.ID
	}
	a.limiter.Failed(address, knownID)
	if known {
		if wait := a.limiter.DeviceBlocked(device.ID); wait > 0 {
			return &RateLimitedError{RetryAfter: wait}
		}
	}
	return ErrFailed
}

func (a *Authority) startSession(ctx context.Context, device store.Device) (Session, error) {
	now := a.now()
	if err := a.devices.DeviceSeen(ctx, device.ID, now); err != nil {
		return Session{}, err
	}
	s := Session{Device: device, Token: "t_" + random(32), Expires: now.Add(TokenLifetime)}
	a.mu.Lock()
	defer a.mu.Unlock()
	for hash, t := range a.tokens {
		if !now.Before(t.expires) {
			delete(a.tokens, hash)
		}
	}
	a.tokens[sha256.Sum256([]byte(s.Token))] = token{deviceID: device.ID, expires: s.Expires}
	return s, nil
}

// verify checks an ECDSA signature over the lines, joined with newlines after the first line and
// the runner's key hash. An unknown key is checked against the dummy key, so it takes as long.
func (a *Authority) verify(rawKey []byte, known bool, signature []byte, first string, rest ...string) bool {
	key := a.dummy
	if known {
		parsed, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), rawKey)
		if err != nil {
			known = false
		} else {
			key = parsed
		}
	}
	digest := sha256.Sum256(SignedMessage(first, a.keyHash, rest...))
	good := ecdsa.VerifyASN1(key, digest[:], signature)
	return good && known
}

// SignedMessage is the message a device signs, for tests and for the CLI as a device.
func SignedMessage(first, keyHash string, rest ...string) []byte {
	return []byte(strings.Join(append([]string{first, keyHash}, rest...), "\n"))
}

// SameToken compares two secrets in constant time.
func SameToken(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}

// random is n random bytes in base64url, for IDs and secrets.
func random(n int) string {
	return base64.RawURLEncoding.EncodeToString(randomBytes(n))
}

// Random is a new secret of at least 128 bits, for pairing tokens.
func Random() string { return random(24) }

// ID is a new random ID with the prefix.
func ID(prefix string) string { return prefix + random(9) }
