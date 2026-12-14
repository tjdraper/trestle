package pairing

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/user"
)

// AskPerson refuses on Linux, where the runner runs as a service with nobody to ask. The client
// asks for the account password instead, and CheckPassword checks it (Protocol/spec.md §5).
func AskPerson(_ context.Context, _ string) error {
	return errors.Join(ErrNobodyConfirmed, errors.New("pairing: on Linux, the person at the computer gives the account password instead"))
}

// unixChkpwdPaths are where distributions install PAM's unix_chkpwd: /usr/sbin on Ubuntu, Debian,
// and Fedora, and /usr/bin on Arch.
var unixChkpwdPaths = []string{"/usr/sbin/unix_chkpwd", "/usr/bin/unix_chkpwd", "/sbin/unix_chkpwd"}

// CheckPassword checks the account password of the user the runner runs as, with PAM's
// unix_chkpwd, which keeps the binary static and needs no polkit policy or agent (§17 of the plan).
func CheckPassword(ctx context.Context, password string) error {
	me, err := user.Current()
	if err != nil {
		return fmt.Errorf("pairing: finding the runner's user: %w", err)
	}
	for _, helper := range unixChkpwdPaths {
		if _, err := os.Stat(helper); err == nil {
			return checkPasswordWith(ctx, helper, me.Username, password)
		}
	}
	return errors.New("pairing: PAM's unix_chkpwd isn't installed")
}
