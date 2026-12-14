package pairing

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
)

const fakeUser, fakePassword = "tester", "correct horse"

// TestMain runs this test binary as a fake unix_chkpwd when it's started as one, with the user's
// name and nonull. It answers as PAM's does: 0 for the right password, 7 for a wrong one, and
// anything else for input the real helper wouldn't get from pam_unix.
func TestMain(m *testing.M) {
	if len(os.Args) == 3 && os.Args[2] == "nonull" {
		os.Exit(fakeUnixChkpwd(os.Args[1]))
	}
	os.Exit(m.Run())
}

func fakeUnixChkpwd(username string) int {
	input, err := io.ReadAll(os.Stdin)
	switch {
	case err != nil, username != fakeUser, len(os.Environ()) != 0, !strings.HasSuffix(string(input), "\x00"):
		return 2
	case string(input) == fakePassword+"\x00":
		return 0
	default:
		return 7
	}
}

func check(t *testing.T, helper, username, password string) error {
	t.Helper()
	return checkPasswordWith(context.Background(), helper, username, password)
}

func TestCheckPasswordWithUnixChkpwd(t *testing.T) {
	// Arrange
	helper, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	// Act
	right := check(t, helper, fakeUser, fakePassword)
	wrong := check(t, helper, fakeUser, fakePassword+"!")
	prefix := check(t, helper, fakeUser, "correct")
	empty := check(t, helper, fakeUser, "")
	withNUL := check(t, helper, fakeUser, fakePassword+"\x00extra")
	tooLong := check(t, helper, fakeUser, strings.Repeat("a", MaxPasswordBytes+1))
	helperFailed := check(t, helper, "someone-else", fakePassword)
	missing := check(t, "/nonexistent/unix_chkpwd", fakeUser, fakePassword)

	// Assert
	if right != nil {
		t.Errorf("the right password got %v", right)
	}
	for name, err := range map[string]error{"wrong": wrong, "a prefix": prefix, "empty": empty, "with a NUL": withNUL, "too long": tooLong} {
		if !errors.Is(err, ErrWrongPassword) {
			t.Errorf("%s password got %v, want ErrWrongPassword", name, err)
		}
	}
	for name, err := range map[string]error{"a helper that failed": helperFailed, "a missing helper": missing} {
		if err == nil || errors.Is(err, ErrWrongPassword) {
			t.Errorf("%s got %v, want an error other than a wrong password", name, err)
		}
	}
}
