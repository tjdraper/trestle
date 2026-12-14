package cli

import (
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/authentication"
	"github.com/tjdraper/trestle/Runner/internal/devicekeys"
	"github.com/tjdraper/trestle/Runner/internal/pairing"
	"github.com/tjdraper/trestle/Runner/internal/remote"
	"github.com/tjdraper/trestle/Runner/internal/socket"
	"github.com/tjdraper/trestle/Runner/internal/store"
	"github.com/tjdraper/trestle/Runner/internal/tlsidentity"
)

// startNetworkRunner serves a runner that also listens for paired devices over TLS on a loopback
// port, where the person at its computer always confirms, and returns its socket's path.
func startNetworkRunner(t *testing.T) string {
	t.Helper()
	return startPairableRunner(t, "Ivy", "idle.json")
}

// startPairableRunner is startNetworkRunner for a runner with another name and recording, which
// can also pair with other runners, keeping its device keys in a temporary folder.
func startPairableRunner(t *testing.T, name, recording string, configure ...func(*socket.Server, *store.Store)) string {
	t.Helper()
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	identity, err := tlsidentity.Load(tlsidentity.FileStore{Path: filepath.Join(t.TempDir(), "identity.key")})
	if err != nil {
		t.Fatal(err)
	}
	keys := devicekeys.Files{Dir: t.TempDir()}
	return startNamedRunner(t, name, recording, append([]func(*socket.Server, *store.Store){func(server *socket.Server, db *store.Store) {
		_, err := server.Settings.Update(context.Background(), map[string]json.RawMessage{
			"listenAddresses": json.RawMessage(`["127.0.0.1"]`), "listenPort": json.RawMessage(strconv.Itoa(port)),
		})
		if err != nil {
			t.Fatal(err)
		}
		keyHash := tlsidentity.EncodeKeyHash(identity.KeyHash)
		server.Network = &socket.Network{
			Identity:  identity,
			Auth:      authentication.New(db, keyHash, authentication.NewLimiter(time.Now), time.Now),
			Windows:   pairing.NewWindows(time.Now),
			Store:     db,
			AskPerson: func(context.Context, string) error { return nil },
			CheckPassword: func(_ context.Context, password string) error {
				// Spaces count in a password, so only the line exactly as typed is right.
				if password != " right pass " {
					return pairing.ErrWrongPassword
				}
				return nil
			},
			Now: time.Now,
		}
		server.Remote = remote.New(db, keys, remote.Self{Name: name, Version: "test", Platform: "macOS"}, slog.New(slog.DiscardHandler))
	}}, configure...)...)
}

var codePattern = regexp.MustCompile(`trestle pair (?:--as-runner )?(trestle-pair-1\.\S+)`)

// openWindow runs trestle pair on the runner's computer, as a person at its terminal, and returns
// the code it prints and the command's result once a device pairs.
func openWindow(t *testing.T, ivy Env, stdin string, args ...string) (string, <-chan result) {
	t.Helper()
	out := &lockedBuffer{}
	done := make(chan result, 1)
	go func() { done <- runWith(out, ivy, stdin, append([]string{"pair"}, args...)...) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if m := codePattern.FindStringSubmatch(out.String()); m != nil {
			return m[1], done
		}
		if time.Now().After(deadline) {
			t.Fatalf("trestle pair never printed a code: %q", out.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestCLIPairsUsesARunnerAndIsRefusedOnceRevoked(t *testing.T) {
	// Arrange
	path := startNetworkRunner(t)
	ivy := Env{Terminal: true, SocketPath: path, Version: "test", Platform: "macOS"}
	laptopDir := t.TempDir()
	laptop := Env{
		SocketPath: filepath.Join(laptopDir, "runner.sock"), Version: "test", Platform: "Linux",
		DataDir: laptopDir, DeviceKeys: devicekeys.Files{Dir: filepath.Join(laptopDir, "devices")}, DeviceName: "Laptop",
	}
	run := func(env Env, stdin string, args ...string) result {
		return runWith(&lockedBuffer{}, env, stdin, args...)
	}

	// Act
	noTerminal := run(Env{SocketPath: path, Version: "test", Platform: "macOS"}, "y\n", "pair")
	code, window := openWindow(t, ivy, "y\n")
	otherKey, err := pairing.ParseCode(code)
	if err != nil {
		t.Fatal(err)
	}
	otherKey.KeyHash = tlsidentity.EncodeKeyHash([32]byte{1})
	wrongKey := run(laptop, "", "pair", otherKey.String())
	paired := run(laptop, "", "pair", code)
	opened := <-window
	reused := run(laptop, "", "pair", code)
	runners := run(laptop, "", "runners", "--json")
	status := run(laptop, "", "--runner", "ivy", "status")
	devices := run(laptop, "", "--runner=Ivy", "devices")
	remoteWindow := run(laptop, "", "--runner", "ivy", "pair")
	unknown := run(laptop, "", "--runner", "clu", "status")
	revoked := run(ivy, "", "devices", "revoke", "Laptop", "--yes")
	afterRevoking := run(laptop, "", "--runner", "ivy", "status")

	// Assert
	if noTerminal.code != exitNeedsPerson {
		t.Errorf("opening a window without a terminal exited %d, want %d", noTerminal.code, exitNeedsPerson)
	}
	// The runner's key didn't match, so the code's token was never sent and still pairs below.
	if wrongKey.code != exitFailed || !strings.Contains(wrongKey.stderr, "different key") {
		t.Errorf("a code whose key the runner doesn't have exited %d: %q", wrongKey.code, wrongKey.stderr)
	}
	if paired.code != 0 || !strings.Contains(paired.stdout, "Paired with Ivy") {
		t.Fatalf("pairing exited %d: %q %q", paired.code, paired.stdout, paired.stderr)
	}
	if opened.code != 0 || !strings.Contains(opened.stdout, "Paired Laptop (Linux)") {
		t.Errorf("the window exited %d and printed %q", opened.code, opened.stdout)
	}
	if reused.code != exitFailed || !strings.Contains(reused.stderr, "refused the code") {
		t.Errorf("pairing again with a used code exited %d: %q", reused.code, reused.stderr)
	}
	var list struct {
		Runners []pairedRunner `json:"runners"`
	}
	if json.Unmarshal([]byte(runners.stdout), &list) != nil || len(list.Runners) != 1 || list.Runners[0].Name != "Ivy" || list.Runners[0].DeviceID == "" {
		t.Errorf("runners printed %q, want Ivy with its device ID", runners.stdout)
	}
	for _, file := range []string{filepath.Join(laptopDir, "runners.json"), filepath.Join(laptopDir, "devices", list.Runners[0].keyName()+".key")} {
		if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v, want a file only its user can read", file, err)
		}
	}
	if status.code != 0 || !strings.Contains(status.stdout, "Ivy: runner test on macOS") {
		t.Errorf("status on the paired runner exited %d: %q %q", status.code, status.stdout, status.stderr)
	}
	if devices.code != 0 || !strings.Contains(devices.stdout, "Laptop\tcli, Linux") || !strings.Contains(devices.stdout, "(this device)") {
		t.Errorf("devices on the paired runner exited %d: %q", devices.code, devices.stdout)
	}
	if remoteWindow.code != exitFailed || !strings.Contains(remoteWindow.stderr, "only on this computer's runner") {
		t.Errorf("opening a window on a paired runner exited %d: %q", remoteWindow.code, remoteWindow.stderr)
	}
	if unknown.code != exitFailed || !strings.Contains(unknown.stderr, "hasn't paired with clu") {
		t.Errorf("an unknown runner exited %d: %q", unknown.code, unknown.stderr)
	}
	if revoked.code != 0 {
		t.Errorf("revoking exited %d: %q", revoked.code, revoked.stderr)
	}
	if afterRevoking.code != exitFailed || !strings.Contains(afterRevoking.stderr, "refused this computer") {
		t.Errorf("a revoked device exited %d: %q, want it refused", afterRevoking.code, afterRevoking.stderr)
	}
}

func TestPairingWindowOnLinuxSendsTheAccountPassword(t *testing.T) {
	// Arrange
	path := startNetworkRunner(t)
	hidden, restored := 0, 0
	linux := Env{
		Terminal: true, SocketPath: path, Version: "test", Platform: "Linux",
		HideInput: func() (func(), error) {
			hidden++
			return func() { restored++ }, nil
		},
	}

	// Act
	declined := runWith(&lockedBuffer{}, linux, "n\n", "pair")
	hiddenWhenDeclined := hidden
	wrong := runWith(&lockedBuffer{}, linux, "y\nnot it\n", "pair")
	code, _ := openWindow(t, linux, "y\n right pass \n")

	// Assert
	if declined.code != 0 || hiddenWhenDeclined != 0 {
		t.Errorf("declining exited %d after asking for the password %d times, want 0 and never", declined.code, hiddenWhenDeclined)
	}
	if wrong.code != exitFailed || !strings.Contains(wrong.stderr, "The password is wrong") {
		t.Errorf("a wrong password exited %d: %q", wrong.code, wrong.stderr)
	}
	if strings.Contains(wrong.stdout+wrong.stderr, "not it") {
		t.Error("the password was printed")
	}
	if code == "" || hidden != 2 || restored != 2 {
		t.Errorf("the right password opened no window, or input was hidden %d times and restored %d, want 2 and 2", hidden, restored)
	}
}
