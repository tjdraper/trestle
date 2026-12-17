package cli

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/client"
)

// openPairingWindow opens a pairing window on this computer's runner, prints its code, and waits
// until a device pairs or the window closes. It needs a person at a terminal, who confirms, then
// proves they're there: with Touch ID or the password on the Mac, which the runner asks for itself,
// or the account password on Linux, which the CLI reads and the runner checks (Protocol/spec.md §5).
func openPairingWindow(inv *invocation, forRunner bool) error {
	if inv.runner != "" {
		// The CLI has no presence key, so it can open a window only on its own computer.
		return failure("trestle opens a pairing window only on this computer's runner. Run trestle pair on " + inv.runner + " itself.")
	}
	if !inv.canAsk() {
		return errNoTerminal
	}
	c, err := inv.connect()
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	name := c.Runner().Name
	question := "Open a pairing window on " + name + "? A device with its code can then use every session here."
	if forRunner {
		var current struct {
			Settings struct {
				AllowRunners bool `json:"allowRunners"`
			} `json:"settings"`
		}
		if err := c.Call(inv.ctx, "settings/get", nil, &current); err != nil {
			return err
		}
		if !current.Settings.AllowRunners {
			return failure(name + " doesn't let other runners drive it. Let them with: trestle runners allow")
		}
		question = "Open a pairing window for a runner on " + name + "? Every program on that runner's computer, such as its sessions' agents, can then start and prompt sessions here."
	}

	ok, err := inv.confirm(question)
	if err != nil || !ok {
		return err
	}
	presence := map[string]string{"kind": "runner"}
	if inv.env.Platform == "Linux" {
		inv.printf("Password for this computer's account: ")
		restore, err := inv.env.HideInput()
		if err != nil {
			return err
		}
		password, err := inv.readRawLine()
		restore()
		inv.printf("\n")
		if err != nil {
			return err
		}
		presence = map[string]string{"kind": "password", "password": password}
	} else {
		inv.printf("Confirm with Touch ID or your password on %s.\n", name)
	}

	var window struct {
		PairingID string    `json:"pairingId"`
		Code      string    `json:"code"`
		ExpiresAt time.Time `json:"expiresAt"`
	}
	err = c.Call(inv.ctx, "pairing/open", map[string]any{"byPerson": true, "forRunner": forRunner, "presence": presence}, &window)
	switch {
	case isCode(err, codeSignInFailed):
		return failure("The password is wrong.")
	case isCode(err, codeRateLimited):
		return failure("Too many wrong passwords. Try again later.")
	case err != nil:
		return err
	}

	command, whom := "trestle pair", "another computer"
	if forRunner {
		command, whom = "trestle pair --as-runner", "another computer's runner"
	}
	inv.printf("\nPair %s with this code, before %s:\n\n  %s %s\n\nWaiting for it. Press Control-C to close the window.\n",
		whom, window.ExpiresAt.Local().Format(time.Kitchen), command, window.Code)
	wait, cancel := context.WithDeadline(inv.ctx, window.ExpiresAt)
	defer cancel()
	for {
		n, err := c.Next(wait)
		if err != nil {
			if inv.ctx.Err() != nil {
				// The window would close by itself once it expires. Closing it now means the code
				// stops working as soon as the person gives up on it.
				closing, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				_ = c.Call(closing, "pairing/close", map[string]string{"pairingId": window.PairingID}, nil)
				cancel()
				return inv.ctx.Err()
			}
			if wait.Err() != nil {
				return failure("The pairing window expired before a device paired.")
			}
			return err
		}
		if n.Method != "pairing/completed" {
			continue
		}
		var completed struct {
			PairingID string `json:"pairingId"`
			Device    struct {
				Name     string `json:"name"`
				Platform string `json:"platform"`
			} `json:"device"`
		}
		if json.Unmarshal(n.Params, &completed) == nil && completed.PairingID == window.PairingID {
			inv.printf("Paired %s (%s).\n", completed.Device.Name, completed.Device.Platform)
			return nil
		}
	}
}

// device is a paired device, as devices/list has it (Protocol/spec.md §12).
type device struct {
	DeviceID   string    `json:"deviceId"`
	Name       string    `json:"name"`
	Kind       string    `json:"kind"`
	Platform   string    `json:"platform"`
	PairedAt   time.Time `json:"pairedAt"`
	LastSeenAt time.Time `json:"lastSeenAt"`
	Current    bool      `json:"current"`
	App        *struct {
		Version   string     `json:"version"`
		Build     string     `json:"build"`
		ExpiresAt *time.Time `json:"expiresAt"`
	} `json:"app,omitempty"`
}

// build names the build of the app the device last signed in with, and when it expires.
func (d device) build(now time.Time) string {
	if d.App == nil {
		return ""
	}
	text := "\t" + d.App.Version + " (" + d.App.Build + ")"
	switch {
	case d.App.ExpiresAt == nil:
	case d.App.ExpiresAt.Before(now):
		text += ", expired"
	default:
		text += ", expires " + d.App.ExpiresAt.Local().Format("2006-01-02")
	}
	return text
}

// runDevices lists the devices paired with the runner, or revokes one.
func runDevices(inv *invocation, args []string) error {
	fs := inv.flags(true)
	yes := fs.Bool("yes", false, "")
	pos, err := inv.parse(fs, args, 0, 2)
	if err != nil {
		return err
	}
	revoking := len(pos) == 2 && pos[0] == "revoke"
	if len(pos) != 0 && !revoking {
		return usageError("give no arguments to list the devices, or revoke and a device")
	}
	if revoking && !*yes && !inv.canAsk() {
		return usageError("without a terminal to confirm at, revoking needs --yes")
	}
	c, err := inv.connect()
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	var list struct {
		Devices []device `json:"devices"`
	}
	if err := c.Call(inv.ctx, "devices/list", nil, &list); err != nil {
		return err
	}

	if !revoking {
		if inv.json {
			return inv.printJSON(list)
		}
		if len(list.Devices) == 0 {
			inv.printf("No devices are paired with %s.\n", c.Runner().Name)
		}
		for _, d := range list.Devices {
			current := ""
			if d.Current {
				current = "\t(this device)"
			}
			inv.printf("%s\t%s\t%s, %s\tlast seen %s\t%s%s%s\n", d.DeviceID, d.Name, d.Kind, d.Platform,
				d.LastSeenAt.Local().Format("2006-01-02 15:04"), "paired "+d.PairedAt.Local().Format("2006-01-02"), d.build(time.Now()), current)
		}
		return nil
	}

	var matches []device
	for _, d := range list.Devices {
		if d.DeviceID == pos[1] || strings.EqualFold(d.Name, pos[1]) {
			matches = append(matches, d)
		}
	}
	switch len(matches) {
	case 0:
		return &client.Error{Code: codeNotFound, Message: "There's no device " + pos[1] + "."}
	case 1:
	default:
		return usageError(strconv.Itoa(len(matches)) + " devices are named " + pos[1] + ", so give its ID")
	}
	d := matches[0]
	if !*yes {
		ok, err := inv.confirm("Revoke " + d.Name + " (" + d.DeviceID + ")? It can't use " + c.Runner().Name + " again until it pairs again.")
		if err != nil || !ok {
			return err
		}
	}
	if err := c.Call(inv.ctx, "devices/revoke", map[string]string{"deviceId": d.DeviceID}, nil); err != nil {
		return err
	}
	if inv.json {
		return inv.printJSON(map[string]any{"revoked": d.DeviceID})
	}
	inv.printf("Revoked %s.\n", d.Name)
	return nil
}

// runListen shows or sets the addresses the runner serves paired devices on (Protocol/spec.md §6).
func runListen(inv *invocation, args []string) error {
	fs := inv.flags(true)
	port := fs.Int("port", 0, "")
	pos, err := inv.parse(fs, args, 0, -1)
	if err != nil {
		return err
	}
	c, err := inv.connect()
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()

	var answer struct {
		Settings struct {
			ListenAddresses []string `json:"listenAddresses"`
			ListenPort      int      `json:"listenPort"`
		} `json:"settings"`
	}
	changes := map[string]any{}
	switch {
	case len(pos) == 1 && pos[0] == "none":
		changes["listenAddresses"] = []string{}
	case len(pos) > 0:
		changes["listenAddresses"] = pos
	}
	if *port != 0 {
		changes["listenPort"] = *port
	}
	if len(changes) == 0 {
		err = c.Call(inv.ctx, "settings/get", nil, &answer)
	} else {
		err = c.Call(inv.ctx, "settings/update", map[string]any{"settings": changes}, &answer)
	}
	if err != nil {
		return err
	}
	if inv.json {
		return inv.printJSON(answer.Settings)
	}
	if len(answer.Settings.ListenAddresses) == 0 {
		inv.printf("%s listens on no network address, only for clients on its own computer.\n", c.Runner().Name)
		return nil
	}
	inv.printf("%s listens on %s, port %d.\n", c.Runner().Name, strings.Join(answer.Settings.ListenAddresses, ", "), answer.Settings.ListenPort)
	return nil
}
