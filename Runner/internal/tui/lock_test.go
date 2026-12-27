package tui

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/tjdraper/trestle/Runner/internal/appkeys"
	"github.com/tjdraper/trestle/Runner/internal/client"
	"github.com/tjdraper/trestle/Runner/internal/pairedrunners"
	"github.com/tjdraper/trestle/Runner/internal/socket/sockettest"
)

const testPassword = "right"

// testKeys are the app's keys, in memory.
type testKeys struct {
	mu       sync.Mutex
	unlocked bool
	runners  []pairedrunners.Runner
	keys     map[string]*ecdsa.PrivateKey
	// asks is whether the system's dialog can show, and confirms whether someone answers it.
	asks, confirms bool
	proofs         int
}

func (k *testKeys) SystemAsks() bool { return k.asks }

func (k *testKeys) Unlock(_ context.Context, password string) error {
	if password != testPassword {
		return appkeys.ErrWrongPassword
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.unlocked = true
	return nil
}

func (k *testKeys) Lock() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.unlocked = false
}

func (k *testKeys) Runners(context.Context) ([]pairedrunners.Runner, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if !k.unlocked {
		return nil, appkeys.ErrLocked
	}
	return k.runners, nil
}

func (k *testKeys) Signer(r pairedrunners.Runner) crypto.Signer {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.keys[r.KeyHash]
}

func (k *testKeys) Presence(r pairedrunners.Runner, password string) crypto.Signer {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.proofs++
	switch {
	case !k.asks && password != testPassword:
		return refusingSigner{appkeys.ErrWrongPassword}
	case k.asks && !k.confirms:
		return refusingSigner{appkeys.ErrNotConfirmed}
	}
	return k.keys[r.KeyHash]
}

type refusingSigner struct{ err error }

func (s refusingSigner) Public() crypto.PublicKey { return nil }

func (s refusingSigner) Sign(io.Reader, []byte, crypto.SignerOpts) ([]byte, error) { return nil, s.err }

func (k *testKeys) Forget(_ context.Context, r pairedrunners.Runner) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.runners = slices.DeleteFunc(k.runners, func(old pairedrunners.Runner) bool { return old.KeyHash == r.KeyHash })
	return nil
}

func (k *testKeys) NewDevice(context.Context) (appkeys.NewDevice, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	return testDevice{key, k}, err
}

type testDevice struct {
	key  *ecdsa.PrivateKey
	keys *testKeys
}

func (d testDevice) Points() (key, presence []byte) {
	key, _ = d.key.PublicKey.Bytes()
	return key, key
}

func (d testDevice) Keep(_ context.Context, r pairedrunners.Runner, _ []pairedrunners.Runner) error {
	d.keys.mu.Lock()
	defer d.keys.mu.Unlock()
	d.keys.runners = append(d.keys.runners, r)
	d.keys.keys = map[string]*ecdsa.PrivateKey{r.KeyHash: d.key}
	return nil
}

func recording(name string) string { return filepath.Join("..", "sessions", "testdata", name) }

func TestNothingShowsOrConnectsBeforeThePassword(t *testing.T) {
	t.Parallel()

	// Arrange
	term := newLockedTerminal(t, sockettest.Start(t, "Ivy", recording("idle.json")), &testKeys{})

	// Act
	term.press("n", "enter")
	term.waitFor("That isn’t your account password.")
	term.press("enter")
	term.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: 2})
	term.settle()

	// Assert
	if text := term.text(); !strings.Contains(text, "Trestle is locked") || strings.Contains(text, "Ivy") {
		t.Fatalf("it shows more than the lock:\n%s", text)
	}
	if l := term.app.links[0]; l.client != nil || l.run != 0 {
		t.Error("it connected to the runner while locked")
	}
	if term.app.dashboard.panel != nil {
		t.Error("a key reached the dashboard while locked")
	}

	// Act
	term.unlock()

	// Assert
	term.waitFor("● Ivy")
}

func TestItLocksWhenNobodyUsesIt(t *testing.T) {
	t.Parallel()

	// Arrange
	term := openTerminal(t, "idle.json")
	term.startSession()
	term.typeText("half a prompt")
	c := term.app.links[0].client

	// Act
	term.app.usedAt = time.Now().Add(-lockAfter - time.Second)
	term.send(tick(time.Now()))
	term.settle()

	// Assert
	if text := term.text(); !strings.Contains(text, "Trestle is locked") || strings.Contains(text, "half a prompt") {
		t.Fatalf("it didn't lock:\n%s", text)
	}
	if v := term.app.View(); v.WindowTitle != "Trestle" {
		t.Errorf("the window's title still names the session: %q", v.WindowTitle)
	}
	if err := c.Call(t.Context(), "ping", nil, nil); err == nil {
		t.Error("the connection is still open")
	}
	if _, err := term.app.env.Keys.Runners(t.Context()); err == nil {
		t.Error("the app's keys are still unlocked")
	}

	// Act
	term.typeText(testPassword)
	term.press("enter")

	// Assert
	term.waitFor("half a prompt")
	term.press("ctrl+l")
	term.waitFor("Trestle is locked")
}

// openWindow opens a pairing window on a runner, as the person at its computer.
func openWindow(t *testing.T, socketPath string) string {
	t.Helper()
	c, err := client.Dial(t.Context(), socketPath, client.Hello{Name: "test", Version: "test", Platform: "macOS", Interactive: true})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	var window struct {
		Code string `json:"code"`
	}
	params := map[string]any{"byPerson": true, "presence": map[string]string{"kind": "runner"}}
	if err := c.Call(t.Context(), "pairing/open", params, &window); err != nil {
		t.Fatal(err)
	}
	return window.Code
}

func TestPairedRunnerHasTheAppsPermissions(t *testing.T) {
	t.Parallel()

	// Arrange
	ivy := sockettest.Start(t, "Ivy", recording("idle.json"))
	clu := sockettest.StartPairable(t, "Clu", recording("permission.json"))
	term := newLockedTerminal(t, ivy, &testKeys{})
	term.unlock()
	term.waitFor("● Ivy")

	// Act
	term.press("c")
	term.send(tea.PasteMsg{Content: openWindow(t, clu)})
	term.press("enter")
	term.waitFor("● Clu")
	term.app.dashboard.narrow(term.app.links[1], project{})
	term.startSession()
	term.typeText("Remove the build folder")
	term.press("enter")
	term.waitFor("1  Allow")
	term.press("1", "y")

	// Assert
	term.waitFor("✓ Permission for rm -rf build")

	// Act
	term.press("ctrl+l")
	term.typeText(testPassword)
	term.press("enter")

	// Assert
	term.waitFor("Manual")
	if len(term.app.links) != 2 || len(term.app.open) != 1 {
		t.Errorf("it has %d runners and %d open sessions after unlocking, want 2 and 1", len(term.app.links), len(term.app.open))
	}
}
