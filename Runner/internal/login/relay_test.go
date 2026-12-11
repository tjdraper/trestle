package login

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// fakeLogin is shaped like `claude auth login`'s output: a hyperlink whose text is the link, then
// a prompt left on an unfinished line. It succeeds when given the code "good".
const fakeLogin = `#!/bin/sh
printf 'Opening browser to sign in\342\200\246\r\n'
printf "If the browser didn't open, visit:\r\n"
printf '\033]8;;https://example.com/oauth?code=true&state=s1\007https://example.com/oauth?code=true&state=s1\033]8;;\007\r\n'
printf 'Paste code here if prompted > '
read code
[ "$code" = good ] && printf 'Login successful.\r\n' && exit 0
printf 'Invalid code.\r\n'
exit 1
`

func startFake(t *testing.T) *Relay {
	t.Helper()
	path := filepath.Join(t.TempDir(), "login")
	if err := os.WriteFile(path, []byte(fakeLogin), 0o700); err != nil { //nolint:gosec // G306: a script the test runs.
		t.Fatal(err)
	}
	r, err := Start(t.Context(), Spec{Path: path, Env: []string{"PATH=/usr/bin:/bin"}})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// run runs r, answering its first prompt that expects input with answer, and returns the prompts
// and how it ended.
func run(t *testing.T, r *Relay, answer func(*Relay)) ([]Prompt, Outcome) {
	t.Helper()
	var prompts []Prompt
	done := make(chan Outcome, 1)
	answered := false
	go func() {
		done <- r.Run(func(p Prompt) {
			prompts = append(prompts, p)
			if p.ExpectsInput && !answered {
				answered = true
				go answer(r)
			}
		})
	}()
	select {
	case o := <-done:
		return prompts, o
	case <-time.After(10 * time.Second):
		r.Cancel()
		t.Fatal("the login didn't finish")
		return nil, 0
	}
}

func TestRelaysTheLinkAndCodePromptAndPassesTheCodeBack(t *testing.T) {
	// Arrange
	r := startFake(t)

	// Act
	prompts, outcome := run(t, r, func(r *Relay) { _ = r.Input("good") })

	// Assert
	want := []Prompt{
		{Text: "Opening browser to sign in…\nIf the browser didn't open, visit:\nhttps://example.com/oauth?code=true&state=s1", URL: "https://example.com/oauth?code=true&state=s1"},
		{Text: "Paste code here if prompted >", ExpectsInput: true},
		{Text: "Login successful."},
	}
	if !slices.Equal(prompts, want) {
		t.Errorf("prompts\n%+v\nwant\n%+v", prompts, want)
	}
	if outcome != Succeeded {
		t.Errorf("outcome %v, want succeeded", outcome)
	}
}

func TestWrongCodeFails(t *testing.T) {
	// Arrange
	r := startFake(t)

	// Act
	_, outcome := run(t, r, func(r *Relay) { _ = r.Input("bad") })

	// Assert
	if outcome != Failed {
		t.Errorf("outcome %v, want failed", outcome)
	}
}

func TestCancelStopsTheCommand(t *testing.T) {
	// Arrange
	r := startFake(t)

	// Act
	_, outcome := run(t, r, (*Relay).Cancel)

	// Assert
	if outcome != Cancelled {
		t.Errorf("outcome %v, want cancelled", outcome)
	}
}

func TestRefusesInputATerminalWouldTreatAsKeys(t *testing.T) {
	// Arrange
	r := startFake(t)
	t.Cleanup(func() { _, _ = run(t, r, (*Relay).Cancel) })
	long := make([]byte, maxInput+1)
	for i := range long {
		long[i] = 'a'
	}

	for _, input := range []string{"code\ny", "code\r", "\x03", "\x1b[A", "a\u0085b", string(long), "\xff"} {
		// Act
		err := r.Input(input)

		// Assert
		if !errors.Is(err, ErrBadInput) {
			t.Errorf("Input(%q) returned %v, want ErrBadInput", input, err)
		}
	}
}
