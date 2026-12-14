package cli

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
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
	"github.com/tjdraper/trestle/Runner/internal/pairing"
	"github.com/tjdraper/trestle/Runner/internal/tlsidentity"
)

// pairedRunner is a runner on another computer this CLI paired with. Its device key is kept apart,
// in DeviceKeys, under keyName.
type pairedRunner struct {
	Name      string   `json:"name"`
	Addresses []string `json:"addresses"`
	KeyHash   string   `json:"keyHash"`
	DeviceID  string   `json:"deviceId"`
	PairedAt  string   `json:"pairedAt"`
}

// keyName names the runner's device key by its key hash, in base64url so it's safe in a file name.
func (r pairedRunner) keyName() string {
	hash, _ := base64.StdEncoding.DecodeString(r.KeyHash)
	return base64.RawURLEncoding.EncodeToString(hash)
}

func (inv *invocation) runnersPath() string {
	return filepath.Join(inv.env.DataDir, "runners.json")
}

func (inv *invocation) pairedRunners() ([]pairedRunner, error) {
	data, err := os.ReadFile(inv.runnersPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the paired runners: %w", err)
	}
	var list []pairedRunner
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("reading %s: %w", inv.runnersPath(), err)
	}
	return list, nil
}

func (inv *invocation) savePairedRunners(list []pairedRunner) error {
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding the paired runners: %w", err)
	}
	if err := os.MkdirAll(inv.env.DataDir, 0o700); err != nil {
		return fmt.Errorf("saving the paired runners: %w", err)
	}
	return writePrivateFile(inv.runnersPath(), append(data, '\n'))
}

// findRunner finds a paired runner by its name, ignoring case.
func findRunner(list []pairedRunner, name string) (pairedRunner, bool) {
	i := slices.IndexFunc(list, func(r pairedRunner) bool { return strings.EqualFold(r.Name, name) })
	if i < 0 {
		return pairedRunner{}, false
	}
	return list[i], true
}

// connectTo connects to a paired runner over TLS and signs in as this CLI's device.
func (inv *invocation) connectTo(r pairedRunner) (*client.Client, error) {
	hash, err := base64.StdEncoding.DecodeString(r.KeyHash)
	if err != nil || len(hash) != 32 {
		return nil, failure("The record of " + r.Name + " is damaged. Pair with it again.")
	}
	der, err := inv.env.DeviceKeys.Load(r.keyName())
	if errors.Is(err, errNoDeviceKey) {
		return nil, failure("This computer's key for " + r.Name + " is missing. Pair with it again.")
	}
	if err != nil {
		return nil, err
	}
	parsed, err := x509.ParsePKCS8PrivateKey(der)
	key, ok := parsed.(*ecdsa.PrivateKey)
	if err != nil || !ok {
		return nil, failure("This computer's key for " + r.Name + " is damaged. Pair with it again.")
	}

	c, err := client.DialTLS(inv.ctx, r.Addresses, [32]byte(hash), inv.hello())
	switch {
	case errors.Is(err, tlsidentity.ErrWrongKey):
		return nil, failure(r.Name + " answered with a different key from the one it paired with, so trestle refused it. If its key really changed, pair with it again.")
	case errors.Is(err, client.ErrUnreachable):
		return nil, unreachable{r}
	case err != nil:
		return nil, err
	}
	if err := c.SignIn(inv.ctx, r.DeviceID, key); err != nil {
		_ = c.Close()
		if isCode(err, codeSignInFailed) {
			return nil, failure(r.Name + " refused this computer. It may have been revoked there. Pair with it again.")
		}
		return nil, err
	}
	return c, nil
}

// unreachable is a paired runner that didn't answer at any of its addresses.
type unreachable struct{ runner pairedRunner }

func (u unreachable) Error() string {
	return u.runner.Name + " didn't answer at " + strings.Join(u.runner.Addresses, ", ") + "."
}

// runPair pairs this computer with the runner a pairing code names, or, with no code, opens a
// pairing window on this computer's runner and prints the code another device pairs with.
func runPair(inv *invocation, args []string) error {
	pos, err := inv.parse(inv.flags(true), args, 0, 1)
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return openPairingWindow(inv)
	}
	code, err := pairing.ParseCode(pos[0])
	if err != nil {
		return usageError("that isn't a Trestle pairing code")
	}
	hash, err := base64.StdEncoding.DecodeString(code.KeyHash)
	if err != nil || len(hash) != 32 {
		return usageError("that isn't a Trestle pairing code")
	}
	if expires, err := time.Parse(time.RFC3339, code.ExpiresAt); err == nil && time.Now().After(expires) {
		return failure("That pairing code has expired. Open a new pairing window on " + code.Name + ".")
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return fmt.Errorf("making a device key: %w", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return fmt.Errorf("encoding the device key: %w", err)
	}
	public, err := key.PublicKey.Bytes()
	if err != nil {
		return fmt.Errorf("encoding the device key: %w", err)
	}

	c, err := client.DialTLS(inv.ctx, code.Addresses, [32]byte(hash), inv.hello())
	switch {
	case errors.Is(err, tlsidentity.ErrWrongKey):
		return failure(code.Name + " answered with a different key from the one in the code, so trestle refused it.")
	case errors.Is(err, client.ErrUnreachable):
		return unreachable{pairedRunner{Name: code.Name, Addresses: code.Addresses}}
	case err != nil:
		return err
	}
	defer func() { _ = c.Close() }()
	var paired struct {
		DeviceID string `json:"deviceId"`
		Runner   struct {
			Name string `json:"name"`
		} `json:"runner"`
	}
	err = c.Call(inv.ctx, "pairing/pair", map[string]any{
		"token":     code.Token,
		"device":    map[string]string{"name": inv.env.DeviceName, "kind": "cli", "platform": inv.env.Platform},
		"publicKey": base64.StdEncoding.EncodeToString(public),
	}, &paired)
	if isCode(err, codePairingRefused) {
		return failure(code.Name + " refused the code. It may have been used already, or its window closed.")
	}
	if err != nil {
		return err
	}

	r := pairedRunner{
		Name: paired.Runner.Name, Addresses: code.Addresses, KeyHash: code.KeyHash,
		DeviceID: paired.DeviceID, PairedAt: time.Now().UTC().Format(time.RFC3339),
	}
	if err := inv.env.DeviceKeys.Save(r.keyName(), der); err != nil {
		return err
	}
	list, err := inv.pairedRunners()
	if err != nil {
		return err
	}
	// Pairing again with a runner, or with another runner of the same name, replaces it.
	list = slices.DeleteFunc(list, func(old pairedRunner) bool {
		return old.KeyHash == r.KeyHash || strings.EqualFold(old.Name, r.Name)
	})
	if err := inv.savePairedRunners(append(list, r)); err != nil {
		return err
	}
	if err := c.SignIn(inv.ctx, r.DeviceID, key); err != nil {
		return fmt.Errorf("paired with %s, but signing in failed: %w", r.Name, err)
	}
	if inv.json {
		return inv.printJSON(map[string]any{"runner": r.Name, "deviceId": r.DeviceID})
	}
	inv.printf("Paired with %s. Use it with: trestle --runner %s <command>\n", r.Name, strings.ToLower(r.Name))
	return nil
}

// runRunners lists the runners this computer paired with, or forgets one.
func runRunners(inv *invocation, args []string) error {
	pos, err := inv.parse(inv.flags(true), args, 0, 2)
	if err != nil {
		return err
	}
	list, err := inv.pairedRunners()
	if err != nil {
		return err
	}
	switch {
	case len(pos) == 2 && pos[0] == "forget":
		r, ok := findRunner(list, pos[1])
		if !ok {
			return failure("This computer hasn't paired with " + pos[1] + ".")
		}
		list = slices.DeleteFunc(list, func(old pairedRunner) bool { return old.KeyHash == r.KeyHash })
		if err := inv.savePairedRunners(list); err != nil {
			return err
		}
		if err := inv.env.DeviceKeys.Delete(r.keyName()); err != nil {
			return err
		}
		if !inv.json {
			inv.printf("Forgot %s. It still lists this computer until it's revoked there.\n", r.Name)
		}
		return nil
	case len(pos) != 0:
		return usageError("give no arguments to list the runners, or forget and a runner's name")
	}
	if inv.json {
		if list == nil {
			list = []pairedRunner{}
		}
		return inv.printJSON(map[string]any{"runners": list})
	}
	if len(list) == 0 {
		inv.printf("This computer hasn't paired with any runner. Pair with: trestle pair <code>\n")
		return nil
	}
	for _, r := range list {
		inv.printf("%s\t%s\n", r.Name, strings.Join(r.Addresses, ", "))
	}
	return nil
}
