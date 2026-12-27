package appkeys

import (
	"bufio"
	"context"
	"crypto"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/tjdraper/trestle/Runner/internal/pairedrunners"
)

// helper is the app's keys on the Mac. They're in a keychain group that only programs with Apple's
// authorization for the app can read, so the app carries a helper that has it
// (Apple/TerminalKeys). The helper starts the TUI and answers it here, one line of JSON for
// each request, and never gives out a key.
type helper struct {
	mu   sync.Mutex
	conn io.ReadWriteCloser
	in   *bufio.Reader
	asks bool
	err  error
	done chan struct{}
}

type helperRequest struct {
	Action   string                 `json:"action"`
	Password string                 `json:"password,omitempty"`
	KeyHash  string                 `json:"keyHash,omitempty"`
	Message  []byte                 `json:"message,omitempty"`
	Runner   *pairedrunners.Runner  `json:"runner,omitempty"`
	Replaces []pairedrunners.Runner `json:"replaces,omitempty"`
}

type helperAnswer struct {
	// Problem is empty, or locked, wrongPassword, notConfirmed, or a sentence.
	Problem    string                 `json:"problem"`
	SystemAsks bool                   `json:"systemAsks"`
	Runners    []pairedrunners.Runner `json:"runners"`
	Signature  []byte                 `json:"signature"`
	Key        []byte                 `json:"key"`
	Presence   []byte                 `json:"presence"`
}

var problems = map[string]error{"locked": ErrLocked, "wrongPassword": ErrWrongPassword, "notConfirmed": ErrNotConfirmed}

// newHelper talks to the helper on conn.
func newHelper(conn io.ReadWriteCloser) (*helper, error) {
	h := &helper{conn: conn, in: bufio.NewReader(conn), done: make(chan struct{})}
	hello, err := h.ask(helperRequest{Action: "hello"})
	if err != nil {
		return nil, err
	}
	h.asks = hello.SystemAsks
	return h, nil
}

// Done is closed once the helper is gone, and the TUI has nothing to sign in with.
func (h *helper) Done() <-chan struct{} { return h.done }

func (h *helper) ask(r helperRequest) (helperAnswer, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.err != nil {
		return helperAnswer{}, h.err
	}
	line, err := json.Marshal(r) //nolint:gosec // G117: the password goes only to the helper that checks it, over a socket nobody else has.
	if err == nil {
		_, err = h.conn.Write(append(line, '\n'))
	}
	if err == nil {
		line, err = h.in.ReadBytes('\n')
	}
	var answer helperAnswer
	if err == nil {
		err = json.Unmarshal(line, &answer)
	}
	if err != nil {
		h.err = fmt.Errorf("reaching the app's keys: %w", err)
		close(h.done)
		_ = h.conn.Close()
		return helperAnswer{}, h.err
	}
	if answer.Problem == "" {
		return answer, nil
	}
	if known, ok := problems[answer.Problem]; ok {
		return answer, known
	}
	return answer, errors.New(answer.Problem)
}

func (h *helper) SystemAsks() bool { return h.asks }

func (h *helper) Unlock(_ context.Context, password string) error {
	_, err := h.ask(helperRequest{Action: "unlock", Password: password})
	return err
}

func (h *helper) Lock() { _, _ = h.ask(helperRequest{Action: "lock"}) }

func (h *helper) Runners(context.Context) ([]pairedrunners.Runner, error) {
	answer, err := h.ask(helperRequest{Action: "runners"})
	return answer.Runners, err
}

func (h *helper) Signer(r pairedrunners.Runner) crypto.Signer {
	return signer{sign: func(message []byte) ([]byte, error) {
		answer, err := h.ask(helperRequest{Action: "sign", KeyHash: r.KeyHash, Message: message})
		return answer.Signature, err
	}}
}

func (h *helper) Presence(r pairedrunners.Runner, _ string) crypto.Signer {
	return signer{sign: func(message []byte) ([]byte, error) {
		answer, err := h.ask(helperRequest{Action: "prove", KeyHash: r.KeyHash, Message: message})
		return answer.Signature, err
	}}
}

func (h *helper) Forget(_ context.Context, r pairedrunners.Runner) error {
	_, err := h.ask(helperRequest{Action: "forget", KeyHash: r.KeyHash})
	return err
}

func (h *helper) NewDevice(context.Context) (NewDevice, error) {
	made, err := h.ask(helperRequest{Action: "makeKeys"})
	if err != nil {
		return nil, err
	}
	return helperDevice{h, made.Key, made.Presence}, nil
}

type helperDevice struct {
	helper        *helper
	key, presence []byte
}

func (d helperDevice) Points() (key, presence []byte) { return d.key, d.presence }

func (d helperDevice) Keep(_ context.Context, r pairedrunners.Runner, replaces []pairedrunners.Runner) error {
	_, err := d.helper.ask(helperRequest{Action: "keep", Runner: &r, Replaces: replaces})
	return err
}
