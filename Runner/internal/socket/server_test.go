package socket

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/protocol"
	"github.com/tjdraper/trestle/Runner/internal/settings"
	"github.com/tjdraper/trestle/Runner/internal/store"
)

var testRunner = Runner{Name: "Ivy", Version: "0.1.0", OS: "macOS", Arch: "arm64"}

// start serves a new server on a socket in a temporary folder and returns the socket's path and
// a function that stops the server and returns Serve's error.
func start(t *testing.T, configure func(*Server)) (string, func() error) {
	t.Helper()
	// t.TempDir's path can pass the 104-byte limit on a Unix socket's path on the Mac.
	dir, err := os.MkdirTemp("/tmp", "trestle-socket-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "runner.sock")

	s := NewServer(testRunner, slog.New(slog.DiscardHandler))
	if configure != nil {
		configure(s)
	}
	l, err := Listen(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx, l) }()

	stopped := false
	stop := func() error {
		if stopped {
			return nil
		}
		stopped = true
		cancel()
		select {
		case err := <-done:
			return err
		case <-time.After(5 * time.Second):
			return errors.New("Serve didn't return")
		}
	}
	t.Cleanup(func() { _ = stop() })
	return path, stop
}

func dial(t *testing.T, path string) net.Conn {
	t.Helper()
	c, err := (&net.Dialer{}).DialContext(t.Context(), "unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	return c
}

func send(t *testing.T, c net.Conn, message string) {
	t.Helper()
	if err := protocol.WriteMessage(c, []byte(message)); err != nil {
		t.Fatal(err)
	}
}

func receive(t *testing.T, c net.Conn) map[string]any {
	t.Helper()
	body, err := protocol.ReadMessage(c, protocol.MaxMessageSize)
	if err != nil {
		t.Fatalf("reading a message: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// assertClosedWithoutAnswer checks that the runner closed c without sending anything. Linux resets
// a connection closed with data it never read, where the Mac ends it plainly.
func assertClosedWithoutAnswer(t *testing.T, c net.Conn) {
	t.Helper()
	n, err := c.Read(make([]byte, 1))
	closed := errors.Is(err, io.EOF) || errors.Is(err, syscall.ECONNRESET)
	if n != 0 || !closed {
		t.Errorf("read %d bytes and %v, want the connection closed with nothing sent", n, err)
	}
}

const hello = `{"jsonrpc":"2.0","id":1,"method":"hello","params":{"protocolVersion":1,"features":[],"client":{"name":"test","version":"0","platform":"macOS"},"interactive":false}}`

func TestStatusAfterHello(t *testing.T) {
	// Arrange
	path, _ := start(t, nil)
	c := dial(t, path)

	// Act
	send(t, c, `{"jsonrpc":"2.0","id":"h","method":"hello","params":{"protocolVersion":2,"features":["later"],"interactive":true}}`)
	helloAnswer := receive(t, c)
	send(t, c, `{"jsonrpc":"2.0","id":2,"method":"runner/status","params":{}}`)
	statusAnswer := receive(t, c)

	// Assert
	wantHello := map[string]any{"jsonrpc": "2.0", "id": "h", "result": map[string]any{
		"protocolVersion": 1.0, "features": []any{"pieces"}, "signedIn": true,
		"runner": map[string]any{"name": "Ivy", "version": "0.1.0"},
	}}
	wantStatus := map[string]any{"jsonrpc": "2.0", "id": 2.0, "result": map[string]any{
		"runner": map[string]any{"name": "Ivy", "version": "0.1.0", "os": "macOS", "arch": "arm64"},
	}}
	assertJSON(t, "hello", helloAnswer, wantHello)
	assertJSON(t, "runner/status", statusAnswer, wantStatus)
}

func TestStatusNamesTheBuildAndTheAppCarryingTheRunner(t *testing.T) {
	// Arrange
	path, _ := start(t, func(s *Server) {
		s.runner.Build = "2026.1"
		s.runner.App = "/Applications/Trestle.app"
	})
	c := dial(t, path)
	send(t, c, hello)
	receive(t, c)

	// Act
	send(t, c, `{"jsonrpc":"2.0","id":2,"method":"runner/status","params":{}}`)
	answer := receive(t, c)

	// Assert
	assertJSON(t, "runner/status", answer, map[string]any{"jsonrpc": "2.0", "id": 2.0, "result": map[string]any{
		"runner": map[string]any{
			"name": "Ivy", "version": "0.1.0", "build": "2026.1", "os": "macOS", "arch": "arm64", "app": "/Applications/Trestle.app",
		},
	}})
}

func TestRestartAnswersWithTheTurnsUnderWay(t *testing.T) {
	// Arrange
	restarted := 0
	path, _ := start(t, func(s *Server) {
		s.Restart = func() int {
			restarted++
			return 2
		}
	})
	c := dial(t, path)
	send(t, c, hello)
	receive(t, c)

	// Act
	send(t, c, `{"jsonrpc":"2.0","id":2,"method":"runner/restart","params":{}}`)
	answer := receive(t, c)

	// Assert
	assertJSON(t, "runner/restart", answer, map[string]any{"jsonrpc": "2.0", "id": 2.0, "result": map[string]any{"turnsRunning": 2.0}})
	if restarted != 1 {
		t.Errorf("restarted %d times, want once", restarted)
	}
}

func TestHarnessUpdateIsRefusedWithoutAPerson(t *testing.T) {
	for name, tc := range map[string]struct{ interactive, byPerson bool }{
		"not interactive":         {false, true},
		"not said to be a person": {true, false},
	} {
		t.Run(name, func(t *testing.T) {
			// Arrange
			path, _ := start(t, nil)
			c := dial(t, path)
			send(t, c, fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"protocolVersion":1,"interactive":%t}}`, tc.interactive))
			receive(t, c)

			// Act
			send(t, c, fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":"line/harness/update","params":{"lineId":"claude","byPerson":%t}}`, tc.byPerson))
			answer := receive(t, c)

			// Assert
			if code := errorCode(answer); code != codeNeedsPerson {
				t.Errorf("answered %v, want needsPerson", answer)
			}
		})
	}
}

func TestUnknownMethodAndNotification(t *testing.T) {
	// Arrange
	path, _ := start(t, nil)
	c := dial(t, path)
	send(t, c, hello)
	receive(t, c)

	// Act
	send(t, c, `{"jsonrpc":"2.0","method":"some/notification","params":{}}`)
	send(t, c, `{"jsonrpc":"2.0","id":3,"method":"sessions/list","params":{}}`)
	answer := receive(t, c)

	// Assert
	want := map[string]any{"jsonrpc": "2.0", "id": 3.0, "error": map[string]any{
		"code": -32601.0, "message": "The runner doesn't know this method.",
	}}
	assertJSON(t, "sessions/list", answer, want)
}

func TestRefusesOlderProtocolAndCloses(t *testing.T) {
	// Arrange
	path, _ := start(t, nil)
	c := dial(t, path)

	// Act
	send(t, c, `{"jsonrpc":"2.0","id":1,"method":"hello","params":{"protocolVersion":0}}`)
	answer := receive(t, c)

	// Assert
	errorObject, _ := answer["error"].(map[string]any)
	if errorObject["code"] != 1000.0 {
		t.Errorf("hello answered %v, want unsupportedVersion", answer)
	}
	if data, _ := errorObject["data"].(map[string]any); !jsonEqual(data["supported"], []any{1.0, 1.0}) {
		t.Errorf("data.supported is %v, want [1, 1]", errorObject["data"])
	}
	assertClosedWithoutAnswer(t, c)
}

func TestClosesWithoutAnsweringMalformedConnections(t *testing.T) {
	tests := []struct {
		name       string
		afterHello bool
		frame      []byte
	}{
		{"first message isn't hello", false, frame(`{"jsonrpc":"2.0","id":1,"method":"runner/status","params":{}}`)},
		{"body is null", true, frame(`null`)},
		{"body is an array", true, frame(`[{"jsonrpc":"2.0","id":2,"method":"runner/status","params":{}}]`)},
		{"body isn't JSON", true, frame(`hello`)},
		{"length is zero", true, []byte{0, 0, 0, 0}},
		// Only the length is sent: the runner has to close without waiting for the body.
		{"length is over the limit", true, binary.BigEndian.AppendUint32(nil, protocol.MaxMessageSize+1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			path, _ := start(t, nil)
			c := dial(t, path)
			if tt.afterHello {
				send(t, c, hello)
				receive(t, c)
			}

			// Act
			if _, err := c.Write(tt.frame); err != nil {
				t.Fatal(err)
			}

			// Assert
			assertClosedWithoutAnswer(t, c)
		})
	}
}

func TestRefusesConnectionFromAnotherUser(t *testing.T) {
	// Arrange
	// Tests can't connect as another user, so the server is told it runs as one.
	path, _ := start(t, func(s *Server) { s.uid = os.Getuid() + 1 })
	c := dial(t, path)

	// Act
	// The runner closes the connection without reading from it, so it can be gone before the
	// hello is written. Only the close is what's checked.
	err := protocol.WriteMessage(c, []byte(hello))

	// Assert
	if err != nil && !errors.Is(err, syscall.EPIPE) && !errors.Is(err, syscall.ECONNRESET) {
		t.Fatal(err)
	}
	assertClosedWithoutAnswer(t, c)
}

func TestStoppingTellsClientsAndReturns(t *testing.T) {
	// Arrange
	path, stop := start(t, nil)
	c := dial(t, path)
	send(t, c, hello)
	receive(t, c)

	// Act
	err := stop()

	// Assert
	if err != nil {
		t.Fatalf("Serve returned %v", err)
	}
	want := map[string]any{"jsonrpc": "2.0", "method": "connection/closing", "params": map[string]any{"reason": "runnerStopping"}}
	assertJSON(t, "closing", receive(t, c), want)
	assertClosedWithoutAnswer(t, c)
}

func TestSocketIsPrivateToItsUser(t *testing.T) {
	// Arrange
	path, _ := start(t, nil)

	// Act
	info, err := os.Stat(path)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("socket mode %o, want 600", mode)
	}
}

func frame(body string) []byte {
	return append(binary.BigEndian.AppendUint32(nil, uint32(len(body))), body...) //nolint:gosec // G115: test bodies are tiny.
}

func jsonEqual(a, b any) bool {
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return string(ja) == string(jb)
}

func assertJSON(t *testing.T, name string, got, want map[string]any) {
	t.Helper()
	if !jsonEqual(got, want) {
		gj, _ := json.Marshal(got)
		wj, _ := json.Marshal(want)
		t.Errorf("%s answered %s, want %s", name, gj, wj)
	}
}

func TestSettingsUpdateIsCheckedStoredAndBroadcast(t *testing.T) {
	// Arrange
	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "trestle.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	keeper, err := settings.Load(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	path, _ := start(t, func(s *Server) { s.Settings = keeper })
	mac, phone := dial(t, path), dial(t, path)
	for _, c := range []net.Conn{mac, phone} {
		send(t, c, hello)
		receive(t, c)
	}

	// Act
	send(t, mac, `{"jsonrpc":"2.0","id":2,"method":"settings/update","params":{"settings":{"closeIdleSessionsAfter":5}}}`)
	tooShort := receive(t, mac)
	send(t, mac, `{"jsonrpc":"2.0","id":3,"method":"settings/update","params":{"settings":{"closeIdleSessionsAfter":1800}}}`)
	updated := receive(t, mac)
	changed := receive(t, phone)
	reloaded, err := settings.Load(context.Background(), db)

	// Assert
	if errorCode(tooShort) != -32602 {
		t.Errorf("a value out of range got %v, want invalid params", tooShort)
	}
	if updated["error"] != nil {
		t.Fatalf("the update was refused: %v", updated)
	}
	if changed["method"] != "settings/changed" {
		t.Errorf("the other connection got %v, want settings/changed", changed)
	}
	if err != nil || reloaded.Get().CloseIdleSessionsAfter != 1800 {
		t.Errorf("the stored setting is %v (%v), want 1800", reloaded.Get(), err)
	}
}
