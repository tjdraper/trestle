// Package acptest is a fake ACP agent for tests, which plays back exchanges recorded from a real
// line, so no test starts a real harness or uses a real login.
//
// The fake agent is the test binary itself, run again with an environment variable naming the
// recording. A test package's TestMain calls Main first, which becomes the agent in that case.
package acptest

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"
)

const (
	envRecording = "TRESTLE_FAKE_AGENT_RECORDING"
	envRunCount  = "TRESTLE_FAKE_AGENT_RUN_COUNT"
	envRelease   = "TRESTLE_FAKE_AGENT_RELEASE"
)

// holdLimit is how long the agent holds before it gives up on a test that never releases it.
const holdLimit = 30 * time.Second

// Recording is an exchange with a line, as JSON. Each start of the agent plays the next of Runs,
// and the last one again once they run out, so a recording can crash once and then run.
type Recording struct {
	Description string   `json:"description"`
	Runs        [][]Step `json:"runs"`
}

// Step is one message of a run, the agent holding until the test calls Release, or the agent
// exiting. A hold stands for time that passed in the real exchange, where the runner could
// otherwise see what came after it too soon. A step from the client is checked against
// the request the runner sends, by its method, and by its params' _meta when the step has one. A response from the agent carries the ID of the
// recorded request it answers, which the fake agent replaces with the runner's own.
type Step struct {
	From    string          `json:"from"`
	Message json.RawMessage `json:"message,omitempty"`
	Exit    *int            `json:"exit,omitempty"`
	Hold    bool            `json:"hold,omitempty"`
}

// Agent is how to start the fake agent.
type Agent struct {
	Command string
	Env     map[string]string
}

// New returns how to start the fake agent playing the recording at path.
func New(t *testing.T, path string) Agent {
	t.Helper()
	path, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return Agent{Command: exe, Env: map[string]string{
		envRecording: path,
		envRunCount:  filepath.Join(t.TempDir(), "runs"),
		envRelease:   filepath.Join(t.TempDir(), "release"),
	}}
}

// Release lets the agent go on past every hold in its recording.
func (a Agent) Release(t *testing.T) {
	t.Helper()
	if err := os.WriteFile(a.Env[envRelease], nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

// Main runs the fake agent and exits when the process was started as one, and returns otherwise.
func Main() {
	path := os.Getenv(envRecording)
	if path == "" {
		return
	}
	if err := play(path, os.Getenv(envRunCount)); err != nil {
		fmt.Fprintln(os.Stderr, "fake agent:", err)
		os.Exit(3)
	}
	os.Exit(0)
}

func play(path, countPath string) error {
	data, err := os.ReadFile(path) //nolint:gosec // G304: a recording a test names.
	if err != nil {
		return err
	}
	var rec Recording
	if err := json.Unmarshal(data, &rec); err != nil {
		return fmt.Errorf("reading %s: %w", path, err)
	}
	run, err := nextRun(countPath)
	if err != nil {
		return err
	}
	steps := rec.Runs[min(run, len(rec.Runs)-1)]

	in := bufio.NewScanner(os.Stdin)
	in.Buffer(nil, 16<<20)
	ids := map[string]json.RawMessage{}
	for i, step := range steps {
		switch {
		case step.Exit != nil:
			os.Exit(*step.Exit)
		case step.Hold:
			if err := hold(os.Getenv(envRelease)); err != nil {
				return fmt.Errorf("step %d: %w", i, err)
			}
		case step.From == "client":
			var want, got struct {
				ID     json.RawMessage `json:"id"`
				Method string          `json:"method"`
				Params struct {
					Meta any `json:"_meta"`
				} `json:"params"`
			}
			if err := json.Unmarshal(step.Message, &want); err != nil {
				return fmt.Errorf("step %d: %w", i, err)
			}
			for {
				if !in.Scan() {
					return fmt.Errorf("step %d: the client stopped before sending %s", i, want.Method)
				}
				if err := json.Unmarshal(in.Bytes(), &got); err != nil {
					return fmt.Errorf("step %d: %w", i, err)
				}
				// The runner lists the harness's sessions whenever a client asks for them and the line
				// happens to be up, which can come between any two steps.
				if got.Method != "session/list" || want.Method == "session/list" {
					break
				}
				refuse(got.ID, got.Method)
			}
			if got.Method != want.Method {
				return fmt.Errorf("step %d: the client sent %s, want %s", i, got.Method, want.Method)
			}
			if want.Params.Meta != nil && !reflect.DeepEqual(got.Params.Meta, want.Params.Meta) {
				return fmt.Errorf("step %d: the client sent %s with _meta %v, want %v", i, got.Method, got.Params.Meta, want.Params.Meta)
			}
			ids[string(want.ID)] = got.ID
		default:
			if err := send(step.Message, ids); err != nil {
				return fmt.Errorf("step %d: %w", i, err)
			}
		}
	}

	// Past the recording, anything the runner asks is answered with an error, so a test sees a
	// request it didn't expect instead of waiting on it.
	for in.Scan() {
		var m struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		if json.Unmarshal(in.Bytes(), &m) == nil && len(m.ID) > 0 && m.Method != "" {
			refuse(m.ID, m.Method)
		}
	}
	return nil
}

func refuse(id json.RawMessage, method string) {
	out, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{
		"code": -32601, "message": "not in the recording: " + method,
	}})
	_, _ = os.Stdout.Write(append(out, '\n'))
}

func send(message json.RawMessage, ids map[string]json.RawMessage) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(message, &m); err != nil {
		return err
	}
	if id, ok := m["id"]; ok && m["method"] == nil {
		actual, ok := ids[string(id)]
		if !ok {
			return fmt.Errorf("a response to request %s, which the client didn't send", id)
		}
		m["id"] = actual
	}
	out, err := json.Marshal(m)
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(append(out, '\n'))
	return err
}

// hold waits for the file at path, which Release writes.
func hold(path string) error {
	deadline := time.Now().Add(holdLimit)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil { //nolint:gosec // G703: a file in the test's temporary folder.
			return nil
		}
		time.Sleep(5 * time.Millisecond)
	}
	return fmt.Errorf("the test didn't release the agent within %s", holdLimit)
}

// nextRun counts this start of the agent in the file at path, and returns how many came before.
func nextRun(path string) (int, error) {
	data, _ := os.ReadFile(path) //nolint:gosec // G304: a file in the test's temporary folder.
	n, _ := strconv.Atoi(string(data))
	if err := os.WriteFile(path, []byte(strconv.Itoa(n+1)), 0o600); err != nil { //nolint:gosec // G703: a file in the test's temporary folder.
		return 0, err
	}
	return n, nil
}
