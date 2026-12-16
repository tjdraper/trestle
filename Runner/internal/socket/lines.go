package socket

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/tjdraper/trestle/Runner/internal/lines"
	"github.com/tjdraper/trestle/Runner/internal/login"
)

// The protocol's error codes for lines (Protocol/spec.md §14).
const (
	codeNotFound       = 1010
	codeHarnessMissing = 1021
	codeHarnessTooOld  = 1022
	codeUpdateFailed   = 1025
)

func (s *Server) updateHarness(c *conn, m request) {
	var params struct {
		LineID   string `json:"lineId"`
		ByPerson bool   `json:"byPerson"`
	}
	if json.Unmarshal(m.Params, &params) != nil || params.LineID == "" {
		c.fail(m.ID, -32602, "line/harness/update needs lineId.", nil)
		return
	}
	if !params.ByPerson || !c.Interactive() {
		s.log.Warn("refused a harness update without a person", "lineId", params.LineID)
		c.fail(m.ID, codeNeedsPerson, "Only a person can update a harness.", nil)
		return
	}
	if s.Lines == nil {
		c.fail(m.ID, codeNotFound, "The runner has no such line.", map[string]string{"kind": "line"})
		return
	}
	c.inFlight.Go(func() {
		// An updater stopped partway could leave the harness broken, so a client that goes away
		// doesn't stop it. Its own time limit still does.
		harness, err := s.Lines.UpdateHarness(context.WithoutCancel(c.ctx), params.LineID)
		var failed *lines.UpdateFailedError
		switch {
		case errors.Is(err, lines.ErrNotFound):
			c.fail(m.ID, codeNotFound, "The runner has no such line.", map[string]string{"kind": "line"})
		case errors.Is(err, lines.ErrNoUpdate):
			c.fail(m.ID, -32602, "This line's harness has no update command.", nil)
		case errors.Is(err, lines.ErrHarnessMissing):
			c.fail(m.ID, codeHarnessMissing, "The line's harness isn't installed.", map[string]string{"lineId": params.LineID})
		case errors.As(err, &failed):
			c.fail(m.ID, codeUpdateFailed, "The harness's update didn't finish.", map[string]string{"output": failed.Output})
		case err != nil:
			c.fail(m.ID, -32603, "The runner couldn't update the harness.", nil)
		default:
			c.reply(m.ID, map[string]any{"harness": harness})
		}
	})
}

// relayedLogin is a login and the one connection it's relayed to.
type relayedLogin struct {
	login *lines.Login
	conn  *conn
}

func (s *Server) listLines(c *conn, m request) {
	if s.Lines == nil {
		c.reply(m.ID, map[string]any{"lines": []lines.Info{}})
		return
	}
	s.Lines.List(func(infos []lines.Info) {
		c.reply(m.ID, map[string]any{"lines": infos})
	})
}

func (s *Server) startLogin(c *conn, m request) {
	var params struct {
		LineID string `json:"lineId"`
	}
	if json.Unmarshal(m.Params, &params) != nil || params.LineID == "" {
		c.fail(m.ID, -32602, "line/login/start needs lineId.", nil)
		return
	}
	var lg *lines.Login
	err := lines.ErrNotFound
	if s.Lines != nil {
		lg, err = s.Lines.StartLogin(params.LineID)
	}
	var tooOld *lines.HarnessTooOldError
	switch {
	case errors.Is(err, lines.ErrNotFound):
		c.fail(m.ID, codeNotFound, "The runner has no such line.", map[string]string{"kind": "line"})
		return
	case errors.Is(err, lines.ErrHarnessMissing):
		c.fail(m.ID, codeHarnessMissing, "The line's harness isn't installed.", map[string]string{"lineId": params.LineID})
		return
	case errors.As(err, &tooOld):
		c.fail(m.ID, codeHarnessTooOld, "The line's harness is too old.", map[string]string{"minimum": tooOld.Minimum, "found": tooOld.Found})
		return
	case errors.Is(err, lines.ErrNoLogin):
		c.fail(m.ID, -32602, "This line has no login command.", nil)
		return
	case err != nil:
		s.log.Warn("couldn't start a login", "lineId", params.LineID)
		c.fail(m.ID, -32603, "The runner couldn't start the login.", nil)
		return
	}

	s.mu.Lock()
	s.logins[lg.ID] = &relayedLogin{login: lg, conn: c}
	s.mu.Unlock()
	c.reply(m.ID, map[string]string{"loginId": lg.ID})

	s.wg.Go(func() {
		outcome := lg.Run(func(p login.Prompt) {
			c.notify("line/login/prompt", struct {
				LoginID string `json:"loginId"`
				login.Prompt
			}{lg.ID, p})
		})
		s.mu.Lock()
		delete(s.logins, lg.ID)
		s.mu.Unlock()
		finished := map[string]any{"loginId": lg.ID, "outcome": outcome.String()}
		if outcome == login.Failed {
			finished["error"] = map[string]any{"code": 1024, "message": "Logging in failed."}
		}
		c.notify("line/login/finished", finished)
	})
}

// relayedTo returns the login with the ID in m's parameters, when it's relayed to c. Another
// connection's login is as good as missing, so one device can't type into another's.
func (s *Server) relayedTo(c *conn, m request, params any) *lines.Login {
	var id struct {
		LoginID string `json:"loginId"`
	}
	if json.Unmarshal(m.Params, &id) != nil || json.Unmarshal(m.Params, params) != nil || id.LoginID == "" {
		c.fail(m.ID, -32602, m.Method+" needs loginId.", nil)
		return nil
	}
	s.mu.Lock()
	rl := s.logins[id.LoginID]
	s.mu.Unlock()
	if rl == nil || rl.conn != c {
		c.fail(m.ID, codeNotFound, "There's no such login running.", map[string]string{"kind": "login"})
		return nil
	}
	return rl.login
}

func (s *Server) loginInput(c *conn, m request) {
	var params struct {
		Text *string `json:"text"`
	}
	lg := s.relayedTo(c, m, &params)
	if lg == nil {
		return
	}
	if params.Text == nil {
		c.fail(m.ID, -32602, "line/login/input needs text.", nil)
		return
	}
	switch err := lg.Input(*params.Text); {
	case errors.Is(err, login.ErrBadInput):
		c.fail(m.ID, -32602, "The text must be one line of at most 4 KiB, without control characters.", nil)
	case err != nil:
		c.fail(m.ID, codeNotFound, "There's no such login running.", map[string]string{"kind": "login"})
	default:
		c.reply(m.ID, struct{}{})
	}
}

func (s *Server) cancelLogin(c *conn, m request) {
	lg := s.relayedTo(c, m, &struct{}{})
	if lg == nil {
		return
	}
	c.reply(m.ID, struct{}{})
	lg.Cancel()
}

// cancelLoginsOf cancels the logins relayed to c, which can no longer answer them.
func (s *Server) cancelLoginsOf(c *conn) {
	s.mu.Lock()
	var mine []*lines.Login
	for _, rl := range s.logins {
		if rl.conn == c {
			mine = append(mine, rl.login)
		}
	}
	s.mu.Unlock()
	for _, lg := range mine {
		lg.Cancel()
	}
}
