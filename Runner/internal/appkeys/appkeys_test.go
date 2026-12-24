package appkeys

import (
	"bufio"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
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
	_, made := k.NewDevice(t.Context())

	// Assert
	if !errors.Is(wrong, ErrWrongPassword) {
		t.Errorf("a wrong password got %v", wrong)
	}
	for name, err := range map[string]error{"listing": listed, "signing": signed, "making keys": made} {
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
	aead, err := gcm("right", sealed[:saltSize])
	if err != nil {
		t.Fatal(err)
	}
	header := saltSize + nonceSize + tagSize
	plain, err := aead.Open(nil, sealed[saltSize:saltSize+nonceSize], append(sealed[header:len(sealed):len(sealed)], sealed[saltSize+nonceSize:header]...), nil)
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
