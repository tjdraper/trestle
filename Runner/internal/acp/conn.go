// Package acp is the runner's side of the Agent Client Protocol, version 1: JSON-RPC 2.0 over a
// line's standard input and output, one message per line (§5 of the plan).
package acp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"sync"
)

// ProtocolVersion is the ACP version the runner speaks.
const ProtocolVersion = 1

// CodeAuthRequired is ACP's error for a request the harness needs a login for.
const CodeAuthRequired = -32000

// maxMessageSize bounds one message from a line. A tool's output can be large, but a line that
// sends more than this is broken, and reading it whole would only exhaust memory.
const maxMessageSize = 64 << 20

// ErrClosed is returned for a call on a connection whose line has stopped.
var ErrClosed = errors.New("acp: the connection closed")

// Error is a JSON-RPC error a line answered with.
type Error struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *Error) Error() string {
	return fmt.Sprintf("acp: error %d: %s", e.Code, e.Message)
}

// Handlers receive what the line sends the runner. OnNotification runs on the reading goroutine,
// so a session's notifications are handled in the order they came. OnRequest runs on a goroutine
// of its own, since a request such as a permission request can wait on a person.
type Handlers struct {
	OnNotification func(method string, params json.RawMessage)
	OnRequest      func(method string, params json.RawMessage) (any, *Error)
}

// Conn is one connection to a line.
type Conn struct {
	w        io.Writer
	r        io.Reader
	handlers Handlers

	writeMu sync.Mutex

	mu      sync.Mutex
	nextID  int64
	pending map[int64]chan reply
	closed  bool
}

type reply struct {
	result json.RawMessage
	err    *Error
}

type message struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *Error          `json:"error,omitempty"`
}

// NewConn makes a connection that reads from r and writes to w. Serve starts reading.
func NewConn(r io.Reader, w io.Writer, handlers Handlers) *Conn {
	return &Conn{r: r, w: w, handlers: handlers, pending: map[int64]chan reply{}}
}

// Serve reads messages until r ends or fails, then fails every call still waiting.
func (c *Conn) Serve() error {
	defer c.close()
	s := bufio.NewScanner(c.r)
	s.Buffer(make([]byte, 0, 64<<10), maxMessageSize)
	for s.Scan() {
		line := s.Bytes()
		if len(line) == 0 {
			continue
		}
		var m message
		if err := json.Unmarshal(line, &m); err != nil {
			return fmt.Errorf("acp: the line sent a message that isn't JSON: %w", err)
		}
		c.receive(m)
	}
	if err := s.Err(); err != nil {
		return fmt.Errorf("acp: reading from the line: %w", err)
	}
	return nil
}

func (c *Conn) receive(m message) {
	switch {
	case m.Method != "" && len(m.ID) > 0:
		go c.answer(m)
	case m.Method != "":
		if c.handlers.OnNotification != nil {
			c.handlers.OnNotification(m.Method, m.Params)
		}
	case len(m.ID) > 0:
		id, err := strconv.ParseInt(string(m.ID), 10, 64)
		if err != nil {
			return
		}
		c.mu.Lock()
		ch, ok := c.pending[id]
		delete(c.pending, id)
		c.mu.Unlock()
		if ok {
			ch <- reply{result: m.Result, err: m.Error}
		}
	}
}

func (c *Conn) answer(m message) {
	result, rpcErr := any(nil), &Error{Code: -32601, Message: "Method not found"}
	if c.handlers.OnRequest != nil {
		result, rpcErr = c.handlers.OnRequest(m.Method, m.Params)
	}
	if rpcErr != nil {
		_ = c.write(map[string]any{"jsonrpc": "2.0", "id": m.ID, "error": rpcErr})
		return
	}
	if result == nil {
		result = struct{}{}
	}
	_ = c.write(map[string]any{"jsonrpc": "2.0", "id": m.ID, "result": result})
}

// Call sends a request and decodes its result into result, which can be nil. An error the line
// answered with is an *Error.
func (c *Conn) Call(ctx context.Context, method string, params, result any) error {
	ch := make(chan reply, 1)
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return ErrClosed
	}
	c.nextID++
	id := c.nextID
	c.pending[id] = ch
	c.mu.Unlock()

	if params == nil {
		params = struct{}{}
	}
	if err := c.write(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}); err != nil {
		c.forget(id)
		return err
	}

	select {
	case r, ok := <-ch:
		if !ok {
			return ErrClosed
		}
		if r.err != nil {
			return r.err
		}
		if result == nil {
			return nil
		}
		if err := json.Unmarshal(r.result, result); err != nil {
			return fmt.Errorf("acp: decoding the answer to %s: %w", method, err)
		}
		return nil
	case <-ctx.Done():
		c.forget(id)
		return ctx.Err()
	}
}

// Notify sends a notification.
func (c *Conn) Notify(method string, params any) error {
	return c.write(map[string]any{"jsonrpc": "2.0", "method": method, "params": params})
}

func (c *Conn) forget(id int64) {
	c.mu.Lock()
	delete(c.pending, id)
	c.mu.Unlock()
}

func (c *Conn) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	for id, ch := range c.pending {
		close(ch)
		delete(c.pending, id)
	}
}

func (c *Conn) write(m any) error {
	body, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf("acp: encoding a message: %w", err)
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if _, err := c.w.Write(append(body, '\n')); err != nil {
		return fmt.Errorf("acp: writing to the line: %w", err)
	}
	return nil
}
