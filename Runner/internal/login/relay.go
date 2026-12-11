// Package login runs a harness's login command, such as `claude auth login`, in a
// pseudo-terminal, and relays what it asks to a client and what the client answers back to it, so
// a line can be logged in from another device (§5 of the plan, Protocol/spec.md §6).
package login

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/creack/pty"
)

// ErrBadInput is returned for input that isn't one line of at most 4 KiB without control
// characters. It goes into a terminal, where a control character could do anything a key can.
var ErrBadInput = errors.New("login: input must be one line of at most 4 KiB, without control characters")

// Spec is the login command to run.
type Spec struct {
	Path string
	Args []string
	Env  []string
	Dir  string
}

// Prompt is what the command shows, as a client gets it in line/login/prompt.
type Prompt struct {
	Text         string `json:"text"`
	URL          string `json:"url,omitempty"`
	ExpectsInput bool   `json:"expectsInput"`
}

// Outcome is how a login ended.
type Outcome int

// The outcomes of line/login/finished.
const (
	Succeeded Outcome = iota
	Failed
	Cancelled
)

func (o Outcome) String() string {
	return [...]string{"succeeded", "failed", "cancelled"}[o]
}

const (
	// timeLimit ends a login nobody finishes, since the command would wait forever.
	timeLimit = 15 * time.Minute

	// quiet is how long the command's output pauses before what it printed is relayed. A line
	// left unfinished by then is a prompt waiting for input.
	quiet = 250 * time.Millisecond

	maxInput = 4 << 10

	// columns is wide enough that the command never wraps a long link across lines.
	columns = 500
)

// Relay is one run of a login command.
type Relay struct {
	cmd    *exec.Cmd
	pty    *os.File
	exited chan struct{}
	stop   context.CancelFunc

	mu        sync.Mutex
	cancelled bool
	inputs    []string
}

// Start starts the login command. It stops when ctx is cancelled, or after a time limit.
func Start(ctx context.Context, spec Spec) (*Relay, error) {
	cmd := exec.Command(spec.Path, spec.Args...) //nolint:gosec,noctx // G204: the login command of a line's manifest. It's stopped as a process group, below.
	cmd.Env = spec.Env
	cmd.Dir = spec.Dir
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: 50, Cols: columns})
	if err != nil {
		return nil, fmt.Errorf("login: starting the login command: %w", err)
	}
	r := &Relay{cmd: cmd, pty: f, exited: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		close(r.exited)
	}()
	ctx, r.stop = context.WithTimeout(ctx, timeLimit)
	context.AfterFunc(ctx, r.kill)
	return r, nil
}

// Run relays the command's output to onPrompt until the command exits, and returns how it ended.
func (r *Relay) Run(onPrompt func(Prompt)) Outcome {
	defer r.stop()
	chunks := make(chan []byte)
	go func() {
		defer close(chunks)
		for {
			buf := make([]byte, 4096)
			n, err := r.pty.Read(buf)
			if n > 0 {
				chunks <- buf[:n]
			}
			if err != nil {
				return
			}
		}
	}()

	var raw []byte
	pause := time.NewTimer(quiet)
	pause.Stop()
	exited := r.exited
	var drain <-chan time.Time
	for chunks != nil {
		select {
		case b, ok := <-chunks:
			if !ok {
				chunks = nil
				break
			}
			raw = append(raw, b...)
			pause.Reset(quiet)
		case <-pause.C:
			raw = r.relay(raw, onPrompt, false)
		case <-exited:
			// A process the command started could keep the terminal open after it exits.
			exited = nil
			drain = time.After(200 * time.Millisecond)
		case <-drain:
			_ = r.pty.Close()
		}
	}
	pause.Stop()
	r.relay(raw, onPrompt, true)
	<-r.exited
	_ = r.pty.Close()

	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case r.cancelled:
		return Cancelled
	case r.cmd.ProcessState.Success():
		return Succeeded
	default:
		return Failed
	}
}

// relay passes what raw holds to onPrompt: its finished lines as one prompt, then an unfinished
// last line as a prompt waiting for input, unless the command has exited.
func (r *Relay) relay(raw []byte, onPrompt func(Prompt), exited bool) []byte {
	text := terminalText(raw)
	r.mu.Lock()
	// The terminal echoes what was typed, and it was the client's to begin with.
	for _, in := range r.inputs {
		if in != "" {
			text = strings.ReplaceAll(text, in, "")
		}
	}
	r.mu.Unlock()

	lines, last := "", text
	if i := strings.LastIndexByte(text, '\n'); i >= 0 {
		lines, last = text[:i], text[i+1:]
	}
	if p := strings.TrimSpace(lines); p != "" {
		onPrompt(Prompt{Text: p, URL: firstURL(p)})
	}
	if p := strings.TrimSpace(last); p != "" {
		onPrompt(Prompt{Text: p, URL: firstURL(p), ExpectsInput: !exited})
	}
	return raw[:0]
}

// Input types text into the command, followed by Return.
func (r *Relay) Input(text string) error {
	if len(text) > maxInput || !utf8.ValidString(text) || strings.IndexFunc(text, unicode.IsControl) >= 0 {
		return ErrBadInput
	}
	r.mu.Lock()
	r.inputs = append(r.inputs, text)
	r.mu.Unlock()
	if _, err := r.pty.WriteString(text + "\r"); err != nil {
		return fmt.Errorf("login: the login command has finished: %w", err)
	}
	return nil
}

// Cancel stops the command, and Run returns Cancelled.
func (r *Relay) Cancel() {
	r.mu.Lock()
	r.cancelled = true
	r.mu.Unlock()
	r.kill()
}

// kill stops the command and anything it started, which share its process group, since the
// pseudo-terminal made it a session leader.
func (r *Relay) kill() {
	select {
	case <-r.exited:
		return
	default:
	}
	pid := r.cmd.Process.Pid
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	select {
	case <-r.exited:
	case <-time.After(2 * time.Second):
		_ = syscall.Kill(-pid, syscall.SIGKILL)
	}
}
