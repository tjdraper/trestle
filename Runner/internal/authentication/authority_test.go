package authentication

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/store"
)

const keyHash = "a2V5IGhhc2g="

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

type fixture struct {
	authority *Authority
	db        *store.Store
	clock     *clock
	key       *ecdsa.PrivateKey
	presence  *ecdsa.PrivateKey
}

func setUp(t *testing.T) fixture {
	t.Helper()
	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "trestle.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	presence, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	pub, _ := key.PublicKey.Bytes()
	presencePub, _ := presence.PublicKey.Bytes()
	c := &clock{t: time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)}
	if err := db.AddDevice(context.Background(), store.Device{
		ID: "d_laptop", Name: "Laptop", Kind: "cli", Platform: "Linux",
		PublicKey: pub, PresenceKey: presencePub, PairedAt: c.t, LastSeenAt: c.t,
	}); err != nil {
		t.Fatal(err)
	}
	return fixture{authority: New(db, keyHash, NewLimiter(c.now), c.now), db: db, clock: c, key: key, presence: presence}
}

func sign(t *testing.T, key *ecdsa.PrivateKey, first string, rest ...string) []byte {
	t.Helper()
	digest := sha256.Sum256(SignedMessage(first, keyHash, rest...))
	sig, err := ecdsa.SignASN1(rand.Reader, key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return sig
}

func (f fixture) signIn(t *testing.T, cs *Challenges, address string) (Session, error) {
	t.Helper()
	c := f.authority.Challenge(cs, "d_laptop", PurposeSignIn)
	return f.authority.SignIn(context.Background(), cs, address, "d_laptop", c.ID, sign(t, f.key, "trestle-sign-in-v1", "d_laptop", c.Nonce))
}

func TestGoodSignatureSignsInAndTokenWorksOnAnotherConnection(t *testing.T) {
	// Arrange
	f := setUp(t)

	// Act
	session, err := f.signIn(t, &Challenges{}, "100.64.0.2:5000")
	if err != nil {
		t.Fatal(err)
	}
	again, tokenErr := f.authority.Token(context.Background(), "100.64.0.2:5001", "d_laptop", session.Token)

	// Assert
	if tokenErr != nil || again.Device.ID != "d_laptop" || !again.Expires.Equal(session.Expires) {
		t.Errorf("token sign-in gave %+v, %v", again, tokenErr)
	}
	if want := f.clock.t.Add(time.Hour); !session.Expires.Equal(want) {
		t.Errorf("token expires %v, want %v", session.Expires, want)
	}
}

func TestReplayedSignatureFails(t *testing.T) {
	// Arrange
	f := setUp(t)
	cs := &Challenges{}
	c := f.authority.Challenge(cs, "d_laptop", PurposeSignIn)
	sig := sign(t, f.key, "trestle-sign-in-v1", "d_laptop", c.Nonce)
	if _, err := f.authority.SignIn(context.Background(), cs, "a:1", "d_laptop", c.ID, sig); err != nil {
		t.Fatal(err)
	}

	// Act
	_, err := f.authority.SignIn(context.Background(), cs, "a:1", "d_laptop", c.ID, sig)

	// Assert
	if !errors.Is(err, ErrFailed) {
		t.Errorf("replay returned %v, want ErrFailed", err)
	}
}

func TestSignatureOnlyWorksOnTheConnectionThatAsked(t *testing.T) {
	// Arrange
	f := setUp(t)
	asked := &Challenges{}
	c := f.authority.Challenge(asked, "d_laptop", PurposeSignIn)

	// Act
	_, err := f.authority.SignIn(context.Background(), &Challenges{}, "a:1", "d_laptop", c.ID, sign(t, f.key, "trestle-sign-in-v1", "d_laptop", c.Nonce))

	// Assert
	if !errors.Is(err, ErrFailed) {
		t.Errorf("signing in on another connection returned %v, want ErrFailed", err)
	}
}

func TestExpiredChallengeFails(t *testing.T) {
	// Arrange
	f := setUp(t)
	cs := &Challenges{}
	c := f.authority.Challenge(cs, "d_laptop", PurposeSignIn)
	f.clock.t = f.clock.t.Add(61 * time.Second)

	// Act
	_, err := f.authority.SignIn(context.Background(), cs, "a:1", "d_laptop", c.ID, sign(t, f.key, "trestle-sign-in-v1", "d_laptop", c.Nonce))

	// Assert
	if !errors.Is(err, ErrFailed) {
		t.Errorf("expired challenge returned %v, want ErrFailed", err)
	}
}

func TestPresenceSignatureDoesNotSignIn(t *testing.T) {
	// Arrange
	f := setUp(t)
	cs := &Challenges{}
	c := f.authority.Challenge(cs, "d_laptop", PurposePresence)

	// Act
	_, err := f.authority.SignIn(context.Background(), cs, "a:1", "d_laptop", c.ID, sign(t, f.key, "trestle-sign-in-v1", "d_laptop", c.Nonce))

	// Assert
	if !errors.Is(err, ErrFailed) {
		t.Errorf("a presence challenge signed in: %v", err)
	}
}

func TestRevokedDeviceCanNotSignInOrUseItsToken(t *testing.T) {
	// Arrange
	f := setUp(t)
	session, err := f.signIn(t, &Challenges{}, "a:1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.RemoveDevice(context.Background(), "d_laptop"); err != nil {
		t.Fatal(err)
	}
	f.authority.Revoke("d_laptop")

	// Act
	_, signInErr := f.signIn(t, &Challenges{}, "a:1")
	_, tokenErr := f.authority.Token(context.Background(), "a:1", "d_laptop", session.Token)

	// Assert
	if !errors.Is(signInErr, ErrFailed) || !errors.Is(tokenErr, ErrFailed) {
		t.Errorf("revoked device got %v and %v, want ErrFailed for both", signInErr, tokenErr)
	}
}

func TestExpiredTokenFails(t *testing.T) {
	// Arrange
	f := setUp(t)
	session, err := f.signIn(t, &Challenges{}, "a:1")
	if err != nil {
		t.Fatal(err)
	}
	f.clock.t = session.Expires

	// Act
	_, err = f.authority.Token(context.Background(), "a:1", "d_laptop", session.Token)

	// Assert
	if !errors.Is(err, ErrFailed) {
		t.Errorf("expired token returned %v, want ErrFailed", err)
	}
}

func TestFailuresLockOutTheAddressAndNotOthers(t *testing.T) {
	// Arrange
	f := setUp(t)
	for range maxFailures {
		_, _ = f.authority.Token(context.Background(), "203.0.113.9:4000", "d_nobody", "t_guess")
	}

	// Act
	_, blocked := f.signIn(t, &Challenges{}, "203.0.113.9:4001")
	_, other := f.signIn(t, &Challenges{}, "198.51.100.7:4000")
	f.clock.t = f.clock.t.Add(failureWindow + time.Second)
	_, later := f.signIn(t, &Challenges{}, "203.0.113.9:4002")

	// Assert
	var limited *RateLimitedError
	if !errors.As(blocked, &limited) || limited.RetryAfter <= 0 {
		t.Errorf("locked-out address got %v, want RateLimitedError", blocked)
	}
	if other != nil {
		t.Errorf("another address got %v, want a sign-in", other)
	}
	if later != nil {
		t.Errorf("after the lockout ended got %v, want a sign-in", later)
	}
}

func TestIPv6AddressesCountByTheirSlash64(t *testing.T) {
	// Arrange
	f := setUp(t)
	for i := range maxFailures {
		_, _ = f.authority.Token(context.Background(), "[2001:db8:1:2::"+string(rune('1'+i))+"]:4000", "d_nobody", "t_guess")
	}

	// Act
	_, sameNetwork := f.signIn(t, &Challenges{}, "[2001:db8:1:2::ff]:4000")
	_, otherNetwork := f.signIn(t, &Challenges{}, "[2001:db8:1:3::1]:4000")

	// Assert
	var limited *RateLimitedError
	if !errors.As(sameNetwork, &limited) {
		t.Errorf("an address in the same /64 got %v, want RateLimitedError", sameNetwork)
	}
	if otherNetwork != nil {
		t.Errorf("another /64 got %v, want a sign-in", otherNetwork)
	}
}

func TestDeviceLimitNeverLocksOutAGoodSignature(t *testing.T) {
	// Arrange
	f := setUp(t)
	for i := range maxFailures {
		_, _ = f.authority.Token(context.Background(), "192.0.2."+string(rune('1'+i))+":4000", "d_laptop", "t_guess")
	}

	// Act
	_, bad := f.authority.Token(context.Background(), "192.0.2.200:4000", "d_laptop", "t_guess")
	_, good := f.signIn(t, &Challenges{}, "192.0.2.201:4000")

	// Assert
	var limited *RateLimitedError
	if !errors.As(bad, &limited) {
		t.Errorf("a bad attempt past the device's limit got %v, want RateLimitedError", bad)
	}
	if good != nil {
		t.Errorf("a good signature past the device's limit got %v, want a sign-in", good)
	}
}

func TestPresenceNeedsThePresenceKeyAndTheAction(t *testing.T) {
	// Arrange
	f := setUp(t)
	device, _, _ := f.db.Device(context.Background(), "d_laptop")
	cs := &Challenges{}
	prove := func(key *ecdsa.PrivateKey, action string) error {
		c := f.authority.Challenge(cs, "d_laptop", PurposePresence)
		sig := sign(t, key, "trestle-presence-v1", "d_laptop", c.Nonce, action)
		return f.authority.CheckPresence(cs, "a:1", device, c.ID, sig, "pairing/open")
	}

	// Act
	good := prove(f.presence, "pairing/open")
	signInKey := prove(f.key, "pairing/open")
	otherAction := prove(f.presence, "devices/revoke")

	// Assert
	if good != nil {
		t.Errorf("a good presence proof failed: %v", good)
	}
	if signInKey == nil || otherAction == nil {
		t.Errorf("proofs with the sign-in key or for another action passed: %v, %v", signInKey, otherAction)
	}
}
