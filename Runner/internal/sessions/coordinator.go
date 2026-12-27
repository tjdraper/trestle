// Package sessions runs the runner's sessions through their lines: starting, opening, and
// following them, sending prompts, relaying permission requests and forms to every client
// following, following a session a terminal holds, and closing idle ones (§6 of the plan,
// Protocol/spec.md §8–§10).
package sessions

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/acp"
	"github.com/tjdraper/trestle/Runner/internal/attachments"
	"github.com/tjdraper/trestle/Runner/internal/lines"
	"github.com/tjdraper/trestle/Runner/internal/settings"
	"github.com/tjdraper/trestle/Runner/internal/store"
)

// Follower is a connection that follows sessions.
type Follower interface {
	Notify(method string, params any)
	// Interactive is whether a person can answer at this connection, as its hello said.
	Interactive() bool
	// Name names the connection's device to the others, in answeredBy.
	Name() string
	// Pieces is whether the client has the feature `pieces`, so images are left out of what it gets.
	Pieces() bool
	// Behind is whether so much waits to be sent to it that live notifications should stop.
	Behind() bool
	// AfterSent calls sent, on another goroutine, once everything sent to it so far was written.
	AfterSent(sent func())
}

// Answer answers the request that started an operation. An operation calls it once, before any
// notification the request causes.
type Answer func(result any, err *Error)

// Error is a protocol error to answer a request with.
type Error struct {
	Code    int
	Message string
	Data    any
}

func (e *Error) Error() string { return e.Message }

// The protocol's error codes (Protocol/spec.md §14).
const (
	codeInvalidParams   = -32602
	codeInternal        = -32603
	codeNeedsPerson     = 1004
	codeRestarting      = 1006
	codeNotFound        = 1010
	codeSessionBusy     = 1011
	codeHeldByTerminal  = 1012
	codeAlreadyAnswered = 1013
	codeLineUnavailable = 1020
	codeHarnessMissing  = 1021
	codeHarnessTooOld   = 1022
	codeLoginRequired   = 1023
	codeLineError       = 1040
)

func invalid(message string) *Error {
	return &Error{Code: codeInvalidParams, Message: message}
}

func notFound(kind string) *Error {
	return &Error{Code: codeNotFound, Message: "There's no such " + kind + ".", Data: map[string]string{"kind": kind}}
}

var (
	errHeld        = &Error{Code: codeHeldByTerminal, Message: "A terminal has this session open."}
	errNeedsPerson = &Error{Code: codeNeedsPerson, Message: "A person has to choose this, at a client that can ask one."}
	errImported    = &Error{Code: codeInvalidParams, Message: "This session was imported, so it can only be read."}
	errInternal    = &Error{Code: codeInternal, Message: "The runner failed."}
)

// fromLine turns what a call to a line failed with into a protocol error.
func fromLine(lineID string, err error) *Error {
	var tooOld *lines.HarnessTooOldError
	var acpErr *acp.Error
	switch {
	case errors.Is(err, lines.ErrHarnessMissing):
		return &Error{Code: codeHarnessMissing, Message: "The line's harness isn't installed.", Data: map[string]string{"lineId": lineID}}
	case errors.As(err, &tooOld):
		return &Error{Code: codeHarnessTooOld, Message: "The line's harness is too old.", Data: map[string]string{"minimum": tooOld.Minimum, "found": tooOld.Found}}
	case errors.Is(err, lines.ErrUnavailable), errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return &Error{Code: codeLineUnavailable, Message: "The line is starting, restarting, or stopped."}
	case errors.As(err, &acpErr) && acpErr.Code == acp.CodeAuthRequired:
		return &Error{Code: codeLoginRequired, Message: "The line needs a login first.", Data: map[string]string{"lineId": lineID}}
	case errors.As(err, &acpErr) && acpErr.Code == acpResourceNotFound:
		return notFound("session")
	case errors.As(err, &acpErr):
		return &Error{Code: codeLineError, Message: "The line returned an error.", Data: map[string]any{"acp": acpErr}}
	default:
		return errInternal
	}
}

// acpResourceNotFound is ACP's error for a session the agent doesn't have.
const acpResourceNotFound = -32002

// reasonOf is the reason an ACP error's data gives, such as the Claude adapter's
// thread_active_writer.
func reasonOf(err error) string {
	var acpErr *acp.Error
	if !errors.As(err, &acpErr) {
		return ""
	}
	var data struct {
		Reason string `json:"reason"`
	}
	_ = json.Unmarshal(acpErr.Data, &data)
	return data.Reason
}

// Coordinator holds the runner's sessions.
type Coordinator struct {
	ctx      context.Context
	log      *slog.Logger
	lines    *lines.Registry
	store    *store.Store
	settings *settings.Keeper

	// pollEvery is how often a session followed outside its line is read again.
	pollEvery time.Duration
	// idleUnit is how long one of closeIdleSessionsAfter's units is.
	idleUnit time.Duration
	// heldLimit bounds the bytes of events held per session.
	heldLimit int

	// Everyone returns every connection, for a form outside any session. Set it before Serve.
	Everyone func() []Follower
	// Attachments keeps the files clients upload for prompts. Set it before Serve.
	Attachments *attachments.Keeper
	// OfferFolder is the empty folder where a session is opened to refresh what a line offers.
	// Without it, nothing is refreshed. Set it before any line starts.
	OfferFolder string
	// TurnEnded, when set, learns each time a turn ends, such as for the search index to index
	// what the turn added. Set it before Serve.
	TurnEnded func(sessionID string)
	// Tell, when set, learns when a session needs a person or finishes a turn. It's called while
	// the session is locked, so it mustn't block or call back. Set it before Serve.
	Tell func(News)

	wg sync.WaitGroup
	// restarting is set once the runner is restarting, after which no new turn starts.
	restarting atomic.Bool

	files fileListings

	// access is whether each project's folder can be listed, and accessEvery how often
	// WatchFolders checks again.
	access      *folderAccess
	accessEvery time.Duration

	mu          sync.Mutex
	sessions    map[string]*Session
	children    map[harnessKey]*Session
	requests    map[string]*request
	subscribers map[Follower]*subscription
	// offersTried is the harness version each line's offer was last refreshed for, and
	// refreshing the session each line has open to refresh it, which no client sees.
	offersTried map[*lines.Line]string
	refreshing  map[*lines.Line]*offerRefresh
	// importing holds the imports under way, by their IDs.
	importing map[string]store.Imported
	// keepingOffers lets one line's offer be stored at a time.
	keepingOffers sync.Mutex
}

type harnessKey struct {
	line *lines.Line
	id   string
}

// New makes a coordinator of the sessions of registry's lines, and has the lines send it what they
// say about sessions.
func New(ctx context.Context, registry *lines.Registry, db *store.Store, keeper *settings.Keeper, log *slog.Logger) *Coordinator {
	m := &Coordinator{
		ctx:         ctx,
		log:         log,
		lines:       registry,
		store:       db,
		settings:    keeper,
		pollEvery:   2 * time.Second,
		idleUnit:    time.Second,
		heldLimit:   64 << 20,
		sessions:    map[string]*Session{},
		children:    map[harnessKey]*Session{},
		requests:    map[string]*request{},
		subscribers: map[Follower]*subscription{},
		offersTried: map[*lines.Line]string{},
		refreshing:  map[*lines.Line]*offerRefresh{},
		importing:   map[string]store.Imported{},
	}
	if err := db.DropStagedImports(ctx); err != nil {
		log.Warn("couldn't drop unfinished imports", "error", err)
	}
	m.accessEvery = accessChecksEvery
	m.access = newFolderAccess(m.folderAccessChanged)
	m.restoreOffers()
	registry.HandleSessions(m)
	registry.Subscribe(m.lineChanged)
	return m
}

// Wait waits for the coordinator's background work to stop, once its context is cancelled.
func (m *Coordinator) Wait() {
	m.wg.Wait()
}

// session returns the line's session with the protocol's ID, such as claude:<harness ID>, making it
// when the runner hasn't had it yet. It refuses an imported session, which has no line.
func (m *Coordinator) session(id string) (*Session, *Error) {
	lineID, harnessID, ok := strings.Cut(id, ":")
	if strings.HasPrefix(lineID, lines.ImportedPrefix) {
		if _, e := m.anySession(m.ctx, id); e != nil {
			return nil, e
		}
		return nil, errImported
	}
	if !ok || harnessID == "" {
		return nil, notFound("session")
	}
	l := m.lines.Line(lineID)
	if l == nil {
		return nil, notFound("session")
	}
	return m.sessionOf(l, harnessID), nil
}

func (m *Coordinator) sessionOf(l *lines.Line, harnessID string) *Session {
	id := l.ID() + ":" + harnessID
	m.mu.Lock()
	defer m.mu.Unlock()
	if s := m.sessions[id]; s != nil {
		return s
	}
	s := &Session{
		m: m, id: id, line: l, lineID: l.ID(), harnessID: harnessID,
		state: StateClosed, followers: map[Follower]*following{}, pending: map[string]*request{},
	}
	m.sessions[id] = s
	return s
}

// existing returns the session the line's harness ID names, a subagent's included, and the
// subagent's ID when it's one.
func (m *Coordinator) existing(l *lines.Line, harnessID string) (*Session, string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s := m.sessions[l.ID()+":"+harnessID]; s != nil {
		return s, ""
	}
	if s := m.children[harnessKey{l, harnessID}]; s != nil {
		return s, harnessID
	}
	return nil, ""
}

func (m *Coordinator) forget(s *Session) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, s.id)
	for k, root := range m.children {
		if root == s {
			delete(m.children, k)
		}
	}
}

// ready starts the line when it isn't running, and waits up to a minute for it.
func (m *Coordinator) ready(ctx context.Context, l *lines.Line) *Error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if err := l.Ready(ctx); err != nil {
		return fromLine(l.ID(), err)
	}
	return nil
}

// LineNotified handles a notification a line sent about its sessions.
func (m *Coordinator) LineNotified(l *lines.Line, method string, params json.RawMessage) {
	if method == "elicitation/complete" {
		m.elicitationCompleted(l, params)
		return
	}
	if method != "session/update" {
		return
	}
	var n struct {
		SessionID string          `json:"sessionId"`
		Update    json.RawMessage `json:"update"`
	}
	if json.Unmarshal(params, &n) != nil {
		return
	}
	var kind struct {
		SessionUpdate string `json:"sessionUpdate"`
		SessionID     string `json:"sessionId"`
		// The Claude adapter announces a subagent this way instead of subagent_update to a client
		// it takes for JetBrains Air, as it takes the runner (spec §9).
		SubagentSessionID string `json:"subagentSessionId"`
	}
	_ = json.Unmarshal(n.Update, &kind)
	if m.refreshNotified(l, n.SessionID, kind.SessionUpdate, n.Update) {
		return
	}
	s, subagent := m.existing(l, n.SessionID)
	if s == nil {
		return
	}
	child := ""
	switch kind.SessionUpdate {
	case "subagent_update":
		child = kind.SessionID
	case "subagent_spawned":
		child = kind.SubagentSessionID
	}
	if child != "" {
		m.mu.Lock()
		m.children[harnessKey{l, child}] = s
		m.mu.Unlock()
	}
	if kind.SessionUpdate == "available_commands_update" && subagent == "" {
		m.offerCommands(l, n.Update)
	}
	s.updated(kind.SessionUpdate, n.Update, subagent)
}

// LineAsked handles a request a line sent about one of its sessions.
func (m *Coordinator) LineAsked(l *lines.Line, method string, params json.RawMessage) (any, *acp.Error) {
	switch method {
	case "session/request_permission":
		return m.permissionRequested(l, params)
	case "elicitation/create":
		return m.formRequested(l, params)
	default:
		return nil, &acp.Error{Code: -32601, Message: "Method not found"}
	}
}

// lineChanged learns when a line stops or starts again. A line that stopped closed every session
// it had open, so their turns and requests end. Once it runs again, the sessions someone follows
// are loaded again.
func (m *Coordinator) lineChanged(info lines.Info) {
	l := m.lines.Line(info.LineID)
	if l == nil {
		return
	}
	m.mu.Lock()
	var ofLine []*Session
	for _, s := range m.sessions {
		if s.line == l {
			ofLine = append(ofLine, s)
		}
	}
	m.mu.Unlock()
	for _, s := range ofLine {
		if info.State == lines.StateRunning {
			if s.needsReload() {
				m.wg.Go(func() { m.reload(s, "lineRestarted") })
			}
		} else {
			s.lineStopped()
		}
	}
	m.refreshOfferIfStale(l, info)
}

func randomID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func now() string {
	return time.Now().UTC().Format(time.RFC3339)
}
