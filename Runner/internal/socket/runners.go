package socket

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/client"
	"github.com/tjdraper/trestle/Runner/internal/protocol"
	"github.com/tjdraper/trestle/Runner/internal/remote"
	"github.com/tjdraper/trestle/Runner/internal/store"
)

// isRunner is whether the connection is a runner acting as a device, which acts for agents with
// nobody at it (spec §5).
func (c *conn) isRunner() bool {
	return c.signedInDevice().Kind == "runner"
}

// refuseByPlace refuses a request the connection can't send from where it is: one kept to the
// Unix socket, over TLS, and one a runner acting as a device can't send. It reports whether it
// refused.
func (s *Server) refuseByPlace(c *conn, m request) bool {
	message, ok := protocol.LookUp(m.Method)
	switch {
	case !ok:
		return false
	case message.LocalOnly && c.address != "":
		c.fail(m.ID, -32600, "Only clients on the runner's own computer can reach the runners it paired with.", nil)
		return true
	case c.isRunner() && (message.NotForRunners || message.Person == protocol.NeedsPerson):
		s.log.Warn("refused a runner acting as a device", "method", m.Method)
		c.fail(m.ID, codeNeedsPerson, "A runner acting for another computer can't do this. It needs a person at a paired device.", nil)
		return true
	}
	return false
}

func (s *Server) allowsRunners() bool {
	return s.Settings != nil && s.Settings.Get().AllowRunners
}

// closeRunners closes every connection from a runner acting as a device, once runners aren't
// allowed to drive this one.
func (s *Server) closeRunners() {
	s.mu.Lock()
	var runners []*conn
	for c := range s.conns {
		if c.address != "" && c.isRunner() {
			runners = append(runners, c)
		}
	}
	s.mu.Unlock()
	for _, c := range runners {
		s.closeConn(c, "runnersNotAllowed")
	}
	if len(runners) > 0 {
		s.log.Info("closed runners' connections, since runners aren't allowed", "connections", len(runners))
	}
}

// answerRunners answers a request about the runners this runner paired with, and reports whether
// it was one (spec §12).
func (s *Server) answerRunners(c *conn, m request) bool {
	switch m.Method {
	case "runners/list", "runners/pair", "runners/forget", "runners/relay":
	default:
		return false
	}
	if s.Remote == nil {
		c.fail(m.ID, -32601, "The runner doesn't know this method.", nil)
		return true
	}
	var p struct {
		Code string `json:"code"`
		Name string `json:"name"`
	}
	if json.Unmarshal(m.Params, &p) != nil || m.Method == "runners/pair" && p.Code == "" || (m.Method == "runners/forget" || m.Method == "runners/relay") && p.Name == "" {
		c.fail(m.ID, -32602, m.Method+"'s parameters are missing or malformed.", nil)
		return true
	}
	switch m.Method {
	case "runners/list":
		c.inFlight.Go(func() {
			list, err := s.Remote.List(c.ctx)
			if err != nil {
				s.failRemote(c, m, err)
				return
			}
			runners := []map[string]any{}
			for _, r := range list {
				runners = append(runners, pairedRunnerInfo(r))
			}
			c.reply(m.ID, map[string]any{"runners": runners})
		})
	case "runners/pair":
		c.inFlight.Go(func() {
			r, err := s.Remote.Pair(c.ctx, p.Code)
			if err != nil {
				s.failRemote(c, m, err)
				return
			}
			c.reply(m.ID, map[string]any{"runner": pairedRunnerInfo(r)})
		})
	case "runners/forget":
		c.inFlight.Go(func() {
			if err := s.Remote.Forget(c.ctx, p.Name); err != nil {
				s.failRemote(c, m, err)
				return
			}
			c.reply(m.ID, struct{}{})
		})
	case "runners/relay":
		// Answered on the connection's own goroutine, which relays from then on.
		s.relay(c, m, p.Name)
	}
	return true
}

func (s *Server) failRemote(c *conn, m request, err error) {
	var e *client.Error
	switch {
	case errors.Is(err, remote.ErrNotFound):
		c.fail(m.ID, codeNotFound, "This runner hasn't paired with a runner of that name.", map[string]string{"kind": "runner"})
	case errors.As(err, &e):
		var data any
		if len(e.Data) > 0 {
			data = e.Data
		}
		c.fail(m.ID, e.Code, e.Message, data)
	default:
		s.log.Error("couldn't reach a paired runner", "method", m.Method, "error", err)
		c.fail(m.ID, -32603, "The runner failed.", nil)
	}
}

// relay connects to a paired runner for the client on c, and from then on passes every message
// between them unchanged, until either closes.
func (s *Server) relay(c *conn, m request, name string) {
	other, err := s.Remote.Connect(c.ctx, name)
	if err != nil {
		s.failRemote(c, m, err)
		return
	}
	c.reply(m.ID, map[string]any{"runner": other.Runner()})
	c.relay = other
	other.Forward(c.out.addWhenRoom)
	started := time.Now()
	go func() {
		select {
		case <-other.Done():
			_ = c.raw.Close()
		case <-c.ctx.Done():
			_ = other.Close()
		}
		s.log.Info("relay closed", "duration", time.Since(started).Round(time.Millisecond))
	}()
	s.log.Info("relaying a client to a paired runner")
}

func pairedRunnerInfo(r store.PairedRunner) map[string]any {
	return map[string]any{"name": r.Name, "addresses": r.Addresses, "pairedAt": timestamp(r.PairedAt)}
}
