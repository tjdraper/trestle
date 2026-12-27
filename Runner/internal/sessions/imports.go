package sessions

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/lines"
	"github.com/tjdraper/trestle/Runner/internal/store"
)

var importSource = regexp.MustCompile(`^[a-z0-9-]+$`)

// maxImports is how many imports can be under way at once, so ones that were abandoned can't add up.
const maxImports = 16

// ImportParams are import/start's parameters.
type ImportParams struct {
	Source     string `json:"source"`
	SourceName string `json:"sourceName"`
	SourceID   string `json:"sourceId"`
	Revision   string `json:"revision"`
	Title      string `json:"title"`
	Cwd        string `json:"cwd"`
	UpdatedAt  string `json:"updatedAt"`
}

// AppendParams are import/append's parameters.
type AppendParams struct {
	ImportID string            `json:"importId"`
	Updates  []json.RawMessage `json:"updates"`
}

// FinishParams are import/finish's parameters.
type FinishParams struct {
	ImportID string `json:"importId"`
	Archived bool   `json:"archived"`
}

func importedID(source, sourceID string) string {
	return lines.ImportedPrefix + source + ":" + sourceID
}

// anySession returns the session with the protocol's ID, whether a line has it or it was imported.
func (m *Coordinator) anySession(ctx context.Context, id string) (*Session, *Error) {
	if !strings.HasPrefix(id, lines.ImportedPrefix) {
		return m.session(id)
	}
	kept, found, err := m.store.ImportedSession(ctx, id)
	if err != nil {
		return nil, errInternal
	}
	if !found {
		return nil, notFound("session")
	}
	return m.importedSession(kept), nil
}

func (m *Coordinator) importedSession(kept store.Imported) *Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s := m.sessions[kept.SessionID]; s != nil {
		return s
	}
	lineID, harnessID, _ := strings.Cut(kept.SessionID, ":")
	s := &Session{
		m: m, id: kept.SessionID, lineID: lineID, harnessID: harnessID, imported: &kept,
		cwd: kept.Cwd, title: kept.Title, updatedAt: kept.UpdatedAt,
		state: StateClosed, followers: map[Follower]*following{}, pending: map[string]*request{},
	}
	m.sessions[kept.SessionID] = s
	return s
}

// importedOf returns the imported sessions sessions/list lets through for lineID.
func (m *Coordinator) importedOf(ctx context.Context, lineID string) []store.Imported {
	if lineID != "" && !strings.HasPrefix(lineID, lines.ImportedPrefix) {
		return nil
	}
	all, err := m.store.ImportedSessions(ctx)
	if err != nil {
		m.log.Warn("couldn't list the imported sessions", "error", err)
		return nil
	}
	return slices.DeleteFunc(all, func(i store.Imported) bool {
		return i.Deleted || lineID != "" && lineID != lines.ImportedPrefix+i.Source
	})
}

// importedSummaries are imported sessions as a list has them (Protocol/spec.md §8).
func (m *Coordinator) importedSummaries(ctx context.Context, all []store.Imported) []map[string]any {
	ids := make([]string, len(all))
	for i, kept := range all {
		ids[i] = kept.SessionID
	}
	metas, err := m.store.SessionMetas(ctx, ids)
	if err != nil {
		m.log.Warn("couldn't read what the store keeps about sessions", "error", err)
	}
	projects := map[string]any{}
	out := make([]map[string]any, len(all))
	for i, kept := range all {
		meta := metas[kept.SessionID]
		var folder, project any
		if meta.FolderID != nil {
			folder = "f_" + strconv.FormatInt(*meta.FolderID, 10)
		}
		if p, ok := projects[kept.Cwd]; ok {
			project = p
		} else if kept.Cwd != "" {
			if p, err := m.store.ProjectFor(ctx, kept.Cwd); err == nil {
				project = projectID(p)
				projects[kept.Cwd] = project
			}
		}
		out[i] = map[string]any{
			"sessionId": kept.SessionID, "lineId": lines.ImportedPrefix + kept.Source, "projectId": project, "cwd": kept.Cwd,
			"title": kept.Title, "updatedAt": kept.UpdatedAt, "state": StateClosed, "turnStartedAt": nil, "stopReason": nil,
			"error": nil, "folderId": folder, "pinned": meta.Pinned,
			// No turn of it ends here, so only a person makes it unread.
			"unread":   meta.MarkedUnread,
			"archived": archived(entry{updatedAt: kept.UpdatedAt}, meta), "imported": true, "importedFrom": kept.SourceName,
		}
	}
	return out
}

func kindOf(update json.RawMessage) string {
	var u struct {
		SessionUpdate string `json:"sessionUpdate"`
	}
	_ = json.Unmarshal(update, &u)
	return u.SessionUpdate
}

// loadImported reads an imported session from the store into a new stream. The caller holds s.op,
// and publishes the stream once it's loaded.
func (m *Coordinator) loadImported(ctx context.Context, s *Session) *Error {
	s.mu.Lock()
	old := s.stream
	s.loading, s.stream = true, newStream()
	s.mu.Unlock()
	err := m.store.ImportedUpdates(ctx, s.id, func(update json.RawMessage) { s.updated(kindOf(update), update, "") })
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loading = false
	if err != nil {
		s.stream = old
		m.log.Warn("couldn't read an imported session", "error", err)
		return errInternal
	}
	return nil
}

func (m *Coordinator) deleteImported(ctx context.Context, s *Session, answer Answer) {
	if err := m.store.DeleteImported(ctx, s.id); err != nil {
		m.log.Warn("couldn't delete an imported session", "error", err)
		answer(nil, errInternal)
		return
	}
	if err := m.store.ForgetSession(ctx, s.id); err != nil {
		m.log.Warn("couldn't forget a deleted session", "error", err)
	}
	m.forget(s)
	s.mu.Lock()
	defer s.mu.Unlock()
	answer(struct{}{}, nil)
	s.deleted = true
	for f := range s.followers {
		f.Notify("session/state", map[string]any{"sessionId": s.id, "state": StateClosed, "deleted": true})
	}
	s.followers = map[Follower]*following{}
	m.removed(s.id)
	m.log.Info("session deleted", "lineId", s.lineID)
}

// ListImports answers imports/list, with those deleted here too, so an importer leaves them alone.
func (m *Coordinator) ListImports(ctx context.Context, source string, answer Answer) {
	all, err := m.store.ImportedSessions(ctx)
	if err != nil {
		answer(nil, errInternal)
		return
	}
	imports := []map[string]any{}
	for _, i := range all {
		if i.Source == source {
			imports = append(imports, map[string]any{"sourceId": i.SourceID, "revision": i.Revision, "deleted": i.Deleted})
		}
	}
	answer(map[string]any{"imports": imports}, nil)
}

// StartImport answers import/start.
func (m *Coordinator) StartImport(ctx context.Context, p ImportParams, answer Answer) {
	updatedAt, err := time.Parse(time.RFC3339Nano, p.UpdatedAt)
	switch {
	case !importSource.MatchString(p.Source) || strings.TrimSpace(p.SourceName) == "" || p.SourceID == "" || p.Revision == "":
		answer(nil, invalid("import/start needs source, sourceName, sourceId, and revision."))
		return
	case err != nil:
		answer(nil, invalid("updatedAt must be an RFC 3339 time."))
		return
	case p.Cwd != "" && !strings.HasPrefix(p.Cwd, "/"):
		answer(nil, invalid("cwd must be an absolute path."))
		return
	}
	id := "i_" + randomID()
	m.mu.Lock()
	full := len(m.importing) >= maxImports
	if !full {
		m.importing[id] = store.Imported{
			SessionID: importedID(p.Source, p.SourceID), Source: p.Source, SourceName: p.SourceName, SourceID: p.SourceID,
			Revision: p.Revision, Title: p.Title, Cwd: p.Cwd, UpdatedAt: updatedAt.UTC().Format(time.RFC3339Nano),
		}
	}
	m.mu.Unlock()
	if full {
		answer(nil, invalid("Too many imports are under way."))
		return
	}
	// The connection that started it is the only one that knows its ID, so it ends with it.
	context.AfterFunc(ctx, func() { m.abandonImport(id) })
	answer(map[string]any{"importId": id}, nil)
}

func (m *Coordinator) abandonImport(id string) {
	m.mu.Lock()
	_, unfinished := m.importing[id]
	delete(m.importing, id)
	m.mu.Unlock()
	if unfinished && m.ctx.Err() == nil {
		if err := m.store.DropStagedImport(m.ctx, id); err != nil {
			m.log.Warn("couldn't drop an unfinished import", "error", err)
		}
	}
}

// AppendImport answers import/append.
func (m *Coordinator) AppendImport(ctx context.Context, p AppendParams, answer Answer) {
	m.mu.Lock()
	_, ok := m.importing[p.ImportID]
	m.mu.Unlock()
	if !ok {
		answer(nil, notFound("import"))
		return
	}
	for _, u := range p.Updates {
		if kindOf(u) == "" {
			answer(nil, invalid("Each update must be an ACP session update."))
			return
		}
	}
	if err := m.store.StageImport(ctx, p.ImportID, p.Updates); err != nil {
		m.log.Warn("couldn't keep part of an import", "error", err)
		answer(nil, errInternal)
		return
	}
	answer(struct{}{}, nil)
}

// FinishImport answers import/finish, and shows the session, or what it has now, to everyone.
func (m *Coordinator) FinishImport(ctx context.Context, p FinishParams, answer Answer) {
	m.mu.Lock()
	kept, ok := m.importing[p.ImportID]
	delete(m.importing, p.ImportID)
	m.mu.Unlock()
	if !ok {
		answer(nil, notFound("import"))
		return
	}
	s := m.importedSession(kept)
	s.op.Lock()
	defer s.op.Unlock()
	if err := m.store.FinishImport(ctx, p.ImportID, kept); err != nil {
		m.log.Warn("couldn't finish an import", "error", err)
		_ = m.store.DropStagedImport(m.ctx, p.ImportID)
		if _, found, err := m.store.ImportedSession(m.ctx, s.id); err == nil && !found {
			m.forget(s)
		}
		answer(nil, errInternal)
		return
	}
	if p.Archived {
		yes := true
		if err := m.store.Organize(ctx, s.id, store.Organizing{Archived: &yes, At: time.Now()}); err != nil {
			m.log.Warn("couldn't archive an imported session", "error", err)
		}
	}
	newProject := m.addsProject(ctx, kept.Cwd)

	s.mu.Lock()
	s.imported, s.cwd, s.title, s.updatedAt = &kept, kept.Cwd, kept.Title, kept.UpdatedAt
	summary, followed := s.summaryLocked(ctx), len(s.followers) > 0
	s.mu.Unlock()
	answer(map[string]any{"session": summary}, nil)
	if followed && m.loadImported(ctx, s) == nil {
		s.mu.Lock()
		s.publishLocked(nil, nil, nil, "rewritten")
		s.mu.Unlock()
	}
	m.changed(s.id)
	if newProject {
		m.projectsChanged()
	}
}

// addsProject is whether cwd is a folder no project has yet.
func (m *Coordinator) addsProject(ctx context.Context, cwd string) bool {
	projects, err := m.store.Projects(ctx)
	return err == nil && cwd != "" && !slices.ContainsFunc(projects, func(p store.Project) bool { return p.Path == cwd })
}
