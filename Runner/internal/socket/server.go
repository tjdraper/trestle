// Package socket is the runner's Unix socket, which clients on its own computer connect to
// (Protocol/spec.md §2 and §3).
package socket

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/attachments"
	"github.com/tjdraper/trestle/Runner/internal/lines"
	"github.com/tjdraper/trestle/Runner/internal/protocol"
	"github.com/tjdraper/trestle/Runner/internal/search"
	"github.com/tjdraper/trestle/Runner/internal/sessions"
	"github.com/tjdraper/trestle/Runner/internal/settings"
)

// protocolVersion is the one major version of the protocol this runner speaks.
const protocolVersion = 1

// Runner describes the runner to clients, in hello's and runner/status's answers.
type Runner struct {
	Name    string
	Version string
	OS      string
	Arch    string
}

// Server answers clients on the runner's Unix socket.
type Server struct {
	runner Runner
	log    *slog.Logger
	// Lines are the runner's lines. Set it before Serve.
	Lines *lines.Registry
	// Sessions are the runner's sessions, and Settings its settings. Set them before Serve.
	Sessions *sessions.Coordinator
	Settings *settings.Keeper
	// Search is the runner's search index. Set it before Serve.
	Search *search.Index
	// Attachments keeps uploaded files. Set it before Serve.
	Attachments *attachments.Keeper
	// uid is the only user whose connections are served: the runner's own.
	uid int

	mu       sync.Mutex
	conns    map[*conn]struct{}
	logins   map[string]*relayedLogin
	stopping bool
	wg       sync.WaitGroup
}

// NewServer makes a server that serves only connections from the runner's own user.
func NewServer(runner Runner, log *slog.Logger) *Server {
	return &Server{runner: runner, log: log, uid: os.Getuid(), conns: map[*conn]struct{}{}, logins: map[string]*relayedLogin{}}
}

// followers returns every connection that has said hello.
func (s *Server) followers() []sessions.Follower {
	s.mu.Lock()
	defer s.mu.Unlock()
	var fs []sessions.Follower
	for c := range s.conns {
		if c.ready.Load() {
			fs = append(fs, c)
		}
	}
	return fs
}

// broadcast sends a notification to every connection that has said hello.
func (s *Server) broadcast(method string, params any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.conns {
		if c.ready.Load() {
			c.notify(method, params)
		}
	}
}

// Listen creates the socket at path, which only its user can open. The caller removes any socket
// a runner that stopped left behind first.
func Listen(path string) (*net.UnixListener, error) {
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, fmt.Errorf("socket: listening: %w", err)
	}
	// The data directory is already private to the user. This keeps the socket private as well
	// if the directory's mode is ever loosened.
	if err := os.Chmod(path, 0o600); err != nil {
		_ = l.Close()
		return nil, fmt.Errorf("socket: restricting the socket: %w", err)
	}
	return l, nil
}

// Serve accepts connections until ctx is cancelled, then tells each client the runner is
// stopping, closes them, and returns once every connection has finished.
func (s *Server) Serve(ctx context.Context, l *net.UnixListener) error {
	stop := context.AfterFunc(ctx, func() { _ = l.Close() })
	defer stop()
	if s.Lines != nil {
		s.Lines.Subscribe(func(line lines.Info) {
			s.broadcast("line/changed", map[string]any{"line": line})
		})
	}
	if s.Sessions != nil {
		s.Sessions.Everyone = s.followers
	}

	for {
		c, err := l.AcceptUnix()
		if err != nil {
			if ctx.Err() != nil {
				s.closeAll()
				s.wg.Wait()
				return nil
			}
			return fmt.Errorf("socket: accepting a connection: %w", err)
		}
		s.wg.Go(func() { s.serve(c) })
	}
}

func (s *Server) closeAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopping = true
	for c := range s.conns {
		// A client that stopped reading would otherwise hold up stopping the runner.
		_ = c.raw.SetWriteDeadline(time.Now().Add(time.Second))
		c.notify("connection/closing", map[string]string{"reason": "runnerStopping"})
		_ = c.raw.Close()
	}
}

func (s *Server) serve(raw *net.UnixConn) {
	started := time.Now()
	defer func() { _ = raw.Close() }()

	uid, err := peerUID(raw)
	if err != nil {
		s.log.Warn("refused a connection whose user couldn't be read")
		return
	}
	if uid != s.uid {
		s.log.Warn("refused a connection from another user", "uid", uid)
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := &conn{raw: raw, ctx: ctx}
	s.mu.Lock()
	if s.stopping {
		s.mu.Unlock()
		return
	}
	s.conns[c] = struct{}{}
	open := len(s.conns)
	s.mu.Unlock()
	s.log.Info("connection opened", "open", open)

	ended := s.converse(c)

	s.mu.Lock()
	delete(s.conns, c)
	s.mu.Unlock()
	s.cancelLoginsOf(c)
	// Requests still being answered can make c follow a session, so it stops following only
	// once they're done.
	cancel()
	c.inFlight.Wait()
	if s.Sessions != nil {
		s.Sessions.Disconnected(c)
	}
	s.log.Info("connection closed", "reason", ended, "requests", c.requests, "duration", time.Since(started).Round(time.Millisecond))
}

// converse reads and answers messages until the connection ends, and returns why it ended.
func (s *Server) converse(c *conn) string {
	for {
		body, err := protocol.ReadMessage(c.raw, protocol.MaxMessageSize)
		switch {
		case errors.Is(err, io.EOF), errors.Is(err, net.ErrClosed):
			return "closed"
		case errors.Is(err, protocol.ErrEmptyMessage), errors.Is(err, protocol.ErrMessageTooLarge):
			return "badLength"
		case err != nil:
			return "readFailed"
		}

		var m request
		if body[0] != '{' || json.Unmarshal(body, &m) != nil {
			return "notJSON"
		}
		if !c.saidHello && m.Method != "hello" {
			return "noHello"
		}
		if len(m.ID) == 0 {
			// The client sends only requests, and unknown notifications are ignored (§1).
			continue
		}
		c.requests++
		if !s.answer(c, m) {
			return "unsupportedVersion"
		}
	}
}

// answer answers one request, and returns false when the connection has to close after it.
func (s *Server) answer(c *conn, m request) bool {
	switch m.Method {
	case "":
		c.fail(m.ID, -32600, "The message isn't a valid request.", nil)
	case "hello":
		if c.saidHello {
			c.fail(m.ID, -32600, "This connection already said hello.", nil)
			return true
		}
		return s.hello(c, m)
	case "health", "ping":
		c.reply(m.ID, struct{}{})
	case "runner/status":
		c.reply(m.ID, map[string]any{"runner": map[string]string{
			"name": s.runner.Name, "version": s.runner.Version, "os": s.runner.OS, "arch": s.runner.Arch,
		}})
	case "lines/list":
		s.listLines(c, m)
	case "line/login/start":
		s.startLogin(c, m)
	case "line/login/input":
		s.loginInput(c, m)
	case "line/login/cancel":
		s.cancelLogin(c, m)
	default:
		if s.answerAttachments(c, m) || s.answerSessions(c, m) {
			return true
		}
		c.fail(m.ID, -32601, "The runner doesn't know this method.", nil)
	}
	return true
}

func (s *Server) hello(c *conn, m request) bool {
	var params struct {
		ProtocolVersion *int `json:"protocolVersion"`
		Interactive     bool `json:"interactive"`
		Client          struct {
			Name     string `json:"name"`
			Platform string `json:"platform"`
		} `json:"client"`
	}
	if err := json.Unmarshal(m.Params, &params); err != nil || params.ProtocolVersion == nil {
		c.fail(m.ID, -32602, "hello needs protocolVersion.", nil)
		return true
	}
	if *params.ProtocolVersion < protocolVersion {
		s.log.Info("refused a client speaking an older protocol", "clientVersion", *params.ProtocolVersion)
		c.fail(m.ID, 1000, "The runner is newer than this client. Update the client.",
			map[string]any{"supported": []int{protocolVersion, protocolVersion}})
		return false
	}
	c.saidHello = true
	c.interactive = params.Interactive
	c.name = strings.TrimSpace(params.Client.Name + " on " + params.Client.Platform)
	defer c.ready.Store(true)
	c.reply(m.ID, map[string]any{
		"protocolVersion": protocolVersion,
		"features":        []string{},
		"signedIn":        true,
		"runner":          map[string]string{"name": s.runner.Name, "version": s.runner.Version},
	})
	return true
}

type request struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type conn struct {
	raw *net.UnixConn
	// ctx is cancelled once the connection has closed.
	ctx context.Context
	// inFlight counts the requests being answered on goroutines of their own.
	inFlight sync.WaitGroup

	// Set by hello, before any request that reads them is answered.
	interactive bool
	name        string

	// Only the connection's own goroutine reads these.
	saidHello bool
	requests  int

	// ready is set once hello is answered, so notifications from other goroutines come after it.
	ready atomic.Bool

	// writeMu keeps a notification sent while stopping from interleaving with a response.
	writeMu sync.Mutex
}

func (c *conn) reply(id json.RawMessage, result any) {
	c.write(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
}

func (c *conn) fail(id json.RawMessage, code int, message string, data any) {
	e := map[string]any{"code": code, "message": message}
	if data != nil {
		e["data"] = data
	}
	c.write(map[string]any{"jsonrpc": "2.0", "id": id, "error": e})
}

// Notify sends a notification, for the sessions the connection follows.
func (c *conn) Notify(method string, params any) {
	c.notify(method, params)
}

// Interactive is whether a person can answer at this connection, as its hello said.
func (c *conn) Interactive() bool { return c.interactive }

// Name names the connection's client to other devices.
func (c *conn) Name() string { return c.name }

func (c *conn) notify(method string, params any) {
	c.write(map[string]any{"jsonrpc": "2.0", "method": method, "params": params})
}

// write sends one message. A failed write shows up as a failed read on the connection's next
// message, which ends it, so the error isn't handled here.
func (c *conn) write(message any) {
	body, err := json.Marshal(message)
	if err != nil {
		return
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_ = protocol.WriteMessage(c.raw, body)
}
