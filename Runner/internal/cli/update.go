package cli

import (
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"syscall"

	"github.com/tjdraper/trestle/Runner/internal/updates"
)

type updateResult struct {
	Version   string `json:"version"`
	Available string `json:"available,omitempty"`
	Installed bool   `json:"installed"`
	// Restarting is whether the runner at login restarts into the update.
	Restarting   bool `json:"restarting"`
	TurnsRunning int  `json:"turnsRunning"`
}

func runUpdate(inv *invocation, args []string) error {
	fs := inv.flags(true)
	check := fs.Bool("check", false, "")
	if _, err := inv.parse(fs, args, 0, 0); err != nil {
		return err
	}
	if inv.runner != "" {
		return usageError("trestle update updates this computer's trestle; run it on the runner's own computer")
	}
	env := inv.env
	switch {
	case env.Platform == "macOS":
		return failure("On the Mac, Trestle.app carries trestle and updates it. Choose Check for Updates in its menu.")
	case env.UpdatesFeed == "" || env.UpdatesKey == "":
		return failure("This copy of trestle was built without an update feed, so it doesn't update itself.")
	case !updates.IsReleaseVersion(env.Version):
		return failure(fmt.Sprintf("trestle %s was built from source, so it doesn't update itself.", env.Version))
	}
	dir := filepath.Dir(env.Executable)
	if !*check && syscall.Access(dir, 2) != nil { // 2 is W_OK.
		return failure(fmt.Sprintf("trestle is in %s, which this account can't change. Update it the way it was installed, such as with the package manager.", dir))
	}

	httpClient := env.HTTP
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	updater := updates.Updater{FeedURL: env.UpdatesFeed, PublicKey: env.UpdatesKey, HTTP: httpClient, Dir: dir, Arch: updates.Architecture()}
	result := updateResult{Version: env.Version}
	item, found, err := updater.Check(inv.ctx, env.Version)
	if err != nil {
		return err
	}
	if !found {
		if inv.json {
			return inv.printJSON(result)
		}
		inv.printf("trestle %s is the newest.\n", env.Version)
		return nil
	}
	result.Available = item.Version
	if *check {
		if inv.json {
			return inv.printJSON(result)
		}
		inv.printf("trestle %s is available. Run trestle update to install it.\n", item.Version)
		return nil
	}

	if !inv.json {
		inv.printf("Installing trestle %s…\n", item.Version)
	}
	if err := updater.Install(inv.ctx, item); err != nil {
		if errors.Is(err, updates.ErrSignature) {
			return failure("The download for trestle " + item.Version + " isn't signed by Trestle's update key, so it wasn't installed.")
		}
		return err
	}
	result.Installed = true
	note, err := inv.restartAfterUpdate(&result)
	if err != nil {
		return err
	}
	if inv.json {
		return inv.printJSON(result)
	}
	inv.printf("Installed trestle %s. %s\n", item.Version, note)
	return nil
}

// restartAfterUpdate asks the runner to restart into the update, when it's the one systemd starts
// from this folder. It waits for the turns under way, so no session is cut off.
func (inv *invocation) restartAfterUpdate(result *updateResult) (string, error) {
	program := ""
	if inv.env.LoginProgram != nil {
		program = inv.env.LoginProgram(inv.ctx)
	}
	switch {
	case program == "":
		return "No runner runs at login. Run trestle runner install to start one.", nil
	case program != inv.env.Executable:
		return fmt.Sprintf("The runner at login runs %s, so it was left as it is.", program), nil
	}
	c, err := inv.connectLocal()
	if errors.Is(err, errNoRunner) {
		return "The runner at login isn't running now, and starts the new version when it next does.", nil
	}
	if err != nil {
		return "", err
	}
	defer func() { _ = c.Close() }()
	var restart struct {
		TurnsRunning int `json:"turnsRunning"`
	}
	if err := c.Call(inv.ctx, "runner/restart", nil, &restart); err != nil {
		return "", fmt.Errorf("asking the runner to restart: %w", err)
	}
	result.Restarting, result.TurnsRunning = true, restart.TurnsRunning
	switch restart.TurnsRunning {
	case 0:
		return "The runner restarts into it now.", nil
	case 1:
		return "The runner restarts into it once the turn under way ends, for up to 10 minutes.", nil
	default:
		return fmt.Sprintf("The runner restarts into it once the %d turns under way end, for up to 10 minutes.", restart.TurnsRunning), nil
	}
}
