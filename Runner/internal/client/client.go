// Package client is a Go client of the Trestle protocol (Protocol/spec.md), which the CLI and the
// TUI use to reach a runner, the same as any other client.
package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"

	"github.com/tjdraper/trestle/Runner/internal/protocol"
)

// Hello is what the client says about itself when it connects (spec §3).
type Hello struct {
	Name     string
	Version  string
	Platform string
	// Interactive is false when no person can answer at this client.
	Interactive bool
}

// Runner names the runner a client connected to.
type Runner struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// Error is a protocol error a runner answered with (spec §14), or one the client refuses with
// itself, such as needsPerson without a terminal.
type Error struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *Error) Error() string { return e.Message }

// Notification is a message the runner sent without being asked.
type Notification struct {
	Method string
	Params json.RawMessage
}

// ErrClosed is returned once the connection has closed.
var ErrClosed = errors.New("client: the connection closed")

// Client is one connection to a runner.
type Client struct {
	conn   net.Conn
	runner Runner

	writeMu sync.Mutex

	mu      sync.Mutex
	nextID  int
	calls   map[string]chan response
	queue   []Notification
	queued  chan struct{}
	readErr error
}

type response struct {
	Result json.RawMessage `json:"result"`
	Error  *Error          `json:"error"`
}

// Dial connects to the runner's Unix socket and says hello.
func Dial(ctx context.Context, socketPath string, hello Hello) (*Client, error) {
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", socketPath)
	if err != nil {
		return nil, fmt.Errorf("client: connecting to the runner: %w", err)
	}
	c := &Client{conn: conn, calls: map[string]chan response{}, queued: make(chan struct{}, 1)}
	go c.read()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	var answer struct {
		ProtocolVersion int    `json:"protocolVersion"`
		Runner          Runner `json:"runner"`
	}
	err = c.Call(ctx, "hello", map[string]any{
		"protocolVersion": 1,
		"features":        []string{},
		"client":          map[string]string{"name": hello.Name, "version": hello.Version, "platform": hello.Platform},
		"interactive":     hello.Interactive,
	}, &answer)
	if err == nil && answer.ProtocolVersion != 1 {
		err = fmt.Errorf("client: the runner answered protocol version %d, and this client speaks only 1", answer.ProtocolVersion)
	}
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	c.runner = answer.Runner
	return c, nil
}

// Runner names the runner, from its answer to hello.
func (c *Client) Runner() Runner { return c.runner }

// Close closes the connection.
func (c *Client) Close() error { return c.conn.Close() }

// Call sends a request and waits for its answer, which it decodes into result unless result is
// nil. A runner's error comes back as *Error.
func (c *Client) Call(ctx context.Context, method string, params, result any) error {
	c.mu.Lock()
	if c.readErr != nil {
		c.mu.Unlock()
		return ErrClosed
	}
	c.nextID++
	id := strconv.Itoa(c.nextID)
	answered := make(chan response, 1)
	c.calls[id] = answered
	c.mu.Unlock()

	if params == nil {
		params = struct{}{}
	}
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(id), "method": method, "params": params})
	if err != nil {
		return fmt.Errorf("client: encoding %s: %w", method, err)
	}
	c.writeMu.Lock()
	err = protocol.WriteMessage(c.conn, body)
	c.writeMu.Unlock()
	if err != nil {
		return ErrClosed
	}

	select {
	case r, ok := <-answered:
		switch {
		case !ok:
			return ErrClosed
		case r.Error != nil:
			return r.Error
		case result != nil:
			if err := json.Unmarshal(r.Result, result); err != nil {
				return fmt.Errorf("client: decoding the answer to %s: %w", method, err)
			}
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Next returns the next notification, in the order the runner sent it. It returns ErrClosed once
// the connection has closed and every notification before that has been returned.
func (c *Client) Next(ctx context.Context) (Notification, error) {
	for {
		c.mu.Lock()
		if len(c.queue) > 0 {
			n := c.queue[0]
			c.queue = c.queue[1:]
			c.mu.Unlock()
			return n, nil
		}
		closed := c.readErr != nil
		c.mu.Unlock()
		if closed {
			return Notification{}, ErrClosed
		}
		select {
		case <-c.queued:
		case <-ctx.Done():
			return Notification{}, ctx.Err()
		}
	}
}

// read reads every message until the connection closes. Notifications queue without limit, so a
// long replay never holds up the answer to a call.
func (c *Client) read() {
	var err error
	for {
		var body []byte
		body, err = protocol.ReadMessage(c.conn, protocol.MaxMessageSize)
		if err != nil {
			break
		}
		var m struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
			response
		}
		if err = json.Unmarshal(body, &m); err != nil {
			break
		}
		c.mu.Lock()
		if len(m.ID) > 0 && m.Method == "" {
			if answered := c.calls[string(m.ID)]; answered != nil {
				delete(c.calls, string(m.ID))
				answered <- m.response
			}
		} else if m.Method != "" {
			c.queue = append(c.queue, Notification{Method: m.Method, Params: m.Params})
		}
		c.mu.Unlock()
		c.signal()
	}

	c.mu.Lock()
	c.readErr = err
	for id, answered := range c.calls {
		close(answered)
		delete(c.calls, id)
	}
	c.mu.Unlock()
	c.signal()
	_ = c.conn.Close()
}

func (c *Client) signal() {
	select {
	case c.queued <- struct{}{}:
	default:
	}
}
