package appkeys

import (
	"context"
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"golang.org/x/crypto/scrypt"

	"github.com/tjdraper/trestle/Runner/internal/pairedrunners"
	"github.com/tjdraper/trestle/Runner/internal/pairing"
)

// item is where the Linux app keeps every pairing, in one secret.
type item interface {
	// read returns nothing when the app never paired.
	read(ctx context.Context) ([]byte, error)
	write(ctx context.Context, secret []byte) error
}

// keyring is the app's keys on Linux, in the desktop's Secret Service. Any program running as the
// user can read an unlocked one, so the password here keeps an agent out of the TUI, and isn't what
// keeps the keys secret (Protocol/spec.md §5).
type keyring struct {
	item  item
	check func(ctx context.Context, password string) error

	mu sync.Mutex
	// password seals the presence keys of new pairings, and is empty while locked.
	password string
	wrong    int
}

// credential is one pairing in the form the Linux app keeps it (Linux/src/Pairing/DeviceKeyring.cpp).
type credential struct {
	Name              string   `json:"name"`
	Addresses         []string `json:"addresses"`
	Pin               string   `json:"pin"`
	DeviceID          string   `json:"deviceId"`
	Key               []byte   `json:"key"`
	SealedPresenceKey []byte   `json:"sealedPresenceKey"`
}

func (k *keyring) SystemAsks() bool { return false }

func (k *keyring) Unlock(ctx context.Context, password string) error {
	k.mu.Lock()
	wrong := k.wrong
	k.mu.Unlock()
	if wrong > 0 {
		select {
		case <-time.After(min(time.Second<<min(wrong-1, 5), 30*time.Second)):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	err := k.check(ctx, password)
	k.mu.Lock()
	defer k.mu.Unlock()
	if errors.Is(err, pairing.ErrWrongPassword) {
		k.wrong++
		return ErrWrongPassword
	}
	if err != nil {
		return err
	}
	k.password, k.wrong = password, 0
	return nil
}

func (k *keyring) Lock() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.password = ""
}

func (k *keyring) unlocked() (password string, err error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.password == "" {
		return "", ErrLocked
	}
	return k.password, nil
}

func (k *keyring) credentials(ctx context.Context) ([]credential, error) {
	if _, err := k.unlocked(); err != nil {
		return nil, err
	}
	secret, err := k.item.read(ctx)
	if err != nil || len(secret) == 0 {
		return nil, err
	}
	var kept []credential
	if err := json.Unmarshal(secret, &kept); err != nil {
		// The error could quote the secret.
		return nil, errors.New("the app's pairings in the keyring aren't readable")
	}
	return kept, nil
}

func (k *keyring) Runners(ctx context.Context) ([]pairedrunners.Runner, error) {
	kept, err := k.credentials(ctx)
	var runners []pairedrunners.Runner
	for _, c := range kept {
		runners = append(runners, pairedrunners.Runner{Name: c.Name, Addresses: c.Addresses, KeyHash: c.Pin, DeviceID: c.DeviceID})
	}
	return runners, err
}

func (k *keyring) Signer(r pairedrunners.Runner) crypto.Signer {
	return signer{sign: func(message []byte) ([]byte, error) {
		kept, err := k.credentials(context.Background())
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(kept, func(c credential) bool { return c.Pin == r.KeyHash })
		if i < 0 {
			return nil, errors.New("the app is no longer paired with " + r.Name)
		}
		parsed, err := x509.ParsePKCS8PrivateKey(kept[i].Key)
		key, ok := parsed.(*ecdsa.PrivateKey)
		if err != nil || !ok {
			return nil, errors.New("the app's key for " + r.Name + " is damaged")
		}
		return crypto.SignMessage(key, rand.Reader, message, crypto.SHA256)
	}}
}

func (k *keyring) NewDevice(context.Context) (NewDevice, error) {
	if _, err := k.unlocked(); err != nil {
		return nil, err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("making a device key: %w", err)
	}
	presence, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("making a presence key: %w", err)
	}
	return keyringDevice{key, presence, k}, nil
}

type keyringDevice struct {
	key, presence *ecdsa.PrivateKey
	keyring       *keyring
}

func (d keyringDevice) Points() (key, presence []byte) {
	key, _ = d.key.PublicKey.Bytes()
	presence, _ = d.presence.PublicKey.Bytes()
	return key, presence
}

func (d keyringDevice) Keep(ctx context.Context, r pairedrunners.Runner, replaces []pairedrunners.Runner) error {
	password, err := d.keyring.unlocked()
	if err != nil {
		return err
	}
	key, err := x509.MarshalPKCS8PrivateKey(d.key)
	if err != nil {
		return fmt.Errorf("encoding the device key: %w", err)
	}
	presence, err := x509.MarshalPKCS8PrivateKey(d.presence)
	if err != nil {
		return fmt.Errorf("encoding the presence key: %w", err)
	}
	sealed, err := seal(presence, password)
	if err != nil {
		return err
	}
	// Read again, since the app keeps its pairings in the same secret.
	kept, err := d.keyring.credentials(ctx)
	if err != nil {
		return err
	}
	kept = slices.DeleteFunc(kept, func(c credential) bool {
		return c.Pin == r.KeyHash || slices.ContainsFunc(replaces, func(old pairedrunners.Runner) bool { return old.KeyHash == c.Pin })
	})
	secret, err := json.Marshal(append(kept, credential{r.Name, r.Addresses, r.KeyHash, r.DeviceID, key, sealed}))
	if err != nil {
		return fmt.Errorf("encoding the pairings: %w", err)
	}
	return d.keyring.item.write(ctx, secret)
}

// How the Linux app seals a presence key (Linux/src/Pairing/PresenceKey.cpp): the salt, the nonce,
// AES-GCM's tag, then the encrypted key.
const (
	saltSize   = 16
	nonceSize  = 12
	tagSize    = 16
	scryptCost = 1 << 17
)

func gcm(password string, salt []byte) (cipher.AEAD, error) {
	derived, err := scrypt.Key([]byte(password), salt, scryptCost, 8, 1, 32)
	if err != nil {
		return nil, fmt.Errorf("sealing the presence key: %w", err)
	}
	block, err := aes.NewCipher(derived)
	if err != nil {
		return nil, fmt.Errorf("sealing the presence key: %w", err)
	}
	return cipher.NewGCM(block)
}

func seal(plain []byte, password string) ([]byte, error) {
	header := make([]byte, saltSize+nonceSize)
	_, _ = rand.Read(header)
	aead, err := gcm(password, header[:saltSize])
	if err != nil {
		return nil, err
	}
	// Go puts the tag last.
	out := aead.Seal(nil, header[saltSize:], plain, nil)
	encrypted, tag := out[:len(out)-tagSize], out[len(out)-tagSize:]
	return slices.Concat(header, tag, encrypted), nil
}
