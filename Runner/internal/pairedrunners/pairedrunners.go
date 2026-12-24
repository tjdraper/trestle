// Package pairedrunners keeps the runners on other computers that this computer's trestle command
// paired with, and pairs with and connects to runners as whichever device has a key.
package pairedrunners

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/client"
	"github.com/tjdraper/trestle/Runner/internal/devicekeys"
	"github.com/tjdraper/trestle/Runner/internal/pairing"
	"github.com/tjdraper/trestle/Runner/internal/tlsidentity"
)

const (
	codeSignInFailed   = 1002
	codePairingRefused = 1005
)

// Runner is a paired runner. Its device key is kept apart, in the Store's Keys, under KeyName.
type Runner struct {
	Name      string   `json:"name"`
	Addresses []string `json:"addresses"`
	KeyHash   string   `json:"keyHash"`
	DeviceID  string   `json:"deviceId"`
	PairedAt  string   `json:"pairedAt"`
}

// KeyName names the runner's device key by its key hash, in base64url so it's safe in a file name.
func (r Runner) KeyName() string {
	hash, _ := base64.StdEncoding.DecodeString(r.KeyHash)
	return base64.RawURLEncoding.EncodeToString(hash)
}

// Store is where the pairings are kept.
type Store struct {
	DataDir string
	Keys    devicekeys.Keys
}

func (s Store) path() string { return filepath.Join(s.DataDir, "runners.json") }

// List returns the paired runners, or none when this computer never paired.
func (s Store) List() ([]Runner, error) {
	data, err := os.ReadFile(s.path())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the paired runners: %w", err)
	}
	var list []Runner
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("reading %s: %w", s.path(), err)
	}
	return list, nil
}

// Save replaces the paired runners.
func (s Store) Save(list []Runner) error {
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding the paired runners: %w", err)
	}
	if err := os.MkdirAll(s.DataDir, 0o700); err != nil {
		return fmt.Errorf("saving the paired runners: %w", err)
	}
	return devicekeys.WritePrivateFile(s.path(), append(data, '\n'))
}

// Find finds a paired runner by its name, ignoring case.
func Find(list []Runner, name string) (Runner, bool) {
	i := slices.IndexFunc(list, func(r Runner) bool { return strings.EqualFold(r.Name, name) })
	if i < 0 {
		return Runner{}, false
	}
	return list[i], true
}

// Refused is why a runner can't be used until this computer pairs with it again, as a sentence for
// a person. Trying again changes nothing.
type Refused string

func (r Refused) Error() string { return string(r) }

// Unreachable is a paired runner that didn't answer at any of its addresses.
type Unreachable struct{ Runner Runner }

func (u Unreachable) Error() string {
	return u.Runner.Name + " didn't answer at " + strings.Join(u.Runner.Addresses, ", ") + "."
}

// Connect connects to a paired runner over TLS and signs in as this computer's trestle command.
func (s Store) Connect(ctx context.Context, r Runner, hello client.Hello) (*client.Client, error) {
	der, err := s.Keys.Load(r.KeyName())
	if errors.Is(err, devicekeys.ErrNoKey) {
		return nil, Refused("This computer's key for " + r.Name + " is missing. Pair with it again.")
	}
	if err != nil {
		return nil, err
	}
	parsed, err := x509.ParsePKCS8PrivateKey(der)
	key, ok := parsed.(*ecdsa.PrivateKey)
	if err != nil || !ok {
		return nil, Refused("This computer's key for " + r.Name + " is damaged. Pair with it again.")
	}
	return Connect(ctx, r, key, hello)
}

// Connect connects to a paired runner over TLS and signs in as the device that key belongs to.
func Connect(ctx context.Context, r Runner, key crypto.Signer, hello client.Hello) (*client.Client, error) {
	c, err := dial(ctx, r, hello)
	if errors.Is(err, tlsidentity.ErrWrongKey) {
		return nil, Refused(r.Name + " answered with a different key from the one it paired with, so trestle refused it. If its key really changed, pair with it again.")
	}
	if err != nil {
		return nil, err
	}
	if err := c.SignIn(ctx, r.DeviceID, key); err != nil {
		_ = c.Close()
		if isCode(err, codeSignInFailed) {
			return nil, Refused(r.Name + " refused this computer. It may have been revoked there. Pair with it again.")
		}
		return nil, err
	}
	return c, nil
}

func dial(ctx context.Context, r Runner, hello client.Hello) (*client.Client, error) {
	hash, err := base64.StdEncoding.DecodeString(r.KeyHash)
	if err != nil || len(hash) != 32 {
		return nil, Refused("The record of " + r.Name + " is damaged. Pair with it again.")
	}
	c, err := client.DialTLS(ctx, r.Addresses, [32]byte(hash), hello)
	if errors.Is(err, client.ErrUnreachable) {
		return nil, Unreachable{r}
	}
	return c, err
}

func isCode(err error, code int) bool {
	var e *client.Error
	return errors.As(err, &e) && e.Code == code
}

// Device is a new device as a runner records it (spec §12). Its keys are uncompressed points.
type Device struct {
	Name, Kind, Platform string
	PublicKey            []byte
	// PresenceKey proves a person is there, and is empty for a device that has none.
	PresenceKey []byte
}

// ErrBadCode is returned for text that isn't a pairing code.
var ErrBadCode = errors.New("that isn't a Trestle pairing code")

// Pair pairs a new device with the runner a code names. The connection is pinned to the code's key
// before anything is sent, and hasn't signed in yet.
func Pair(ctx context.Context, text string, device Device, hello client.Hello) (Runner, *client.Client, error) {
	code, err := pairing.ParseCode(text)
	if err != nil {
		return Runner{}, nil, ErrBadCode
	}
	if hash, err := base64.StdEncoding.DecodeString(code.KeyHash); err != nil || len(hash) != 32 {
		return Runner{}, nil, ErrBadCode
	}
	if expires, err := time.Parse(time.RFC3339, code.ExpiresAt); err == nil && time.Now().After(expires) {
		return Runner{}, nil, Refused("That pairing code has expired. Open a new pairing window on " + code.Name + ".")
	}
	r := Runner{Name: code.Name, Addresses: code.Addresses, KeyHash: code.KeyHash}
	c, err := dial(ctx, r, hello)
	if errors.Is(err, tlsidentity.ErrWrongKey) {
		return Runner{}, nil, Refused(code.Name + " answered with a different key from the one in the code, so trestle refused it.")
	}
	if err != nil {
		return Runner{}, nil, err
	}
	params := map[string]any{
		"token":     code.Token,
		"device":    map[string]string{"name": device.Name, "kind": device.Kind, "platform": device.Platform},
		"publicKey": base64.StdEncoding.EncodeToString(device.PublicKey),
	}
	if len(device.PresenceKey) > 0 {
		params["presenceKey"] = base64.StdEncoding.EncodeToString(device.PresenceKey)
	}
	var paired struct {
		DeviceID string `json:"deviceId"`
		Runner   struct {
			Name string `json:"name"`
		} `json:"runner"`
	}
	if err := c.Call(ctx, "pairing/pair", params, &paired); err != nil {
		_ = c.Close()
		if isCode(err, codePairingRefused) {
			return Runner{}, nil, Refused(code.Name + " refused the code. It may have been used already, or its window closed.")
		}
		return Runner{}, nil, err
	}
	r.Name, r.DeviceID, r.PairedAt = paired.Runner.Name, paired.DeviceID, time.Now().UTC().Format(time.RFC3339)
	return r, c, nil
}
