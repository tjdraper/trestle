// Package remote is the runners on other computers that this runner paired with as a device, and
// connecting to them for programs on its own computer, such as a session's agent, which then
// drive their sessions without a device key of their own (Protocol/spec.md §12).
package remote

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/client"
	"github.com/tjdraper/trestle/Runner/internal/devicekeys"
	"github.com/tjdraper/trestle/Runner/internal/pairing"
	"github.com/tjdraper/trestle/Runner/internal/store"
	"github.com/tjdraper/trestle/Runner/internal/tlsidentity"
)

// Self describes this runner to the runners it pairs with.
type Self struct {
	Name     string
	Version  string
	Platform string
}

// Runners are the runners this runner paired with.
type Runners struct {
	store *store.Store
	keys  devicekeys.Keys
	self  Self
	log   *slog.Logger
	now   func() time.Time
}

// New makes the runners kept in db, with their device keys in keys.
func New(db *store.Store, keys devicekeys.Keys, self Self, log *slog.Logger) *Runners {
	return &Runners{store: db, keys: keys, self: self, log: log, now: time.Now}
}

// ErrNotFound is returned for a name this runner hasn't paired with.
var ErrNotFound = errors.New("remote: this runner hasn't paired with a runner of that name")

// The protocol's error codes for pairing with and reaching another runner (spec §14).
const (
	codeSignInFailed      = 1002
	codePairingRefused    = 1005
	codeRunnerUnreachable = 1050
)

// unreachable is the error for another runner that didn't answer, showed the wrong key, or
// refused to sign this runner in.
func unreachable(reason, message string) *client.Error {
	data, _ := json.Marshal(map[string]string{"reason": reason})
	return &client.Error{Code: codeRunnerUnreachable, Message: message, Data: data}
}

// keyName names a pairing's device key by the other runner's key hash, in base64url so it's safe
// in a file name.
func keyName(r store.PairedRunner) string {
	hash, _ := base64.StdEncoding.DecodeString(r.KeyHash)
	return base64.RawURLEncoding.EncodeToString(hash)
}

// List returns every runner this runner paired with.
func (r *Runners) List(ctx context.Context) ([]store.PairedRunner, error) {
	return r.store.PairedRunners(ctx)
}

func (r *Runners) find(ctx context.Context, name string) (store.PairedRunner, error) {
	list, err := r.store.PairedRunners(ctx)
	if err != nil {
		return store.PairedRunner{}, err
	}
	i := slices.IndexFunc(list, func(p store.PairedRunner) bool { return strings.EqualFold(p.Name, name) })
	if i < 0 {
		return store.PairedRunner{}, ErrNotFound
	}
	return list[i], nil
}

// Pair pairs this runner with the runner whose pairing code it's given, as a runner acting as a
// device, and signs in once to check the pairing works.
func (r *Runners) Pair(ctx context.Context, text string) (store.PairedRunner, error) {
	code, err := pairing.ParseCode(text)
	hash, hashErr := base64.StdEncoding.DecodeString(code.KeyHash)
	if err != nil || hashErr != nil || len(hash) != 32 {
		return store.PairedRunner{}, &client.Error{Code: -32602, Message: "That isn't a Trestle pairing code."}
	}
	if expires, err := time.Parse(time.RFC3339, code.ExpiresAt); err == nil && r.now().After(expires) {
		return store.PairedRunner{}, &client.Error{Code: codePairingRefused, Message: "That pairing code has expired. Open a new pairing window on " + code.Name + "."}
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return store.PairedRunner{}, fmt.Errorf("remote: making a device key: %w", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return store.PairedRunner{}, fmt.Errorf("remote: encoding the device key: %w", err)
	}
	public, err := key.PublicKey.Bytes()
	if err != nil {
		return store.PairedRunner{}, fmt.Errorf("remote: encoding the device key: %w", err)
	}

	c, err := r.dial(ctx, code.Name, code.Addresses, hash)
	if err != nil {
		return store.PairedRunner{}, err
	}
	defer func() { _ = c.Close() }()
	var paired struct {
		DeviceID string `json:"deviceId"`
		Runner   struct {
			Name string `json:"name"`
		} `json:"runner"`
	}
	err = c.Call(ctx, "pairing/pair", map[string]any{
		"token":     code.Token,
		"device":    map[string]string{"name": r.self.Name, "kind": "runner", "platform": r.self.Platform},
		"publicKey": base64.StdEncoding.EncodeToString(public),
	}, &paired)
	if err != nil {
		return store.PairedRunner{}, passOn(err, code.Name)
	}

	p := store.PairedRunner{
		Name: paired.Runner.Name, Addresses: code.Addresses, KeyHash: code.KeyHash,
		DeviceID: paired.DeviceID, PairedAt: r.now().UTC().Truncate(time.Second),
	}
	if err := r.keys.Save(keyName(p), der); err != nil {
		return store.PairedRunner{}, err
	}
	replaced, err := r.store.SavePairedRunner(ctx, p)
	if err != nil {
		return store.PairedRunner{}, err
	}
	for _, old := range replaced {
		if keyName(old) != keyName(p) {
			if err := r.keys.Delete(keyName(old)); err != nil {
				r.log.Warn("couldn't delete the key of a pairing another replaced", "error", err)
			}
		}
	}
	if err := c.SignIn(ctx, p.DeviceID, key); err != nil {
		return store.PairedRunner{}, passOn(err, p.Name)
	}
	r.log.Info("paired with another runner", "replaced", len(replaced))
	return p, nil
}

// Forget forgets a pairing and its key. The other runner lists this one until it's revoked there.
func (r *Runners) Forget(ctx context.Context, name string) error {
	p, err := r.find(ctx, name)
	if err != nil {
		return err
	}
	if err := r.store.RemovePairedRunner(ctx, p.KeyHash); err != nil {
		return err
	}
	if err := r.keys.Delete(keyName(p)); err != nil {
		return err
	}
	r.log.Info("forgot another runner")
	return nil
}

// Connect connects to a paired runner over TLS and signs in as this runner's device. The client
// keeps the connection alive and signed in until it's closed.
func (r *Runners) Connect(ctx context.Context, name string) (*client.Client, error) {
	p, err := r.find(ctx, name)
	if err != nil {
		return nil, err
	}
	der, err := r.keys.Load(keyName(p))
	if errors.Is(err, devicekeys.ErrNoKey) {
		return nil, &client.Error{Code: -32603, Message: "This runner's key for " + p.Name + " is missing. Pair it with " + p.Name + " again."}
	}
	if err != nil {
		return nil, err
	}
	parsed, err := x509.ParsePKCS8PrivateKey(der)
	key, ok := parsed.(*ecdsa.PrivateKey)
	if err != nil || !ok {
		return nil, &client.Error{Code: -32603, Message: "This runner's key for " + p.Name + " is damaged. Pair it with " + p.Name + " again."}
	}
	hash, err := base64.StdEncoding.DecodeString(p.KeyHash)
	if err != nil || len(hash) != 32 {
		return nil, &client.Error{Code: -32603, Message: "The record of " + p.Name + " is damaged. Pair it with " + p.Name + " again."}
	}
	c, err := r.dial(ctx, p.Name, p.Addresses, hash)
	if err != nil {
		return nil, err
	}
	if err := c.SignIn(ctx, p.DeviceID, key); err != nil {
		_ = c.Close()
		return nil, passOn(err, p.Name)
	}
	return c, nil
}

func (r *Runners) dial(ctx context.Context, name string, addresses []string, hash []byte) (*client.Client, error) {
	hello := client.Hello{Name: "Trestle runner", Version: r.self.Version, Platform: r.self.Platform}
	c, err := client.DialTLS(ctx, addresses, [32]byte(hash), hello)
	switch {
	case errors.Is(err, tlsidentity.ErrWrongKey):
		return nil, unreachable("wrongKey", name+" answered with a different key from the one it paired with, so this runner refused it. If its key really changed, pair with it again.")
	case err != nil:
		return nil, passOn(err, name)
	}
	return c, nil
}

// passOn is the error for another runner's answer: its own refusal as it came, a refused sign-in
// as runnerUnreachable, and anything else as unreachable.
func passOn(err error, name string) error {
	var e *client.Error
	switch {
	case errors.As(err, &e) && e.Code == codeSignInFailed:
		return unreachable("refused", name+" refused this runner. It may have revoked it, or stopped letting runners drive it.")
	case errors.As(err, &e):
		return e
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	default:
		return unreachable("unreachable", name+" didn't answer.")
	}
}
