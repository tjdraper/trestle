package pairing

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// ErrWrongPassword is returned for a password the account doesn't have.
var ErrWrongPassword = errors.New("pairing: the password is wrong")

// MaxPasswordBytes is the longest password PAM takes (PAM_MAX_RESP_SIZE).
const MaxPasswordBytes = 512

// pamAuthErr is PAM_AUTH_ERR, which unix_chkpwd exits with for a wrong password.
const pamAuthErr = 7

// checkPasswordWith checks username's password with PAM's unix_chkpwd at helper. The helper is
// setuid or setgid so it can read the shadow file, checks only the password of the user running it,
// and refuses to read from a terminal. It takes the password on standard input ending with a NUL
// byte, as pam_unix sends it (pam_unix's support.c).
func checkPasswordWith(ctx context.Context, helper, username, password string) error {
	if password == "" || len(password) > MaxPasswordBytes || strings.ContainsRune(password, 0) {
		return ErrWrongPassword
	}
	cmd := exec.CommandContext(ctx, helper, username, "nonull") //nolint:gosec // G204: helper is one of unix_chkpwd's fixed paths, or a test's fake.
	cmd.Stdin = strings.NewReader(password + "\x00")
	cmd.Env = []string{}
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &exit) && exit.ExitCode() == pamAuthErr:
		return ErrWrongPassword
	default:
		return fmt.Errorf("pairing: checking the password with %s: %w", helper, err)
	}
}
