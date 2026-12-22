package lines

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/acp"
	"github.com/tjdraper/trestle/Runner/internal/login"
)

// State is a line's state, as clients get it (Protocol/spec.md §6).
type State string

// The states of a line.
const (
	StateStarting       State = "starting"
	StateRunning        State = "running"
	StateRestarting     State = "restarting"
	StateCrashed        State = "crashed"
	StateHarnessMissing State = "harnessMissing"
	StateHarnessTooOld  State = "harnessTooOld"
)

// ErrUnavailable is returned for a request to a line that's starting, restarting, or crashed.
var ErrUnavailable = errors.New("lines: the line is starting, restarting, or crashed")

// ErrNoLogin is returned for logging in a line whose manifest has no login command.
var ErrNoLogin = errors.New("lines: the line has no login command")

const (
	// crashLimit is how many quick crashes in a row stop the runner restarting a line.
	crashLimit = 5
	// stableRun is how long a line runs before a crash no longer counts as a quick one.
	stableRun = time.Minute
	// startTimeout bounds a line's answer to initialize.
	startTimeout = time.Minute
)

// Info is a line as clients get it in lines/list and line/changed.
type Info struct {
	LineID       string        `json:"lineId"`
	Name         string        `json:"name"`
	Icon         *Icon         `json:"icon,omitempty"`
	State        State         `json:"state"`
	Harness      *HarnessInfo  `json:"harness,omitempty"`
	Capabilities *Capabilities `json:"capabilities,omitempty"`
	Login        LoginStatus   `json:"login"`
	// Quota is ACP's quota status, as the line sent it. It's left out when the line doesn't report
	// one. Its contents are for display only, and never logged.
	Quota json.RawMessage `json:"quota,omitempty"`
	// Oversight and SettingsCommands are the manifest's, so a client asks a person before a change
	// the runner would refuse without one.
	Oversight        Oversight `json:"oversight"`
	SettingsCommands []string  `json:"settingsCommands,omitempty"`
	Offered          *Offered  `json:"offered,omitempty"`
}

// Offered is what the line last offered a session, for clients to show before a session is open
// in it (Protocol/spec.md §6).
type Offered struct {
	// ACP is the line's answer to opening a session, without its sessionId.
	ACP json.RawMessage `json:"acp,omitempty"`
	// Commands is the availableCommands of the line's last available_commands_update.
	Commands json.RawMessage `json:"commands,omitempty"`
	// ACPFromNew is whether ACP came from session/new, whose values are a new session's.
	ACPFromNew bool `json:"-"`
	// HarnessVersion is the harness's version when session/new answered ACP, so the runner can
	// tell when the harness's own updater has changed what it offers, such as its models.
	HarnessVersion string `json:"-"`
}

// HarnessInfo is the harness's version, left out when the runner can't tell, and the manifest's
// minimum. While the harness is missing, it says where the runner looked, so a client can say the
// harness wasn't found rather than that it isn't installed (Protocol/spec.md §6).
type HarnessInfo struct {
	Version string `json:"version,omitempty"`
	Minimum string `json:"minimum,omitempty"`
	// LoginShell is the name of the login shell whose PATH was searched, such as zsh.
	LoginShell string `json:"loginShell,omitempty"`
	// LoginShellFailed is whether the login shell couldn't be read, so only the runner's own PATH
	// was searched. On the Mac, that's usually the shell waiting on a privacy prompt.
	LoginShellFailed bool `json:"loginShellFailed,omitempty"`
	// Latest is the harness's newest release, when it's newer than Version.
	Latest string `json:"latest,omitempty"`
	// Updatable is whether the manifest names the harness's update command.
	Updatable bool `json:"updatable,omitempty"`
}

// Capabilities is what the line offers, from its answer to initialize.
type Capabilities struct {
	Prompt   PromptCapabilities `json:"prompt"`
	SetTitle bool               `json:"setTitle"`
	Delete   bool               `json:"delete"`
	Read     bool               `json:"read"`
	// Steer is whether a prompt sent during a turn can go into that turn, through the steering
	// extension the Claude adapter offers (Protocol/spec.md §9).
	Steer bool `json:"steer"`
}

// PromptCapabilities is ACP's, with its defaults filled in.
type PromptCapabilities struct {
	Image           bool `json:"image"`
	Audio           bool `json:"audio"`
	EmbeddedContext bool `json:"embeddedContext"`
}

// LoginStatus is ACP's authentication status. Accounts are for display only, and never logged.
type LoginStatus struct {
	State    string          `json:"state"`
	Accounts json.RawMessage `json:"accounts,omitempty"`
}

var unknownLogin = LoginStatus{State: "unknown"}

// Support is what the line offers for sessions beyond what clients see in its capabilities.
type Support struct {
	Load     bool
	Resume   bool
	Close    bool
	BatchGet bool
	// ReadStatusOnly is whether reading a stored session can leave out its subagents'
	// transcripts, with the Claude adapter's filters.subagents "status".
	ReadStatusOnly bool
}

type searchedShell struct {
	shell  string
	failed bool
}

// Line is one line: its manifest, and the agent process the runner keeps running for it.
type Line struct {
	manifest Manifest
	registry *Registry

	mu          sync.Mutex
	state       State
	supervising bool
	harness     installedHarness
	// latest is the harness's newest release, as its updater's source last said.
	latest string
	// updating lets one harness update run at a time.
	updating sync.Mutex
	// searched is the login shell whose PATH didn't have the harness, the last time it was missing.
	searched searchedShell
	caps     *Capabilities
	support  Support
	// reportsLogin is whether the line answers auth/status and sends auth/status_update.
	reportsLogin bool
	login        LoginStatus
	// reportsQuota is whether the line answers quota/status and sends quota/status_update.
	reportsQuota bool
	quota        json.RawMessage
	offered      Offered
	conn         *acp.Conn
}

// ID is the line's ID.
func (l *Line) ID() string {
	return l.manifest.ID
}

// Info is the line as clients get it.
func (l *Line) Info() Info {
	l.mu.Lock()
	defer l.mu.Unlock()
	info := Info{
		LineID:       l.manifest.ID,
		Name:         l.manifest.Name,
		Icon:         l.manifest.icon,
		State:        l.state,
		Capabilities: l.caps,
		Login:        l.login,
		Quota:        slices.Clone(l.quota),

		Oversight:        l.manifest.Oversight,
		SettingsCommands: l.manifest.Settings,
	}
	if len(l.offered.ACP) > 0 || len(l.offered.Commands) > 0 {
		offered := l.offered
		info.Offered = &offered
	}
	if h := l.manifest.Harness; h != nil {
		info.Harness = &HarnessInfo{Version: l.harness.version, Minimum: h.Minimum, Updatable: h.Update != nil && len(h.Update.Args) > 0}
		if l.latest != "" && l.harness.version != "" && compareVersions(l.latest, l.harness.version) > 0 {
			info.Harness.Latest = l.latest
		}
		if l.state == StateHarnessMissing {
			info.Harness.LoginShell, info.Harness.LoginShellFailed = l.searched.shell, l.searched.failed
		}
	}
	return info
}

// Restore sets what the line offered before the runner last stopped.
func (l *Line) Restore(o Offered) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.offered = o
}

// OfferACP records the line's answer to opening a session, fromNew when it was session/new. A
// load's answer doesn't replace a new session's, since a client shows a new session's values
// before one starts. It answers what the line now offers, and whether that changed.
func (l *Line) OfferACP(answer json.RawMessage, fromNew bool) (Offered, bool) {
	return l.offer(func(o *Offered) {
		if fromNew || !o.ACPFromNew {
			o.ACP, o.ACPFromNew = answer, fromNew
		}
		if fromNew {
			o.HarnessVersion = l.harness.version
		}
	})
}

// OfferCommands records the commands of the line's last available_commands_update.
func (l *Line) OfferCommands(commands json.RawMessage) (Offered, bool) {
	return l.offer(func(o *Offered) { o.Commands = commands })
}

func (l *Line) offer(change func(*Offered)) (Offered, bool) {
	l.mu.Lock()
	was := l.offered
	change(&l.offered)
	now := l.offered
	l.mu.Unlock()
	changed := !bytes.Equal(was.ACP, now.ACP) || was.ACPFromNew != now.ACPFromNew || !bytes.Equal(was.Commands, now.Commands) ||
		was.HarnessVersion != now.HarnessVersion
	if changed {
		l.registry.publish(l)
	}
	return now, changed
}

// Manifest is the line's manifest.
func (l *Line) Manifest() Manifest {
	return l.manifest
}

// Capabilities is what the line offers, once it has started.
func (l *Line) Capabilities() (Capabilities, Support, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.caps == nil {
		return Capabilities{}, Support{}, false
	}
	return *l.caps, l.support, true
}

// Ready starts the line when it isn't running, and waits until it is. It starts the line only
// once: starting it again on each change would set it back to starting before its state is read,
// so a missing harness would never be seen and the line would be started again without end.
func (l *Line) Ready(ctx context.Context) error {
	l.Use()
	for {
		changed := l.registry.nextChange()
		l.mu.Lock()
		state, harness := l.state, l.harness
		l.mu.Unlock()
		switch state {
		case StateRunning:
			return nil
		case StateHarnessMissing:
			return ErrHarnessMissing
		case StateHarnessTooOld:
			return &HarnessTooOldError{Minimum: l.manifest.Harness.Minimum, Found: harness.version}
		case StateCrashed:
			return ErrUnavailable
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return ErrUnavailable
		}
	}
}

// Use starts the line when it isn't running or starting already, so a line that crashed, or
// whose harness was missing or too old, gets another try.
func (l *Line) Use() {
	l.start(true)
}

// start starts the line unless it's being started or kept running already, or it crashed and
// retryCrashed is false. A line whose harness was missing or too old is always checked again,
// which is cheap, so installing the harness needs nothing more.
func (l *Line) start(retryCrashed bool) {
	if l.begin(retryCrashed) {
		l.launch()
	}
}

// begin marks the line starting, and reports whether it has to be launched.
func (l *Line) begin(retryCrashed bool) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.supervising || l.state == StateCrashed && !retryCrashed {
		return false
	}
	l.supervising = true
	l.state = StateStarting
	return true
}

func (l *Line) launch() {
	l.registry.publish(l)
	l.registry.wg.Go(func() { l.supervise(l.registry.ctx) })
}

// supervise keeps the line's agent running, restarting it after a crash, until ctx is cancelled,
// the harness is missing or too old, or it keeps crashing.
func (l *Line) supervise(ctx context.Context) {
	log := l.registry.log.With("lineId", l.manifest.ID)
	quickCrashes := 0
	for {
		started := time.Now()
		err := l.run(ctx)
		if ctx.Err() != nil {
			l.mu.Lock()
			l.supervising = false
			l.mu.Unlock()
			return
		}
		var tooOld *HarnessTooOldError
		switch {
		case errors.Is(err, ErrHarnessMissing):
			shell, shellFailed := l.registry.loginShell()
			log.Warn("the line's harness wasn't found", "loginShell", shell, "loginShellFailed", shellFailed)
			l.registry.recheckEnvironment()
			l.mu.Lock()
			l.searched = searchedShell{shell: shell, failed: shellFailed}
			l.mu.Unlock()
			l.finish(StateHarnessMissing)
			return
		case errors.As(err, &tooOld):
			log.Warn("the line's harness is too old", "found", tooOld.Found, "minimum", tooOld.Minimum)
			l.finish(StateHarnessTooOld)
			return
		}

		ran := time.Since(started)
		if ran >= stableRun {
			quickCrashes = 0
		}
		quickCrashes++
		if quickCrashes >= crashLimit {
			log.Error("stopped restarting a line that keeps crashing", "crashes", quickCrashes)
			l.finish(StateCrashed)
			return
		}
		delay := l.registry.restartDelay << (quickCrashes - 1)
		log.Warn("the line stopped, restarting it", "reason", stopReason(err), "ran", ran.Round(time.Millisecond), "restartIn", delay)
		l.setState(StateRestarting)
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			l.finish(StateRestarting)
			return
		}
	}
}

// finish ends supervising in state, together, so a Use that comes after sees both.
func (l *Line) finish(state State) {
	l.mu.Lock()
	l.state = state
	l.supervising = false
	l.mu.Unlock()
	l.registry.publish(l)
}

var errExited = errors.New("lines: the line's agent exited")

// stopReason is a kind for the log, since the error itself can name a path or carry the line's
// own words.
func stopReason(err error) string {
	switch {
	case errors.Is(err, errExited):
		return "exited"
	case errors.Is(err, errStart):
		return "didNotStart"
	default:
		return "initializeFailed"
	}
}

// run starts the line's agent and keeps it until it exits or ctx is cancelled.
func (l *Line) run(ctx context.Context) error {
	env := l.registry.environment(ctx)
	var harness installedHarness
	if l.manifest.Harness != nil {
		var err error
		harness, err = findHarness(ctx, l.manifest.Harness, env)
		l.mu.Lock()
		l.harness = harness
		l.mu.Unlock()
		if err != nil {
			return err
		}
		if harness.fallbackDir != "" {
			env = appendPath(env, harness.fallbackDir)
		}
	}

	if l.registry.commandDir != "" {
		env = appendPath(env, l.registry.commandDir)
	}

	path, args, extra := l.manifest.expand(l.manifest.Agent, harness.path)
	// Every command a session runs inherits these, so `trestle self` can name the session.
	extra = append(extra, "TRESTLE_LINE="+l.manifest.ID)
	if l.manifest.SessionEnv != "" {
		extra = append(extra, "TRESTLE_SESSION_ENV="+l.manifest.SessionEnv)
	}
	home, _ := os.UserHomeDir()
	p, err := startProcess(path, args, append(env, extra...), home)
	if err != nil {
		return err
	}
	conn := acp.NewConn(p.stdout, p.stdin, acp.Handlers{OnNotification: l.notified, OnRequest: l.asked})
	served := make(chan struct{})
	go func() {
		_ = conn.Serve()
		close(served)
	}()

	err = l.initialize(ctx, conn)
	if err == nil {
		l.mu.Lock()
		l.conn = conn
		l.state = StateRunning
		reportsLogin, reportsQuota := l.reportsLogin, l.reportsQuota
		l.mu.Unlock()
		l.registry.publish(l)
		l.registry.log.Info("line started", "lineId", l.manifest.ID, "harnessVersion", harness.version, "harnessFoundIn", harness.foundIn())
		if reportsLogin || reportsQuota {
			// One after the other, so a line's replies come in a fixed order.
			go func() {
				if reportsLogin {
					l.refreshLogin(ctx, conn)
				}
				if reportsQuota {
					l.refreshQuota(ctx, conn)
				}
			}()
		}
		select {
		case <-p.exited:
			err = errExited
		case <-ctx.Done():
		}
	}

	l.mu.Lock()
	l.conn = nil
	l.mu.Unlock()
	l.setQuota(nil)
	p.stop()
	<-served
	if ctx.Err() != nil {
		l.registry.log.Info("line stopped", "lineId", l.manifest.ID)
		return ctx.Err()
	}
	return err
}

// initialize opens ACP with the line. The runner advertises what the apps draw, and never fs,
// terminal, or auth.terminal, so the harness uses its own tools and the runner logs it in through
// its manifest (Protocol/spec.md §9).
func (l *Line) initialize(ctx context.Context, conn *acp.Conn) error {
	ctx, cancel := context.WithTimeout(ctx, startTimeout)
	defer cancel()
	params := map[string]any{
		"protocolVersion": acp.ProtocolVersion,
		"clientCapabilities": map[string]any{
			"elicitation": map[string]any{"form": map[string]any{}, "url": map[string]any{}},
			"plan":        map[string]any{},
			"subagents":   map[string]any{},
			"session": map[string]any{
				"notices":    map[string]any{},
				"compaction": map[string]any{},
				"cursors":    map[string]any{},
				// The harness's prediction of the next prompt, which clients offer in the prompt box.
				"promptSuggestions": map[string]any{},
			},
		},
		"clientInfo": map[string]any{"name": "trestle", "title": "Trestle", "version": l.registry.version},
	}
	// The Claude adapter's extensions for each session's state in the session list, for refusing a
	// session another Claude Code process holds, and for the background tasks and turns the agent
	// starts itself. Other agents ignore them.
	params["clientCapabilities"].(map[string]any)["_meta"] = map[string]any{"jetbrains": map[string]any{"air": map[string]any{
		"version": 1, "capabilities": []string{"sessionIndex", "sessionWriterGuard", "asyncTasks"},
	}}}
	var answer struct {
		ProtocolVersion   int `json:"protocolVersion"`
		AgentCapabilities struct {
			PromptCapabilities  PromptCapabilities `json:"promptCapabilities"`
			LoadSession         bool               `json:"loadSession"`
			SessionCapabilities struct {
				Title  json.RawMessage `json:"title"`
				Delete json.RawMessage `json:"delete"`
				Resume json.RawMessage `json:"resume"`
				Close  json.RawMessage `json:"close"`
			} `json:"sessionCapabilities"`
			Auth struct {
				Status json.RawMessage `json:"status"`
			} `json:"auth"`
			Quota json.RawMessage `json:"quota"`
		} `json:"agentCapabilities"`
		Meta struct {
			// The Claude adapter's extension for reading a stored session without opening it.
			SessionRead json.RawMessage `json:"sessionRead"`
			Steering    struct {
				Supported bool `json:"supported"`
			} `json:"steering"`
			JetBrains struct {
				Air struct {
					Capabilities []string `json:"capabilities"`
				} `json:"air"`
			} `json:"jetbrains"`
		} `json:"_meta"`
	}
	if err := conn.Call(ctx, "initialize", params, &answer); err != nil {
		return fmt.Errorf("lines: initialize: %w", err)
	}
	if answer.ProtocolVersion != acp.ProtocolVersion {
		return fmt.Errorf("lines: the line speaks ACP %d, not %d", answer.ProtocolVersion, acp.ProtocolVersion)
	}
	agent := answer.AgentCapabilities
	var read struct {
		Filters struct {
			Subagents json.RawMessage `json:"subagents"`
		} `json:"filters"`
	}
	_ = json.Unmarshal(answer.Meta.SessionRead, &read)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.caps = &Capabilities{
		Prompt:   agent.PromptCapabilities,
		SetTitle: offered(agent.SessionCapabilities.Title),
		Delete:   offered(agent.SessionCapabilities.Delete),
		Read:     offered(answer.Meta.SessionRead),
		Steer:    answer.Meta.Steering.Supported,
	}
	l.support = Support{
		Load:           agent.LoadSession,
		Resume:         offered(agent.SessionCapabilities.Resume),
		Close:          offered(agent.SessionCapabilities.Close),
		BatchGet:       slices.Contains(answer.Meta.JetBrains.Air.Capabilities, "sessionBatchGet"),
		ReadStatusOnly: offered(read.Filters.Subagents),
	}
	l.reportsLogin = offered(agent.Auth.Status)
	l.reportsQuota = offered(agent.Quota)
	return nil
}

// offered reads an ACP capability, which is offered when present and not null.
func offered(c json.RawMessage) bool {
	return len(c) > 0 && string(c) != "null"
}

func (l *Line) notified(method string, params json.RawMessage) {
	if method == "auth/status_update" {
		var status LoginStatus
		if json.Unmarshal(params, &status) == nil && status.State != "" {
			l.setLogin(status)
		}
		return
	}
	if method == "quota/status_update" {
		l.setQuota(params)
		return
	}
	if h := l.registry.sessionHandler(); h != nil {
		h.LineNotified(l, method, params)
	}
}

func (l *Line) asked(method string, params json.RawMessage) (any, *acp.Error) {
	if h := l.registry.sessionHandler(); h != nil {
		return h.LineAsked(l, method, params)
	}
	return nil, &acp.Error{Code: -32601, Message: "Method not found"}
}

// refreshLogin asks the line for its login status. ACP's auth/status is still unstable, so it's
// asked only of a line that advertises it.
func (l *Line) refreshLogin(ctx context.Context, conn *acp.Conn) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var status LoginStatus
	if err := conn.Call(ctx, "auth/status", nil, &status); err != nil || status.State == "" {
		return
	}
	l.setLogin(status)
}

func (l *Line) setLogin(status LoginStatus) {
	l.mu.Lock()
	changed := status.State != l.login.State || !bytes.Equal(status.Accounts, l.login.Accounts)
	l.login = status
	l.mu.Unlock()
	if changed {
		l.registry.log.Info("line login state", "lineId", l.manifest.ID, "state", status.State)
		l.registry.publish(l)
	}
}

// refreshQuota asks the line for its quota status. ACP's quota/status is still unstable, so it's
// asked only of a line that advertises it.
func (l *Line) refreshQuota(ctx context.Context, conn *acp.Conn) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var status json.RawMessage
	if err := conn.Call(ctx, "quota/status", nil, &status); err != nil {
		return
	}
	l.setQuota(status)
}

// setQuota keeps the line's latest quota status. A status that isn't a JSON object is ignored.
// Only whether it changed is logged, since a line's usage is the account's.
func (l *Line) setQuota(status json.RawMessage) {
	var compact bytes.Buffer
	if len(status) > 0 {
		var object map[string]json.RawMessage
		if json.Unmarshal(status, &object) != nil || object == nil || json.Compact(&compact, status) != nil {
			return
		}
	}
	l.mu.Lock()
	changed := !bytes.Equal(compact.Bytes(), l.quota)
	l.quota = slices.Clone(compact.Bytes())
	l.mu.Unlock()
	if changed {
		l.registry.log.Info("line quota changed", "lineId", l.manifest.ID, "reported", compact.Len() > 0)
		l.registry.publish(l)
	}
}

func (l *Line) setState(state State) {
	l.mu.Lock()
	l.state = state
	l.mu.Unlock()
	l.registry.publish(l)
}

// Call sends a request to the line. An ACP auth_required error marks the line logged out.
func (l *Line) Call(ctx context.Context, method string, params, result any) error {
	l.mu.Lock()
	conn := l.conn
	l.mu.Unlock()
	if conn == nil {
		return ErrUnavailable
	}
	err := conn.Call(ctx, method, params, result)
	if errors.Is(err, acp.ErrClosed) {
		return ErrUnavailable
	}
	var acpErr *acp.Error
	if errors.As(err, &acpErr) && acpErr.Code == acp.CodeAuthRequired {
		l.setLogin(LoginStatus{State: "unauthenticated"})
	}
	return err
}

// Notify sends a notification to the line.
func (l *Line) Notify(method string, params any) error {
	l.mu.Lock()
	conn := l.conn
	l.mu.Unlock()
	if conn == nil {
		return ErrUnavailable
	}
	return conn.Notify(method, params)
}

// loginCommand is the manifest's login command, ready to run, after checking the harness again.
func (l *Line) loginCommand(ctx context.Context) (login.Spec, error) {
	if l.manifest.Login == nil {
		return login.Spec{}, ErrNoLogin
	}
	env := l.registry.environment(ctx)
	var harness installedHarness
	if l.manifest.Harness != nil {
		var err error
		if harness, err = findHarness(ctx, l.manifest.Harness, env); err != nil {
			return login.Spec{}, err
		}
		if harness.fallbackDir != "" {
			env = appendPath(env, harness.fallbackDir)
		}
	}
	path, args, extra := l.manifest.expand(*l.manifest.Login, harness.path)
	home, _ := os.UserHomeDir()
	return login.Spec{Path: path, Args: args, Env: append(env, extra...), Dir: home}, nil
}

// loggedIn learns the login state again after a login succeeded. A line that reports its login
// is asked, and answers with an update once it has checked. One that doesn't goes back to
// unknown from unauthenticated, until a request fails with auth_required again.
func (l *Line) loggedIn(ctx context.Context) {
	l.mu.Lock()
	conn, reportsLogin := l.conn, l.reportsLogin
	l.mu.Unlock()
	if reportsLogin {
		if conn != nil {
			l.refreshLogin(ctx, conn)
		}
		return
	}
	l.setLogin(unknownLogin)
}
