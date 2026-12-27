package appkeys

import (
	"bufio"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"testing"

	"github.com/tjdraper/trestle/Runner/internal/pairedrunners"
	"github.com/tjdraper/trestle/Runner/internal/pairing"
)

type memoryItem struct{ secret []byte }

func (m *memoryItem) read(context.Context) ([]byte, error) { return m.secret, nil }

func (m *memoryItem) write(_ context.Context, secret []byte) error {
	m.secret = secret
	return nil
}

func newKeyring() (*keyring, *memoryItem) {
	kept := &memoryItem{}
	return &keyring{item: kept, check: func(_ context.Context, password string) error {
		if password != "right" {
			return pairing.ErrWrongPassword
		}
		return nil
	}}, kept
}

func TestKeyringGivesNothingUntilUnlocked(t *testing.T) {
	t.Parallel()

	// Arrange
	k, _ := newKeyring()

	// Act
	wrong := k.Unlock(t.Context(), "wrong")
	_, listed := k.Runners(t.Context())
	_, signed := crypto.SignMessage(k.Signer(pairedrunners.Runner{KeyHash: "pin"}), rand.Reader, []byte("m"), crypto.SHA256)
	_, proved := crypto.SignMessage(k.Presence(pairedrunners.Runner{KeyHash: "pin"}, "right"), rand.Reader, []byte("m"), crypto.SHA256)
	forgot := k.Forget(t.Context(), pairedrunners.Runner{KeyHash: "pin"})
	_, made := k.NewDevice(t.Context())

	// Assert
	if !errors.Is(wrong, ErrWrongPassword) {
		t.Errorf("a wrong password got %v", wrong)
	}
	for name, err := range map[string]error{"listing": listed, "signing": signed, "proving": proved, "forgetting": forgot, "making keys": made} {
		if !errors.Is(err, ErrLocked) {
			t.Errorf("%s while locked got %v", name, err)
		}
	}
}

func TestKeyringKeepsAPairingAsTheLinuxAppDoes(t *testing.T) {
	t.Parallel()

	// Arrange
	k, kept := newKeyring()
	kept.secret = []byte(`[{"name":"Old","addresses":["a:1"],"pin":"old","deviceId":"d1","key":"","sealedPresenceKey":""},
		{"name":"Other","addresses":["b:1"],"pin":"other","deviceId":"d2","key":"","sealedPresenceKey":""}]`)
	if err := k.Unlock(t.Context(), "right"); err != nil {
		t.Fatal(err)
	}
	r := pairedrunners.Runner{Name: "Old", Addresses: []string{"c:1"}, KeyHash: "new", DeviceID: "d3"}

	// Act
	device, err := k.NewDevice(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := device.Keep(t.Context(), r, []pairedrunners.Runner{{KeyHash: "old"}}); err != nil {
		t.Fatal(err)
	}
	runners, err := k.Runners(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	signature, err := crypto.SignMessage(k.Signer(r), rand.Reader, []byte("message"), crypto.SHA256)
	if err != nil {
		t.Fatal(err)
	}

	// Assert
	if len(runners) != 2 || runners[0].Name != "Other" || runners[1].DeviceID != "d3" {
		t.Errorf("it keeps %+v, want Other and the new pairing", runners)
	}
	var raw []struct {
		Key    string `json:"key"`
		Sealed string `json:"sealedPresenceKey"`
	}
	if err := json.Unmarshal(kept.secret, &raw); err != nil {
		t.Fatal(err)
	}
	der, _ := base64.StdEncoding.DecodeString(raw[1].Key)
	parsed, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256([]byte("message"))
	if !ecdsa.VerifyASN1(&parsed.(*ecdsa.PrivateKey).PublicKey, digest[:], signature) {
		t.Error("the signature isn't the kept key's")
	}
	sealed, _ := base64.StdEncoding.DecodeString(raw[1].Sealed)
	plain, err := unseal(sealed, "right")
	if err != nil {
		t.Fatalf("the presence key doesn't open with the password: %v", err)
	}
	if _, err := x509.ParsePKCS8PrivateKey(plain); err != nil {
		t.Errorf("the presence key isn't one: %v", err)
	}
}

func TestHelperPassesOnItsAnswersAndItsEnd(t *testing.T) {
	t.Parallel()

	// Arrange
	ours, theirs := net.Pipe()
	go func() {
		in := bufio.NewReader(theirs)
		for _, answer := range []string{`{"systemAsks":true}`, `{"problem":"wrongPassword"}`, `{"signature":"c2ln"}`} {
			_, _ = in.ReadBytes('\n')
			_, _ = theirs.Write([]byte(answer + "\n"))
		}
		_, _ = in.ReadBytes('\n')
		_ = theirs.Close()
	}()

	// Act
	h, err := newHelper(ours)
	if err != nil {
		t.Fatal(err)
	}
	unlocked := h.Unlock(t.Context(), "wrong")
	signature, err := crypto.SignMessage(h.Signer(pairedrunners.Runner{KeyHash: "pin"}), rand.Reader, []byte("m"), crypto.SHA256)
	h.Lock()

	// Assert
	if !h.SystemAsks() || !errors.Is(unlocked, ErrWrongPassword) || err != nil || string(signature) != "sig" {
		t.Errorf("got %v, %v, %q, %v", h.SystemAsks(), unlocked, signature, err)
	}
	select {
	case <-h.Done():
	default:
		t.Error("the helper is gone, and Done doesn't say so")
	}
}

func TestProvingAPersonIsThereNeedsThePasswordEachTime(t *testing.T) {
	t.Parallel()

	// Arrange
	k, _ := newKeyring()
	if err := k.Unlock(t.Context(), "right"); err != nil {
		t.Fatal(err)
	}
	device, err := k.NewDevice(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	r := pairedrunners.Runner{Name: "Clu", KeyHash: "pin", DeviceID: "d1"}
	if err := device.Keep(t.Context(), r, nil); err != nil {
		t.Fatal(err)
	}
	_, point := device.Points()
	presence, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), point)
	if err != nil {
		t.Fatal(err)
	}
	prove := func(password string) ([]byte, error) {
		return crypto.SignMessage(k.Presence(r, password), rand.Reader, []byte("message"), crypto.SHA256)
	}

	// Act
	_, without := prove("")
	signature, err := prove("right")
	k.check = func(context.Context, string) error { return nil }
	_, changed := prove("new")

	// Assert
	if !errors.Is(without, ErrWrongPassword) {
		t.Errorf("unlocked, and without a password, got %v", without)
	}
	digest := sha256.Sum256([]byte("message"))
	if err != nil || !ecdsa.VerifyASN1(presence, digest[:], signature) {
		t.Errorf("the right password's signature isn't the presence key's: %v", err)
	}
	if changed == nil || !strings.Contains(changed.Error(), "password changed") {
		t.Errorf("a password changed since pairing got %v", changed)
	}
}

func TestForgettingARunnerKeepsTheOthers(t *testing.T) {
	t.Parallel()

	// Arrange
	k, kept := newKeyring()
	kept.secret = []byte(`[{"name":"Ivy","pin":"i","deviceId":"d1"},{"name":"Clu","pin":"c","deviceId":"d2"}]`)
	if err := k.Unlock(t.Context(), "right"); err != nil {
		t.Fatal(err)
	}

	// Act
	err := k.Forget(t.Context(), pairedrunners.Runner{KeyHash: "i"})
	left, listErr := k.Runners(t.Context())
	lastErr := k.Forget(t.Context(), pairedrunners.Runner{KeyHash: "c"})

	// Assert
	if err != nil || listErr != nil || len(left) != 1 || left[0].Name != "Clu" {
		t.Errorf("it keeps %+v, %v, %v", left, err, listErr)
	}
	if lastErr != nil || string(kept.secret) != "[]" {
		t.Errorf("with none left it keeps %q, %v", kept.secret, lastErr)
	}
}
