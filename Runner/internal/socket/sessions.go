package socket

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/tjdraper/trestle/Runner/internal/search"
	"github.com/tjdraper/trestle/Runner/internal/sessions"
	"github.com/tjdraper/trestle/Runner/internal/settings"
)

// answerSessions answers a request about projects, sessions, or settings, and reports whether it
// was one. A session's requests can wait on its line, so each is answered on a goroutine of its
// own and the connection keeps reading.
func (s *Server) answerSessions(c *conn, m request) bool {
	switch m.Method {
	case "settings/get", "settings/update":
		s.answerSettings(c, m)
		return true
	}
	handle := s.sessionHandler(m.Method)
	if handle == nil {
		return false
	}
	if s.Sessions == nil {
		c.fail(m.ID, -32601, "The runner doesn't know this method.", nil)
		return true
	}
	answered := false
	answer := func(result any, err *sessions.Error) {
		answered = true
		if err != nil {
			c.fail(m.ID, err.Code, err.Message, err.Data)
			return
		}
		c.reply(m.ID, result)
	}
	c.inFlight.Go(func() {
		if !handle(c.ctx, c, m, answer) {
			answer(nil, &sessions.Error{Code: -32602, Message: m.Method + "'s parameters are missing or malformed."})
		}
		if !answered {
			answer(nil, &sessions.Error{Code: -32603, Message: "The runner failed."})
		}
	})
	return true
}

// sessionHandler handles one request, and returns false for parameters it can't decode.
type sessionHandler func(ctx context.Context, c *conn, m request, answer sessions.Answer) bool

func decode[T any](m request, required func(T) bool, use func(T)) bool {
	var p T
	if json.Unmarshal(m.Params, &p) != nil || !required(p) {
		return false
	}
	use(p)
	return true
}

type idParams struct {
	SessionID string `json:"sessionId"`
}

func hasSession(p idParams) bool { return p.SessionID != "" }

func (s *Server) sessionHandler(method string) sessionHandler {
	sm := s.Sessions
	switch method {
	case "projects/list":
		return func(ctx context.Context, _ *conn, _ request, answer sessions.Answer) bool {
			sm.Projects(ctx, answer)
			return true
		}
	case "projects/add":
		return func(ctx context.Context, _ *conn, m request, answer sessions.Answer) bool {
			type params struct {
				Path string `json:"path"`
			}
			return decode(m, func(p params) bool { return p.Path != "" }, func(p params) { sm.AddProject(ctx, p.Path, answer) })
		}
	case "files/browse":
		return func(_ context.Context, _ *conn, m request, answer sessions.Answer) bool {
			type params struct {
				Path string `json:"path"`
			}
			return decode(m, func(params) bool { return true }, func(p params) { sessions.Browse(p.Path, answer) })
		}
	case "files/search":
		return func(ctx context.Context, _ *conn, m request, answer sessions.Answer) bool {
			type params struct {
				Path  string `json:"path"`
				Query string `json:"query"`
			}
			return decode(m, func(p params) bool { return p.Path != "" }, func(p params) { sm.SearchFiles(ctx, p.Path, p.Query, answer) })
		}
	case "projects/remove":
		return func(ctx context.Context, _ *conn, m request, answer sessions.Answer) bool {
			type params struct {
				ProjectID string `json:"projectId"`
			}
			return decode(m, func(p params) bool { return p.ProjectID != "" }, func(p params) { sm.RemoveProject(ctx, p.ProjectID, answer) })
		}
	case "projects/organize":
		return func(ctx context.Context, _ *conn, m request, answer sessions.Answer) bool {
			type params struct {
				ProjectID string `json:"projectId"`
				Favorite  *bool  `json:"favorite"`
			}
			return decode(m, func(p params) bool { return p.ProjectID != "" && p.Favorite != nil },
				func(p params) { sm.OrganizeProject(ctx, p.ProjectID, *p.Favorite, answer) })
		}
	case "projects/orderFavorites":
		return func(ctx context.Context, _ *conn, m request, answer sessions.Answer) bool {
			type params struct {
				ProjectIDs []string `json:"projectIds"`
			}
			return decode(m, func(p params) bool { return p.ProjectIDs != nil }, func(p params) { sm.OrderFavorites(ctx, p.ProjectIDs, answer) })
		}
	case "sessions/list":
		return func(ctx context.Context, c *conn, m request, answer sessions.Answer) bool {
			return decode(m, func(sessions.ListParams) bool { return true }, func(p sessions.ListParams) { sm.List(ctx, c, p, answer) })
		}
	case "sessions/search":
		if s.Search == nil {
			return nil
		}
		return func(ctx context.Context, _ *conn, m request, answer sessions.Answer) bool {
			return decode(m, func(search.Params) bool { return true }, func(p search.Params) { s.Search.Search(ctx, p, answer) })
		}
	case "imports/list":
		return func(ctx context.Context, _ *conn, m request, answer sessions.Answer) bool {
			type params struct {
				Source string `json:"source"`
			}
			return decode(m, func(p params) bool { return p.Source != "" }, func(p params) { sm.ListImports(ctx, p.Source, answer) })
		}
	case "import/start":
		// The import lives as long as its connection, so it gets that context.
		return func(_ context.Context, c *conn, m request, answer sessions.Answer) bool {
			return decode(m, func(sessions.ImportParams) bool { return true }, func(p sessions.ImportParams) { sm.StartImport(c.ctx, p, answer) })
		}
	case "import/append":
		return func(ctx context.Context, _ *conn, m request, answer sessions.Answer) bool {
			return decode(m, func(p sessions.AppendParams) bool { return p.ImportID != "" }, func(p sessions.AppendParams) { sm.AppendImport(ctx, p, answer) })
		}
	case "import/finish":
		return func(ctx context.Context, _ *conn, m request, answer sessions.Answer) bool {
			return decode(m, func(p sessions.FinishParams) bool { return p.ImportID != "" }, func(p sessions.FinishParams) { sm.FinishImport(ctx, p, answer) })
		}
	case "sessionFolders/list":
		return func(ctx context.Context, _ *conn, _ request, answer sessions.Answer) bool {
			sm.Folders(ctx, answer)
			return true
		}
	case "sessionFolders/save":
		return func(ctx context.Context, _ *conn, m request, answer sessions.Answer) bool {
			type params struct {
				FolderID string `json:"folderId"`
				Name     string `json:"name"`
			}
			return decode(m, func(params) bool { return true }, func(p params) { sm.SaveFolder(ctx, p.FolderID, p.Name, answer) })
		}
	case "sessionFolders/delete":
		return func(ctx context.Context, _ *conn, m request, answer sessions.Answer) bool {
			type params struct {
				FolderID string `json:"folderId"`
			}
			return decode(m, func(p params) bool { return p.FolderID != "" }, func(p params) { sm.DeleteFolder(ctx, p.FolderID, answer) })
		}
	case "session/organize":
		return func(ctx context.Context, _ *conn, m request, answer sessions.Answer) bool {
			return decode(m, func(p sessions.OrganizeParams) bool { return p.SessionID != "" },
				func(p sessions.OrganizeParams) { sm.Organize(ctx, p, answer) })
		}
	case "session/new":
		return func(ctx context.Context, c *conn, m request, answer sessions.Answer) bool {
			type params struct {
				LineID string `json:"lineId"`
				Cwd    string `json:"cwd"`
			}
			return decode(m, func(p params) bool { return p.LineID != "" && p.Cwd != "" }, func(p params) { sm.New(ctx, c, p.LineID, p.Cwd, answer) })
		}
	case "session/open":
		return func(ctx context.Context, c *conn, m request, answer sessions.Answer) bool {
			return decode(m, func(p sessions.OpenParams) bool { return p.SessionID != "" }, func(p sessions.OpenParams) { sm.Open(ctx, c, p, answer) })
		}
	case "session/earlier", "session/part":
		piece := sm.Earlier
		if method == "session/part" {
			piece = sm.Part
		}
		return func(_ context.Context, c *conn, m request, answer sessions.Answer) bool {
			return decode(m, func(p sessions.PieceParams) bool { return p.SessionID != "" && p.Before != "" && p.Limit > 0 },
				func(p sessions.PieceParams) { piece(c, p, answer) })
		}
	case "session/image":
		return func(_ context.Context, c *conn, m request, answer sessions.Answer) bool {
			return decode(m, func(p sessions.ImageParams) bool { return p.SessionID != "" && p.ImageID != "" && p.Limit > 0 },
				func(p sessions.ImageParams) { sm.Image(c, p, answer) })
		}
	case "session/unfollow":
		return func(_ context.Context, c *conn, m request, answer sessions.Answer) bool {
			return decode(m, hasSession, func(p idParams) {
				sm.Unfollow(c, p.SessionID)
				answer(struct{}{}, nil)
			})
		}
	case "session/setReading":
		return func(ctx context.Context, c *conn, m request, answer sessions.Answer) bool {
			type params struct {
				SessionID string `json:"sessionId"`
				Reading   *bool  `json:"reading"`
			}
			return decode(m, func(p params) bool { return p.SessionID != "" && p.Reading != nil },
				func(p params) { sm.SetReading(ctx, c, p.SessionID, *p.Reading, answer) })
		}
	case "session/prompt":
		return func(ctx context.Context, c *conn, m request, answer sessions.Answer) bool {
			return decode(m, func(p sessions.PromptParams) bool { return p.SessionID != "" }, func(p sessions.PromptParams) { sm.Prompt(ctx, c, p, answer) })
		}
	case "session/cancel":
		return func(ctx context.Context, _ *conn, m request, answer sessions.Answer) bool {
			return decode(m, hasSession, func(p idParams) { sm.Cancel(ctx, p.SessionID, answer) })
		}
	case "session/setMode":
		return func(ctx context.Context, c *conn, m request, answer sessions.Answer) bool {
			return decode(m, func(p sessions.SetModeParams) bool { return p.SessionID != "" }, func(p sessions.SetModeParams) { sm.SetMode(ctx, c, p, answer) })
		}
	case "session/setOption":
		return func(ctx context.Context, c *conn, m request, answer sessions.Answer) bool {
			return decode(m, func(p sessions.SetModeParams) bool { return p.SessionID != "" }, func(p sessions.SetModeParams) { sm.SetOption(ctx, c, p, answer) })
		}
	case "session/setTitle":
		return func(ctx context.Context, _ *conn, m request, answer sessions.Answer) bool {
			type params struct {
				SessionID string `json:"sessionId"`
				Title     string `json:"title"`
			}
			return decode(m, func(p params) bool { return p.SessionID != "" }, func(p params) { sm.SetTitle(ctx, p.SessionID, p.Title, answer) })
		}
	case "session/takeOver":
		return func(ctx context.Context, _ *conn, m request, answer sessions.Answer) bool {
			return decode(m, hasSession, func(p idParams) { sm.TakeOver(ctx, p.SessionID, answer) })
		}
	case "session/delete":
		return func(ctx context.Context, _ *conn, m request, answer sessions.Answer) bool {
			return decode(m, hasSession, func(p idParams) { sm.Delete(ctx, p.SessionID, answer) })
		}
	case "lineForms/list":
		return func(_ context.Context, c *conn, _ request, answer sessions.Answer) bool {
			answer(map[string]any{"forms": sm.LineForms(c)}, nil)
			return true
		}
	case "permission/answer", "form/answer":
		form := method == "form/answer"
		return func(ctx context.Context, c *conn, m request, answer sessions.Answer) bool {
			return decode(m, func(sessions.AnswerParams) bool { return true }, func(p sessions.AnswerParams) { sm.AnswerRequest(ctx, c, p, form, answer) })
		}
	}
	return nil
}

func (s *Server) answerSettings(c *conn, m request) {
	if s.Settings == nil {
		c.fail(m.ID, -32601, "The runner doesn't know this method.", nil)
		return
	}
	if m.Method == "settings/get" {
		c.reply(m.ID, map[string]any{"settings": s.Settings.Get()})
		return
	}
	var params struct {
		Settings map[string]json.RawMessage `json:"settings"`
		ByPerson bool                       `json:"byPerson"`
	}
	if json.Unmarshal(m.Params, &params) != nil || params.Settings == nil {
		c.fail(m.ID, -32602, "settings/update needs settings.", nil)
		return
	}
	var allow bool
	if raw, ok := params.Settings["allowRunners"]; ok && json.Unmarshal(raw, &allow) == nil && allow && (!params.ByPerson || !c.Interactive()) {
		s.log.Warn("refused letting runners drive this one without a person")
		c.fail(m.ID, codeNeedsPerson, "Letting runners drive this one needs a person at this device.", nil)
		return
	}
	updated, err := s.Settings.Update(c.ctx, params.Settings)
	var invalid *settings.InvalidError
	switch {
	case errors.As(err, &invalid):
		c.fail(m.ID, -32602, invalid.Message, nil)
	case err != nil:
		s.log.Error("couldn't store the settings", "error", err)
		c.fail(m.ID, -32603, "The runner couldn't store the settings.", nil)
	default:
		if !updated.AllowRunners {
			s.closeRunners()
		}
		c.reply(m.ID, map[string]any{"settings": updated})
		s.broadcast("settings/changed", map[string]any{"settings": updated})
		s.listenersChanged()
		if s.Notifications != nil && updated.BuildExpiryWarnings {
			s.Notifications.BuildsChanged()
		}
	}
}
