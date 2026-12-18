// Package lines runs the runner's lines: each line's ACP agent, one process per line, started on
// first use and restarted after a crash, its harness's version and login state, and logging it
// in (§5 of the plan, Protocol/spec.md §6).
package lines

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"path/filepath"
	"sync"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/acp"
	"github.com/tjdraper/trestle/Runner/internal/login"
)

// ErrNotFound is returned for a line the runner doesn't have.
var ErrNotFound = errors.New("lines: no such line")

// Options are what a Registry needs beyond its manifests.
type Options struct {
	Version string
	Log     *slog.Logger
	// Environment is the environment lines and their logins run in. It's asked once, and again
	// after a failure.
	Environment func(context.Context) ([]string, error)
	// LoginShell is the path of the login shell Environment asks, which clients get the name of
	// while a harness is missing.
	LoginShell string
	// RestartDelay is how long the runner waits before restarting a line after its first quick
	// crash, doubling with each one after.
	RestartDelay time.Duration
	// FetchLatest reads a harness's latest release from its manifest's update.latest URL. Nil
	// leaves harness updates unchecked.
	FetchLatest func(ctx context.Context, url string) (string, error)
	// CommandDir is the folder holding the trestle binary, added to the end of every line's PATH
	// so its sessions can run trestle even when it isn't on the login shell's PATH.
	CommandDir string
}

// Registry holds the runner's lines.
type Registry struct {
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	version      string
	log          *slog.Logger
	restartDelay time.Duration
	lines        []*Line
	fetchLatest  func(ctx context.Context, url string) (string, error)
	commandDir   string

	envMu sync.Mutex
	env   []string
	// envFailedAt is when the login shell last couldn't be read, so env is only the runner's own.
	envFailedAt time.Time
	// envReadAt is when env was last read, and envStale whether a harness went missing since, so
	// the next check reads it again, in case the person changed their shell's PATH.
	envReadAt   time.Time
	envStale    bool
	environFunc func(context.Context) ([]string, error)
	shell       string

	// notifyMu orders what subscribers are told, and keeps List's callback from interleaving with
	// a change.
	notifyMu    sync.Mutex
	subscribers []func(Info)
	changed     chan struct{}

	handlerMu sync.Mutex
	handler   SessionHandler

	loginMu sync.Mutex
	logins  map[string]*Login
}

// NewRegistry makes a registry of the lines manifests describe. None starts until it's used.
func NewRegistry(ctx context.Context, manifests []Manifest, opts Options) *Registry {
	ctx, cancel := context.WithCancel(ctx)
	r := &Registry{
		ctx:          ctx,
		cancel:       cancel,
		version:      opts.Version,
		log:          opts.Log,
		restartDelay: opts.RestartDelay,
		fetchLatest:  opts.FetchLatest,
		commandDir:   opts.CommandDir,
		environFunc:  opts.Environment,
		shell:        opts.LoginShell,
		logins:       map[string]*Login{},
		changed:      make(chan struct{}),
	}
	for _, m := range manifests {
		r.lines = append(r.lines, &Line{manifest: m, registry: r, login: unknownLogin})
	}
	return r
}

// Subscribe calls fn with a line whenever any of it changes.
func (r *Registry) Subscribe(fn func(Info)) {
	r.notifyMu.Lock()
	defer r.notifyMu.Unlock()
	r.subscribers = append(r.subscribers, fn)
}

func (r *Registry) publish(l *Line) {
	r.notifyMu.Lock()
	defer r.notifyMu.Unlock()
	info := l.Info()
	for _, fn := range r.subscribers {
		fn(info)
	}
	close(r.changed)
	r.changed = make(chan struct{})
}

// nextChange returns a channel that's closed at the next change to any line.
func (r *Registry) nextChange() <-chan struct{} {
	r.notifyMu.Lock()
	defer r.notifyMu.Unlock()
	return r.changed
}

// SessionHandler receives what lines send about their sessions: every notification but the
// line's login state, and every request, such as a permission request.
type SessionHandler interface {
	LineNotified(l *Line, method string, params json.RawMessage)
	LineAsked(l *Line, method string, params json.RawMessage) (any, *acp.Error)
}

// HandleSessions sends what lines say about their sessions to h. Set it before any line starts.
func (r *Registry) HandleSessions(h SessionHandler) {
	r.handlerMu.Lock()
	defer r.handlerMu.Unlock()
	r.handler = h
}

func (r *Registry) sessionHandler() SessionHandler {
	r.handlerMu.Lock()
	defer r.handlerMu.Unlock()
	return r.handler
}

// Lines returns every line.
func (r *Registry) Lines() []*Line {
	return r.lines
}

// List calls fn with every line, then starts each that hasn't started, or whose harness was
// missing or too old. No change reaches a subscriber while fn runs, so the answer fn sends comes
// before the changes listing causes, and never after a change newer than it.
func (r *Registry) List(fn func([]Info)) {
	r.notifyMu.Lock()
	var begun []*Line
	infos := make([]Info, 0, len(r.lines))
	for _, l := range r.lines {
		if l.begin(false) {
			begun = append(begun, l)
		}
		infos = append(infos, l.Info())
	}
	fn(infos)
	r.notifyMu.Unlock()
	for _, l := range begun {
		l.launch()
	}
}

// Line returns the line with id, or nil.
func (r *Registry) Line(id string) *Line {
	for _, l := range r.lines {
		if l.manifest.ID == id {
			return l
		}
	}
	return nil
}

// Close stops every line and login, and waits for the lines to stop.
func (r *Registry) Close() {
	r.cancel()
	r.wg.Wait()
}

// envRetryAfter is how long a failed read of the login shell's environment is kept before asking
// again. On the Mac, the shell can fail while it waits on a privacy prompt nobody has answered yet,
// and asking on every check would hold each one up for the shell's whole timeout.
const envRetryAfter = time.Minute

// envRecheckAfter is the least time between reads of the login shell's environment while a
// harness is missing, since every client listing lines checks the harness again.
const envRecheckAfter = 5 * time.Second

// environment is the environment lines run in, asked for once, and again after a failure or
// after a harness went missing.
func (r *Registry) environment(ctx context.Context) []string {
	r.envMu.Lock()
	defer r.envMu.Unlock()
	failedAged := !r.envFailedAt.IsZero() && time.Since(r.envFailedAt) >= envRetryAfter
	staleAged := r.envFailedAt.IsZero() && r.envStale && time.Since(r.envReadAt) >= envRecheckAfter
	if r.env == nil || failedAged || staleAged {
		env, err := r.environFunc(ctx)
		r.envFailedAt = time.Time{}
		r.envReadAt = time.Now()
		r.envStale = false
		if err != nil {
			r.log.Warn("using the runner's own environment for lines, since the login shell's couldn't be read", "error", err)
			r.envFailedAt = time.Now()
		}
		r.env = env
	}
	return r.env
}

// recheckEnvironment has the next check of a harness read the login shell's environment again.
func (r *Registry) recheckEnvironment() {
	r.envMu.Lock()
	defer r.envMu.Unlock()
	r.envStale = true
}

// loginShell is the login shell's name, such as zsh, and whether its environment couldn't be read
// the last time it was asked.
func (r *Registry) loginShell() (name string, failed bool) {
	r.envMu.Lock()
	defer r.envMu.Unlock()
	if r.shell != "" {
		name = filepath.Base(r.shell)
	}
	return name, !r.envFailedAt.IsZero()
}

// Login is a login running for a line.
type Login struct {
	ID       string
	registry *Registry
	line     *Line
	relay    *login.Relay
	started  time.Time
}

// StartLogin runs the line's login command. Only one login runs per line, so one already running
// is cancelled.
func (r *Registry) StartLogin(lineID string) (*Login, error) {
	l := r.Line(lineID)
	if l == nil {
		return nil, ErrNotFound
	}
	spec, err := l.loginCommand(r.ctx)
	if err != nil {
		return nil, err
	}
	relay, err := login.Start(r.ctx, spec)
	if err != nil {
		return nil, err
	}
	lg := &Login{ID: "l_" + randomID(), registry: r, line: l, relay: relay, started: time.Now()}

	r.loginMu.Lock()
	earlier := r.logins[lineID]
	r.logins[lineID] = lg
	r.loginMu.Unlock()
	if earlier != nil {
		earlier.Cancel()
	}
	r.log.Info("login started", "lineId", lineID)
	return lg, nil
}

// Run relays the login to onPrompt until it ends, and returns how it ended.
func (lg *Login) Run(onPrompt func(login.Prompt)) login.Outcome {
	outcome := lg.relay.Run(onPrompt)
	r := lg.registry
	r.loginMu.Lock()
	if r.logins[lg.line.ID()] == lg {
		delete(r.logins, lg.line.ID())
	}
	r.loginMu.Unlock()
	r.log.Info("login finished", "lineId", lg.line.ID(), "outcome", outcome.String(), "duration", time.Since(lg.started).Round(time.Second))
	if outcome == login.Succeeded {
		lg.line.loggedIn(r.ctx)
	}
	return outcome
}

// Input passes text to the login command.
func (lg *Login) Input(text string) error {
	return lg.relay.Input(text)
}

// Cancel stops the login.
func (lg *Login) Cancel() {
	lg.relay.Cancel()
}

func randomID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
