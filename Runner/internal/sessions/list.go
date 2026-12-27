package sessions

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/lines"
	"github.com/tjdraper/trestle/Runner/internal/store"
)

// row is a session as a line's session/list or the Claude adapter's _session/batch_get gives it.
type row struct {
	SessionID string `json:"sessionId"`
	Cwd       string `json:"cwd"`
	Title     string `json:"title"`
	UpdatedAt string `json:"updatedAt"`
	Meta      struct {
		JetBrains struct {
			Air struct {
				State string `json:"state"`
			} `json:"air"`
		} `json:"jetbrains"`
	} `json:"_meta"`
}

// busy is whether the adapter's session index says a Claude Code process is in a turn of the
// session.
func (r row) busy() bool {
	state := r.Meta.JetBrains.Air.State
	return state == "running" || state == "requires_action"
}

func (s *Session) learnRowLocked(r row) {
	if r.Cwd != "" {
		s.cwd = r.Cwd
	}
	if r.Title != "" {
		s.title = r.Title
	}
	if r.UpdatedAt != "" {
		s.updatedAt = r.UpdatedAt
	}
	s.indexUpdated = r.UpdatedAt
}

// listPage asks the line for its sessions 200 at a time, the most the Claude adapter gives.
var listPage = map[string]any{"jetbrains": map[string]any{"air": map[string]any{"version": 1, "list": map[string]any{"limit": 200}}}}

// lineRows returns every session the line lists.
func (m *Coordinator) lineRows(ctx context.Context, l *lines.Line) ([]row, *Error) {
	var rows []row
	cursor := ""
	for {
		params := map[string]any{"_meta": listPage}
		if cursor != "" {
			params["cursor"] = cursor
		}
		var res struct {
			Sessions   []row  `json:"sessions"`
			NextCursor string `json:"nextCursor"`
		}
		if err := l.Call(ctx, "session/list", params, &res); err != nil {
			return nil, fromLine(l.ID(), err)
		}
		rows = append(rows, res.Sessions...)
		if res.NextCursor == "" {
			return rows, nil
		}
		cursor = res.NextCursor
	}
}

// indexRow returns the line's row for one session.
func (m *Coordinator) indexRow(ctx context.Context, l *lines.Line, harnessID string) (row, bool, *Error) {
	if _, support, _ := l.Capabilities(); support.BatchGet {
		var res struct {
			Sessions []row `json:"sessions"`
		}
		if err := l.Call(ctx, "_session/batch_get", map[string]any{"sessionIds": []string{harnessID}}, &res); err != nil {
			return row{}, false, fromLine(l.ID(), err)
		}
		for _, r := range res.Sessions {
			if r.SessionID == harnessID {
				return r, true, nil
			}
		}
		return row{}, false, nil
	}
	rows, e := m.lineRows(ctx, l)
	if e != nil {
		return row{}, false, e
	}
	for _, r := range rows {
		if r.SessionID == harnessID {
			return r, true, nil
		}
	}
	return row{}, false, nil
}

// entry is what a summary is made from.
type entry struct {
	harnessID, cwd, title, updatedAt, state, stopReason string
	// turnStartedAt is when the turn under way started, or empty between turns.
	turnStartedAt string
	background    []backgroundTask
	turnEndedAt   time.Time
	// failure is how the last turn failed, as session/state carries it.
	failure map[string]any
	// watched is whether a person follows the session, which keeps it read.
	watched bool
}

// entryLocked is the session as the runner has it.
func (s *Session) entryLocked() entry {
	watched := false
	for f, following := range s.followers {
		watched = watched || following.reads && f.Interactive()
	}
	turnStartedAt := ""
	if s.inTurnLocked() {
		turnStartedAt = s.turnStartedAt
	}
	return entry{
		turnStartedAt: turnStartedAt, background: slices.Clone(s.background),
		harnessID: s.harnessID, cwd: s.cwd, title: s.title, updatedAt: s.updatedAt, turnEndedAt: s.turnEndedAt,
		state: s.state, stopReason: s.stopReason, failure: s.failure, watched: watched,
	}
}

// entryOf is the session as the runner has it, when it has it open or follows it, or as the
// line's index has it otherwise.
func (m *Coordinator) entryOf(l *lines.Line, r row) entry {
	e := entry{harnessID: r.SessionID, cwd: r.Cwd, title: r.Title, updatedAt: r.UpdatedAt, state: StateClosed}
	if r.busy() {
		e.state = StateHeldByTerminal
	}
	m.mu.Lock()
	s := m.sessions[l.ID()+":"+r.SessionID]
	m.mu.Unlock()
	if s != nil {
		s.mu.Lock()
		if s.inLine || len(s.followers) > 0 {
			held := s.entryLocked()
			e.state, e.stopReason, e.failure, e.watched = held.state, held.stopReason, held.failure, held.watched
			e.turnStartedAt, e.turnEndedAt, e.background = held.turnStartedAt, held.turnEndedAt, held.background
		}
		s.mu.Unlock()
	}
	return e
}

func (m *Coordinator) summarize(ctx context.Context, l *lines.Line, e entry) map[string]any {
	return m.summaries(ctx, l, []entry{e})[0]
}

// summarizeLocked is the session's summary, whether a line has it or it was imported.
func (s *Session) summarizeLocked(ctx context.Context) map[string]any {
	if s.imported != nil {
		return s.m.importedSummaries(ctx, []store.Imported{*s.imported})[0]
	}
	return s.m.summarize(ctx, s.line, s.entryLocked())
}

// summaries are sessions as a list has them (Protocol/spec.md §8), with Trestle's own data.
func (m *Coordinator) summaries(ctx context.Context, l *lines.Line, entries []entry) []map[string]any {
	ids := make([]string, len(entries))
	for i, e := range entries {
		ids[i] = l.ID() + ":" + e.harnessID
	}
	metas, err := m.store.SessionMetas(ctx, ids)
	if err != nil {
		m.log.Warn("couldn't read what the store keeps about sessions", "error", err)
	}
	readSince, err := m.store.ReadSince(ctx)
	if err != nil {
		m.log.Warn("couldn't read when the runner started keeping read state", "error", err)
	}
	caps, _, _ := l.Capabilities()
	projects := map[string]any{}
	out := make([]map[string]any, len(entries))
	for i, e := range entries {
		meta := metas[ids[i]]
		title := e.title
		if !caps.SetTitle && meta.Title != "" {
			title = meta.Title
		}
		var folder, project, turnStartedAt, stopReason, failure any
		if meta.FolderID != nil {
			folder = "f_" + strconv.FormatInt(*meta.FolderID, 10)
		}
		if e.turnStartedAt != "" {
			turnStartedAt = e.turnStartedAt
		}
		if e.stopReason != "" {
			stopReason = e.stopReason
		}
		if e.failure != nil {
			failure = e.failure
		}
		if e.cwd != "" {
			if p, ok := projects[e.cwd]; ok {
				project = p
			} else if p, err := m.store.ProjectFor(ctx, e.cwd); err == nil {
				project = "p_" + strconv.FormatInt(p.ID, 10)
				projects[e.cwd] = project
			}
		}
		out[i] = map[string]any{
			"sessionId": ids[i], "lineId": l.ID(), "projectId": project, "cwd": e.cwd, "title": title,
			"updatedAt": e.updatedAt, "state": e.state, "turnStartedAt": turnStartedAt, "stopReason": stopReason, "error": failure,
			"folderId": folder, "pinned": meta.Pinned, "unread": unread(e, meta, readSince),
			"archived": archived(e, meta), "imported": false,
		}
		if len(e.background) > 0 {
			out[i]["background"] = e.background
		}
	}
	return out
}

// slack is how far a session's updatedAt can move after its turn ends, such as when the harness
// writes its transcript, without the session counting as having something new.
const slack = 10 * time.Second

// unread is whether the session's last turn ended after a person last read it, or a person
// marked it unread. A person following it reads it as it goes.
func unread(e entry, meta store.SessionMeta, readSince time.Time) bool {
	if meta.MarkedUnread {
		return true
	}
	if e.watched || e.state == StateRunning || e.state == StateWaitingOnPerson || e.state == StateHeldByTerminal {
		return false
	}
	readAt := readSince
	if meta.ReadAt.After(readAt) {
		readAt = meta.ReadAt
	}
	if e.turnEndedAt.After(readAt) {
		return true
	}
	updatedAt, err := time.Parse(time.RFC3339Nano, e.updatedAt)
	if err != nil {
		return false
	}
	return updatedAt.After(readAt.Add(slack))
}

// archived is whether a person archived the session and nothing has happened in it since.
func archived(e entry, meta store.SessionMeta) bool {
	if meta.ArchivedAt.IsZero() {
		return false
	}
	updatedAt, err := time.Parse(time.RFC3339Nano, e.updatedAt)
	return err != nil || !updatedAt.After(meta.ArchivedAt.Add(slack))
}

// ListParams are sessions/list's parameters.
type ListParams struct {
	ProjectID string `json:"projectId"`
	LineID    string `json:"lineId"`
	FolderID  string `json:"folderId"`
	State     string `json:"state"`
	Archived  *bool  `json:"archived"`
	Cursor    string `json:"cursor"`
	Subscribe bool   `json:"subscribe"`
}

// listPageSize is how many sessions one answer to sessions/list holds.
const listPageSize = 100

// all returns every session of every line that can run, and every imported one, newest first. Each line lists all its
// sessions, which the Claude adapter does from its own index in milliseconds, so the runner keeps
// no copy of the list.
func (m *Coordinator) all(ctx context.Context, lineID string) []map[string]any {
	var all []map[string]any
	for _, l := range m.lines.Lines() {
		if lineID != "" && l.ID() != lineID {
			continue
		}
		if m.ready(ctx, l) != nil {
			continue
		}
		rows, e := m.lineRows(ctx, l)
		if e != nil {
			m.log.Warn("couldn't list a line's sessions", "lineId", l.ID(), "code", e.Code)
			continue
		}
		listed := map[string]bool{}
		entries := make([]entry, 0, len(rows))
		for _, r := range rows {
			listed[r.SessionID] = true
			entries = append(entries, m.entryOf(l, r))
		}
		// A session started here shows in the line's list only once its transcript has a message.
		m.mu.Lock()
		var started []*Session
		for _, s := range m.sessions {
			if s.line == l && !listed[s.harnessID] {
				started = append(started, s)
			}
		}
		m.mu.Unlock()
		for _, s := range started {
			s.mu.Lock()
			if s.inLine {
				entries = append(entries, s.entryLocked())
			}
			s.mu.Unlock()
		}
		all = append(all, m.summaries(ctx, l, entries)...)
	}
	all = append(all, m.importedSummaries(ctx, m.importedOf(ctx, lineID))...)
	slices.SortStableFunc(all, func(a, b map[string]any) int {
		return strings.Compare(updated(b), updated(a))
	})
	return all
}

// updated is a summary's updatedAt, made comparable as text whether or not it has fractions of a
// second.
func updated(summary map[string]any) string {
	s, _ := summary["updatedAt"].(string)
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return s
	}
	return t.UTC().Format("2006-01-02T15:04:05.000000000")
}

// List answers sessions/list, and subscribes f to changes when asked.
func (m *Coordinator) List(ctx context.Context, f Follower, p ListParams, answer Answer) {
	offset := 0
	if p.Cursor != "" {
		n, err := strconv.Atoi(strings.TrimPrefix(p.Cursor, "o_"))
		if err != nil || n < 0 || !strings.HasPrefix(p.Cursor, "o_") {
			answer(nil, invalid("The cursor isn't one the runner gave."))
			return
		}
		offset = n
	}
	matched, e := m.Matching(ctx, p)
	if e != nil {
		answer(nil, e)
		return
	}
	page := matched[min(offset, len(matched)):min(offset+listPageSize, len(matched))]
	var next any
	if offset+listPageSize < len(matched) {
		next = "o_" + strconv.Itoa(offset+listPageSize)
	}
	if page == nil {
		page = []map[string]any{}
	}
	answer(map[string]any{"sessions": page, "nextCursor": next}, nil)
	if p.Subscribe {
		m.mu.Lock()
		if m.subscribers[f] == nil {
			m.subscribers[f] = &subscription{m: m, f: f, changed: map[string]bool{}, removed: map[string]bool{}}
		}
		m.mu.Unlock()
	}
}

// Matching returns the summaries of the sessions that sessions/list's filters in p let through,
// newest first.
func (m *Coordinator) Matching(ctx context.Context, p ListParams) ([]map[string]any, *Error) {
	var inFolder map[string]bool
	if p.FolderID != "" {
		id, ok := storeID(p.FolderID, "f_")
		if !ok {
			return nil, notFound("folder")
		}
		ids, err := m.store.OrganizedSessions(ctx, &id)
		if err != nil {
			return nil, errInternal
		}
		inFolder = map[string]bool{}
		for _, id := range ids {
			inFolder[id] = true
		}
	}
	var matched []map[string]any
	for _, summary := range m.all(ctx, p.LineID) {
		if p.ProjectID != "" && summary["projectId"] != p.ProjectID ||
			p.State != "" && summary["state"] != p.State ||
			p.Archived != nil && summary["archived"] != *p.Archived ||
			inFolder != nil && !inFolder[summary["sessionId"].(string)] {
			continue
		}
		matched = append(matched, summary)
	}
	return matched, nil
}

func storeID(id, prefix string) (int64, bool) {
	n, err := strconv.ParseInt(strings.TrimPrefix(id, prefix), 10, 64)
	return n, err == nil && strings.HasPrefix(id, prefix)
}

// subscription sends one connection sessions/changed, at most once a second.
type subscription struct {
	m *Coordinator
	f Follower

	// The coordinator's mu guards these.
	changed map[string]bool
	removed map[string]bool
	timer   *time.Timer
	stopped bool
}

// subscriptionDelay is the least time between two sessions/changed to one connection.
var subscriptionDelay = time.Second

func (m *Coordinator) changed(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, sub := range m.subscribers {
		delete(sub.removed, id)
		sub.changed[id] = true
		sub.scheduleLocked()
	}
}

func (m *Coordinator) removed(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, sub := range m.subscribers {
		delete(sub.changed, id)
		sub.removed[id] = true
		sub.scheduleLocked()
	}
}

func (sub *subscription) scheduleLocked() {
	if sub.timer == nil && !sub.stopped {
		sub.timer = time.AfterFunc(subscriptionDelay, sub.flush)
	}
}

func (sub *subscription) stop() {
	sub.stopped = true
	if sub.timer != nil {
		sub.timer.Stop()
	}
}

func (sub *subscription) flush() {
	m := sub.m
	m.mu.Lock()
	if sub.stopped {
		m.mu.Unlock()
		return
	}
	changedIDs, removedIDs := sub.changed, sub.removed
	sub.changed, sub.removed, sub.timer = map[string]bool{}, map[string]bool{}, nil
	sessions := map[string]*Session{}
	for id := range changedIDs {
		if s := m.sessions[id]; s != nil {
			sessions[id] = s
		}
	}
	m.mu.Unlock()

	changed := []map[string]any{}
	for _, s := range sessions {
		s.mu.Lock()
		unknown := s.cwd == "" && s.imported == nil
		s.mu.Unlock()
		if unknown {
			// A session organized before the runner read anything about it.
			if r, found, e := m.indexRow(m.ctx, s.line, s.harnessID); e == nil && found {
				s.mu.Lock()
				s.learnRowLocked(r)
				s.mu.Unlock()
			}
		}
		s.mu.Lock()
		if !s.deleted {
			changed = append(changed, s.summarizeLocked(m.ctx))
		}
		s.mu.Unlock()
	}
	removed := []string{}
	for id := range removedIDs {
		removed = append(removed, id)
	}
	if len(changed) > 0 || len(removed) > 0 {
		sub.f.Notify("sessions/changed", map[string]any{"changed": changed, "removed": removed})
	}
}

// Projects answers projects/list.
func (m *Coordinator) Projects(ctx context.Context, answer Answer) {
	projects, e := m.projectList(ctx)
	if e != nil {
		answer(nil, e)
		return
	}
	answer(map[string]any{"projects": projects}, nil)
}

// projectList is every project, favorites first, counting each one's sessions across every line.
func (m *Coordinator) projectList(ctx context.Context) ([]map[string]any, *Error) {
	all := m.all(ctx, "")
	projects, err := m.store.Projects(ctx)
	if err != nil {
		return nil, errInternal
	}
	m.access.checkNew(m.ctx, projectPaths(projects))
	out := []map[string]any{}
	for _, p := range projects {
		id := projectID(p)
		count, latest := 0, any(nil)
		for _, summary := range all {
			if summary["projectId"] == id {
				if count == 0 {
					latest = summary["updatedAt"]
				}
				count++
			}
		}
		out = append(out, m.projectJSON(p, count, latest))
	}
	return out, nil
}

func projectID(p store.Project) string {
	return "p_" + strconv.FormatInt(p.ID, 10)
}

func (m *Coordinator) projectJSON(p store.Project, count int, latest any) map[string]any {
	project := map[string]any{
		"projectId": projectID(p), "path": p.Path, "name": filepath.Base(p.Path),
		"sessionCount": count, "updatedAt": latest, "favorite": p.Favorite,
	}
	if access := m.access.of(p.Path); access != "" {
		project["access"] = access
	}
	return project
}

func (m *Coordinator) folderAccessChanged() {
	denied, waiting := m.access.counts()
	m.log.Info("project folder access changed", "denied", denied, "waiting", waiting)
	if m.ctx.Err() == nil {
		m.wg.Go(m.projectsChanged)
	}
}

// projectsChanged sends the project list to every connection subscribed to the session list. It
// runs after the request is answered, and a client such as the CLI closes its connection then, so
// it uses the runner's context instead of the request's.
func (m *Coordinator) projectsChanged() {
	ctx := m.ctx
	m.mu.Lock()
	var to []Follower
	for f := range m.subscribers {
		to = append(to, f)
	}
	m.mu.Unlock()
	if len(to) == 0 {
		return
	}
	projects, e := m.projectList(ctx)
	if e != nil {
		return
	}
	for _, f := range to {
		f.Notify("projects/changed", map[string]any{"projects": projects})
	}
}

// AddProject answers projects/add.
func (m *Coordinator) AddProject(ctx context.Context, path string, answer Answer) {
	if !filepath.IsAbs(path) {
		answer(nil, invalid("path must be an absolute path."))
		return
	}
	path = filepath.Clean(path)
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		answer(nil, invalid("path must be a folder that exists."))
		return
	}
	p, err := m.store.ProjectFor(ctx, path)
	if err != nil {
		answer(nil, errInternal)
		return
	}
	m.access.checkNew(m.ctx, []string{p.Path})
	answer(map[string]any{"project": m.projectJSON(p, 0, nil)}, nil)
	m.projectsChanged()
}

// RemoveProject answers projects/remove.
func (m *Coordinator) RemoveProject(ctx context.Context, projectID string, answer Answer) {
	id, ok := storeID(projectID, "p_")
	if !ok {
		answer(nil, notFound("project"))
		return
	}
	found, err := m.store.RemoveProject(ctx, id)
	switch {
	case err != nil:
		answer(nil, errInternal)
	case !found:
		answer(nil, notFound("project"))
	default:
		answer(struct{}{}, nil)
		m.projectsChanged()
	}
}

// OrganizeProject answers projects/organize.
func (m *Coordinator) OrganizeProject(ctx context.Context, projectID string, favorite bool, answer Answer) {
	id, ok := storeID(projectID, "p_")
	if !ok {
		answer(nil, notFound("project"))
		return
	}
	found, err := m.store.SetFavorite(ctx, id, favorite)
	switch {
	case err != nil:
		answer(nil, errInternal)
	case !found:
		answer(nil, notFound("project"))
	default:
		answer(struct{}{}, nil)
		m.projectsChanged()
	}
}

// OrderFavorites answers projects/orderFavorites. IDs that aren't favorites are ignored, so two
// devices reordering at once never fail.
func (m *Coordinator) OrderFavorites(ctx context.Context, projectIDs []string, answer Answer) {
	var ids []int64
	for _, projectID := range projectIDs {
		if id, ok := storeID(projectID, "p_"); ok {
			ids = append(ids, id)
		}
	}
	if err := m.store.OrderFavorites(ctx, ids); err != nil {
		answer(nil, errInternal)
		return
	}
	answer(struct{}{}, nil)
	m.projectsChanged()
}

// Folders answers sessionFolders/list.
func (m *Coordinator) Folders(ctx context.Context, answer Answer) {
	folders, err := m.store.Folders(ctx)
	if err != nil {
		answer(nil, errInternal)
		return
	}
	out := []map[string]any{}
	for _, f := range folders {
		out = append(out, folderJSON(f))
	}
	answer(map[string]any{"folders": out}, nil)
}

func folderJSON(f store.Folder) map[string]any {
	return map[string]any{"folderId": "f_" + strconv.FormatInt(f.ID, 10), "name": f.Name}
}

// SaveFolder answers sessionFolders/save.
func (m *Coordinator) SaveFolder(ctx context.Context, folderID, name string, answer Answer) {
	if strings.TrimSpace(name) == "" {
		answer(nil, invalid("A folder needs a name."))
		return
	}
	var id *int64
	if folderID != "" {
		n, ok := storeID(folderID, "f_")
		if !ok {
			answer(nil, notFound("folder"))
			return
		}
		id = &n
	}
	f, err := m.store.SaveFolder(ctx, id, name)
	switch {
	case errors.Is(err, store.ErrNoFolder):
		answer(nil, notFound("folder"))
	case err != nil:
		answer(nil, errInternal)
	default:
		answer(map[string]any{"folder": folderJSON(f)}, nil)
	}
}

// DeleteFolder answers sessionFolders/delete. Its sessions go back to no folder.
func (m *Coordinator) DeleteFolder(ctx context.Context, folderID string, answer Answer) {
	id, ok := storeID(folderID, "f_")
	if !ok {
		answer(nil, notFound("folder"))
		return
	}
	members, _ := m.store.OrganizedSessions(ctx, &id)
	switch err := m.store.DeleteFolder(ctx, id); {
	case errors.Is(err, store.ErrNoFolder):
		answer(nil, notFound("folder"))
	case err != nil:
		answer(nil, errInternal)
	default:
		answer(struct{}{}, nil)
		for _, sid := range members {
			m.changed(sid)
		}
	}
}

// OrganizeParams are session/organize's parameters. A folderId that's present and null moves
// the session out of every folder.
type OrganizeParams struct {
	SessionID string          `json:"sessionId"`
	FolderID  json.RawMessage `json:"folderId"`
	Pinned    *bool           `json:"pinned"`
	Read      *bool           `json:"read"`
	Archived  *bool           `json:"archived"`
}

// Organize answers session/organize.
func (m *Coordinator) Organize(ctx context.Context, p OrganizeParams, answer Answer) {
	s, e := m.anySession(ctx, p.SessionID)
	if e != nil {
		answer(nil, e)
		return
	}
	o := store.Organizing{MoveFolder: len(p.FolderID) > 0, Pinned: p.Pinned, Read: p.Read, Archived: p.Archived, At: time.Now()}
	if o.MoveFolder && string(p.FolderID) != "null" {
		var fid string
		if json.Unmarshal(p.FolderID, &fid) != nil {
			answer(nil, notFound("folder"))
			return
		}
		n, ok := storeID(fid, "f_")
		if !ok {
			answer(nil, notFound("folder"))
			return
		}
		o.FolderID = &n
	}
	if !o.MoveFolder && p.Pinned == nil && p.Read == nil && p.Archived == nil {
		answer(nil, invalid("session/organize needs folderId, pinned, read, or archived."))
		return
	}
	switch err := m.store.Organize(ctx, s.id, o); {
	case errors.Is(err, store.ErrNoFolder):
		answer(nil, notFound("folder"))
	case err != nil:
		answer(nil, errInternal)
	default:
		answer(struct{}{}, nil)
		m.changed(s.id)
	}
}
