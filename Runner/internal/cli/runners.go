package cli

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/tjdraper/trestle/Runner/internal/client"
	"github.com/tjdraper/trestle/Runner/internal/pairedrunners"
	"github.com/tjdraper/trestle/Runner/internal/pairing"
)

// pairings is the runners this CLI paired with.
func (inv *invocation) pairings() pairedrunners.Store {
	return pairedrunners.Store{DataDir: inv.env.DataDir, Keys: inv.env.DeviceKeys}
}

// connectToRunner reaches a runner on another computer, through this CLI's own pairing with it or
// through this computer's runner's (Protocol/spec.md §12). A person at a terminal goes through the
// CLI's own first, since a runner acting as a device is refused what needs a person. Anything else,
// such as a session's agent, goes through the runner's first, so the other runner knows nobody is
// at it.
func (inv *invocation) connectToRunner(name string) (*client.Client, error) {
	list, err := inv.pairings().List()
	if err != nil {
		return nil, err
	}
	own, hasOwn := pairedrunners.Find(list, name)
	if hasOwn && inv.canAsk() {
		return inv.connectTo(own)
	}
	// The runner on this computer may not be running, may predate relaying, or may not have paired
	// with this one, and then the CLI's own pairing is the way there.
	c, err := inv.connectLocal()
	if err != nil {
		if hasOwn {
			return inv.connectTo(own)
		}
		return nil, failure("This computer hasn't paired with " + name + ", and its runner, which may have, isn't answering: " + err.Error())
	}
	// A session reporting back to one on the same computer names that computer's own runner, as
	// trestle self prints it for another computer's sessions to use.
	if strings.EqualFold(c.Runner().Name, name) {
		return c, nil
	}
	if err := c.Relay(inv.ctx, name); err != nil {
		_ = c.Close()
		switch {
		case hasOwn && (isCode(err, codeNotFound) || isCode(err, -32601)):
			return inv.connectTo(own)
		case isCode(err, codeNotFound):
			return nil, failure("Neither this computer nor its runner has paired with " + name + ". List the runners they have with: trestle runners")
		}
		return nil, err
	}
	return c, nil
}

// connectTo connects to a paired runner over TLS and signs in as this CLI's device.
func (inv *invocation) connectTo(r pairedrunners.Runner) (*client.Client, error) {
	return inv.pairings().Connect(inv.ctx, r, inv.hello())
}

// runPair pairs this computer with the runner a pairing code names, or, with no code, opens a
// pairing window on this computer's runner and prints the code another device pairs with.
func runPair(inv *invocation, args []string) error {
	fs := inv.flags(true)
	forRunner := fs.Bool("for-runner", false, "")
	asRunner := fs.Bool("as-runner", false, "")
	pos, err := inv.parse(fs, args, 0, 1)
	switch {
	case err != nil:
		return err
	case *forRunner && (*asRunner || len(pos) > 0):
		return usageError("--for-runner opens a window, and takes no code")
	case *asRunner && len(pos) == 0:
		return usageError("--as-runner needs the code another runner's window shows")
	case len(pos) == 0:
		return openPairingWindow(inv, *forRunner)
	case *asRunner:
		return pairRunner(inv, pos[0])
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

	r, c, err := pairedrunners.Pair(inv.ctx, pos[0], pairedrunners.Device{
		Name: inv.env.DeviceName, Kind: "cli", Platform: inv.env.Platform, PublicKey: public,
	}, inv.hello())
	if errors.Is(err, pairedrunners.ErrBadCode) {
		return usageError(err.Error())
	}
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()

	if err := inv.env.DeviceKeys.Save(r.KeyName(), der); err != nil {
		return err
	}
	list, err := inv.pairings().List()
	if err != nil {
		return err
	}
	// Pairing again with a runner, or with another runner of the same name, replaces it.
	list = slices.DeleteFunc(list, func(old pairedrunners.Runner) bool {
		return old.KeyHash == r.KeyHash || strings.EqualFold(old.Name, r.Name)
	})
	if err := inv.pairings().Save(append(list, r)); err != nil {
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

// pairRunner pairs this computer's runner with the runner whose code it's given, so programs here,
// such as a session's agent, can drive that runner's sessions with --runner.
func pairRunner(inv *invocation, code string) error {
	if inv.runner != "" {
		return usageError("--as-runner pairs this computer's runner, so it takes no --runner")
	}
	if _, err := pairing.ParseCode(code); err != nil {
		return usageError("that isn't a Trestle pairing code")
	}
	c, err := inv.connectLocal()
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	var paired struct {
		Runner struct {
			Name string `json:"name"`
		} `json:"runner"`
	}
	err = c.Call(inv.ctx, "runners/pair", map[string]string{"code": code}, &paired)
	switch {
	case isCode(err, codePairingRefused):
		return failure("The other runner refused the code. It may have been used already, or its window closed.")
	case isCode(err, -32602):
		return failure(err.Error() + " On the other computer, open a window for a runner with: trestle pair --for-runner")
	case err != nil:
		return err
	}
	if inv.json {
		return inv.printJSON(map[string]any{"runner": paired.Runner.Name, "through": c.Runner().Name})
	}
	inv.printf("%s's runner paired with %s. Programs here, such as sessions' agents, can use it with: trestle --runner %s <command>\n",
		c.Runner().Name, paired.Runner.Name, strings.ToLower(paired.Runner.Name))
	return nil
}

// runnerPairing is a runner this computer's runner paired with, as runners/list has it.
type runnerPairing struct {
	Name      string   `json:"name"`
	Addresses []string `json:"addresses"`
	PairedAt  string   `json:"pairedAt"`
}

// runRunners lists the runners this computer paired with, through this CLI or its runner, forgets
// one, or lets other runners drive this computer's runner or stops them.
func runRunners(inv *invocation, args []string) error {
	pos, err := inv.parse(inv.flags(true), args, 0, 2)
	if err != nil {
		return err
	}
	if inv.runner != "" {
		return usageError("trestle runners is about this computer, so it takes no --runner")
	}
	switch {
	case len(pos) == 2 && pos[0] == "forget":
		return forgetRunner(inv, pos[1])
	case len(pos) == 1 && (pos[0] == "allow" || pos[0] == "disallow"):
		return allowRunners(inv, pos[0] == "allow")
	case len(pos) != 0:
		return usageError("give no arguments to list the runners, forget and a runner's name, or allow or disallow")
	}

	list, err := inv.pairings().List()
	if err != nil {
		return err
	}
	// The runner's pairings are listed when it's running, and left out when it isn't.
	var through []runnerPairing
	var allowed *bool
	if c, err := inv.connectLocal(); err == nil {
		defer func() { _ = c.Close() }()
		var answer struct {
			Runners []runnerPairing `json:"runners"`
		}
		var current struct {
			Settings struct {
				AllowRunners bool `json:"allowRunners"`
			} `json:"settings"`
		}
		if err := c.Call(inv.ctx, "runners/list", nil, &answer); err != nil {
			return err
		}
		if err := c.Call(inv.ctx, "settings/get", nil, &current); err != nil {
			return err
		}
		through, allowed = answer.Runners, &current.Settings.AllowRunners
	}

	if inv.json {
		if list == nil {
			list = []pairedrunners.Runner{}
		}
		out := map[string]any{"runners": list}
		if allowed != nil {
			out["throughRunner"], out["allowRunners"] = through, *allowed
		}
		return inv.printJSON(out)
	}
	for _, r := range list {
		inv.printf("%s\t%s\tpaired with this CLI\n", r.Name, strings.Join(r.Addresses, ", "))
	}
	for _, r := range through {
		inv.printf("%s\t%s\tpaired with this computer's runner\n", r.Name, strings.Join(r.Addresses, ", "))
	}
	if len(list) == 0 && len(through) == 0 {
		inv.printf("This computer hasn't paired with any runner. Pair with: trestle pair <code>\n")
	}
	switch {
	case allowed == nil:
	case *allowed:
		inv.printf("Other runners can pair with this computer's runner and drive its sessions. Stop them with: trestle runners disallow\n")
	default:
		inv.printf("Other runners can't drive this computer's runner. Let them with: trestle runners allow\n")
	}
	return nil
}

// forgetRunner forgets a runner wherever this computer paired with it: in this CLI, in its runner,
// or both.
func forgetRunner(inv *invocation, name string) error {
	list, err := inv.pairings().List()
	if err != nil {
		return err
	}
	forgot := false
	if r, ok := pairedrunners.Find(list, name); ok {
		list = slices.DeleteFunc(list, func(old pairedrunners.Runner) bool { return old.KeyHash == r.KeyHash })
		if err := inv.pairings().Save(list); err != nil {
			return err
		}
		if err := inv.env.DeviceKeys.Delete(r.KeyName()); err != nil {
			return err
		}
		forgot = true
	}
	c, err := inv.connectLocal()
	switch {
	case errors.Is(err, errNoRunner) && forgot:
	case err != nil:
		return err
	default:
		defer func() { _ = c.Close() }()
		err := c.Call(inv.ctx, "runners/forget", map[string]string{"name": name}, nil)
		switch {
		case err == nil:
			forgot = true
		case !isCode(err, codeNotFound):
			return err
		}
	}
	if !forgot {
		return failure("This computer hasn't paired with " + name + ".")
	}
	if !inv.json {
		inv.printf("Forgot %s. It still lists this computer until it's revoked there.\n", name)
	}
	return nil
}

// allowRunners lets other runners pair with this computer's runner and drive its sessions, which
// needs a person to confirm at a terminal, or stops them.
func allowRunners(inv *invocation, allow bool) error {
	if allow && !inv.canAsk() {
		return errNoTerminal
	}
	c, err := inv.connectLocal()
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	name := c.Runner().Name
	if allow {
		ok, err := inv.confirm("Let other runners pair with " + name + " and drive its sessions? Every program on a paired runner's computer, such as its sessions' agents, can then start and prompt sessions here, though never answer a permission request.")
		if err != nil || !ok {
			return err
		}
	}
	params := map[string]any{"settings": map[string]bool{"allowRunners": allow}, "byPerson": allow}
	if err := c.Call(inv.ctx, "settings/update", params, nil); err != nil {
		return err
	}
	switch {
	case inv.json:
		return inv.printJSON(map[string]bool{"allowRunners": allow})
	case allow:
		inv.printf("Other runners can now pair with %s. Open a window for one with: trestle pair --for-runner\n", name)
	default:
		inv.printf("Other runners can no longer drive %s. Those that paired stay paired, and work again if you allow runners again.\n", name)
	}
	return nil
}
