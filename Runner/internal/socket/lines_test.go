package socket

import (
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/acp/acptest"
	"github.com/tjdraper/trestle/Runner/internal/lines"
)

func TestMain(m *testing.M) {
	acptest.Main()
	os.Exit(m.Run())
}

// fakeLogin prints a link, then waits for a code, as `claude auth login` does.
const fakeLogin = `#!/bin/sh
printf 'Visit https://example.com/oauth?state=s1\r\n'
printf 'Paste code here if prompted > '
read code
[ "$code" = good ] && exit 0
exit 1
`

// startWithLines serves a server whose one line plays the recording from the lines package's
// testdata, with a fake harness and login command.
func startWithLines(t *testing.T, configure ...func(*Server)) string {
	t.Helper()
	agent := acptest.New(t, filepath.Join("..", "lines", "testdata", "starts-logged-in.json"))
	bin := t.TempDir()
	harness := "#!/bin/sh\necho '2.1.330 (Claude Code)'\n"
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(harness), 0o700); err != nil { //nolint:gosec // G306: a script the test runs.
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "login"), []byte(fakeLogin), 0o700); err != nil { //nolint:gosec // G306: a script the test runs.
		t.Fatal(err)
	}
	lineDir := t.TempDir()
	manifest, _ := json.Marshal(map[string]any{
		"id":        "claude",
		"name":      "Claude",
		"agent":     map[string]any{"command": agent.Command, "env": agent.Env},
		"harness":   map[string]any{"command": "claude", "versionArgs": []string{"--version"}, "minimum": "2.1.328"},
		"login":     map[string]any{"command": filepath.Join(bin, "login")},
		"oversight": map[string]any{"modes": []string{"plan", "default"}},
	})
	if err := os.WriteFile(filepath.Join(lineDir, "manifest.json"), manifest, 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := lines.ReadManifest(lineDir)
	if err != nil {
		t.Fatal(err)
	}
	registry := lines.NewRegistry(context.Background(), []lines.Manifest{m}, lines.Options{
		Version:      "test",
		Log:          slog.New(slog.DiscardHandler),
		Environment:  func(context.Context) ([]string, error) { return []string{"PATH=" + bin + ":/usr/bin:/bin"}, nil },
		RestartDelay: 10 * time.Millisecond,
	})
	t.Cleanup(registry.Close)
	path, _ := start(t, func(s *Server) {
		s.Lines = registry
		for _, c := range configure {
			c(s)
		}
	})
	return path
}

// receiveUntil reads messages until one matches, and returns it.
func receiveUntil(t *testing.T, c net.Conn, match func(map[string]any) bool) map[string]any {
	t.Helper()
	for {
		m := receive(t, c)
		if match(m) {
			return m
		}
	}
}

func isMethod(method string) func(map[string]any) bool {
	return func(m map[string]any) bool { return m["method"] == method }
}

func isAnswerTo(id float64) func(map[string]any) bool {
	return func(m map[string]any) bool { return m["id"] == id && m["method"] == nil }
}

func errorCode(m map[string]any) float64 {
	e, _ := m["error"].(map[string]any)
	code, _ := e["code"].(float64)
	return code
}

func TestListingStartsTheLineAndReportsItsLogin(t *testing.T) {
	// Arrange
	path := startWithLines(t)
	c := dial(t, path)
	send(t, c, hello)
	receive(t, c)

	// Act
	send(t, c, `{"jsonrpc":"2.0","id":2,"method":"lines/list","params":{}}`)
	listed := receive(t, c)
	changed := receiveUntil(t, c, func(m map[string]any) bool {
		line, _ := m["params"].(map[string]any)["line"].(map[string]any)
		login, _ := line["login"].(map[string]any)
		return m["method"] == "line/changed" && login["state"] == "authenticated" && line["state"] == "running"
	})

	// Assert
	list, _ := listed["result"].(map[string]any)["lines"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["lineId"] != "claude" {
		t.Errorf("lines/list answered %v, want the claude line", listed)
	}
	line := changed["params"].(map[string]any)["line"].(map[string]any)
	if caps, _ := line["capabilities"].(map[string]any); caps["read"] != true {
		t.Errorf("line/changed has capabilities %v, want read", line["capabilities"])
	}
}

func TestLoginRelaysToItsConnectionAndRefusesOthers(t *testing.T) {
	// Arrange
	path := startWithLines(t)
	phone, other := dial(t, path), dial(t, path)
	for _, c := range []net.Conn{phone, other} {
		send(t, c, hello)
		receive(t, c)
	}
	send(t, phone, `{"jsonrpc":"2.0","id":2,"method":"line/login/start","params":{"lineId":"claude"}}`)
	started := receiveUntil(t, phone, isAnswerTo(2))
	loginID, _ := started["result"].(map[string]any)["loginId"].(string)
	if loginID == "" {
		t.Fatalf("line/login/start answered %v", started)
	}
	receiveUntil(t, phone, func(m map[string]any) bool {
		p, _ := m["params"].(map[string]any)
		return m["method"] == "line/login/prompt" && p["expectsInput"] == true
	})

	// Act
	send(t, other, `{"jsonrpc":"2.0","id":3,"method":"line/login/input","params":{"loginId":"`+loginID+`","text":"good"}}`)
	fromOther := receiveUntil(t, other, isAnswerTo(3))
	send(t, phone, `{"jsonrpc":"2.0","id":4,"method":"line/login/input","params":{"loginId":"`+loginID+`","text":"good\ny"}}`)
	withNewline := receiveUntil(t, phone, isAnswerTo(4))
	send(t, phone, `{"jsonrpc":"2.0","id":5,"method":"line/login/input","params":{"loginId":"`+loginID+`","text":"good"}}`)
	accepted := receiveUntil(t, phone, isAnswerTo(5))
	finished := receiveUntil(t, phone, isMethod("line/login/finished"))

	// Assert
	if errorCode(fromOther) != codeNotFound {
		t.Errorf("another connection's input got %v, want notFound", fromOther)
	}
	if errorCode(withNewline) != -32602 {
		t.Errorf("input with a newline got %v, want invalid params", withNewline)
	}
	if accepted["error"] != nil {
		t.Errorf("the code was refused: %v", accepted)
	}
	if outcome := finished["params"].(map[string]any)["outcome"]; outcome != "succeeded" {
		t.Errorf("login finished %v, want succeeded", outcome)
	}
}

func TestLoginOfUnknownLineIsNotFound(t *testing.T) {
	// Arrange
	path := startWithLines(t)
	c := dial(t, path)
	send(t, c, hello)
	receive(t, c)

	// Act
	send(t, c, `{"jsonrpc":"2.0","id":2,"method":"line/login/start","params":{"lineId":"codex"}}`)
	answer := receiveUntil(t, c, isAnswerTo(2))

	// Assert
	if errorCode(answer) != codeNotFound {
		t.Errorf("got %v, want notFound", answer)
	}
}
