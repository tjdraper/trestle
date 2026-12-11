package search

import (
	"context"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/tjdraper/trestle/Runner/internal/sessions"
)

// Params are sessions/search's parameters.
type Params struct {
	Query     string `json:"query"`
	ProjectID string `json:"projectId"`
	LineID    string `json:"lineId"`
	FolderID  string `json:"folderId"`
	State     string `json:"state"`
	Since     string `json:"since"`
	Until     string `json:"until"`
	Cursor    string `json:"cursor"`
}

// pageSize is how many hits one answer holds.
const pageSize = 50

func invalid(message string) *sessions.Error {
	return &sessions.Error{Code: -32602, Message: message}
}

// Search answers sessions/search.
func (x *Index) Search(ctx context.Context, p Params, answer sessions.Answer) {
	if strings.TrimSpace(p.Query) == "" {
		answer(nil, invalid("A search needs a query."))
		return
	}
	since, ok := parseTime(p.Since)
	until, ok2 := parseTime(p.Until)
	if !ok || !ok2 {
		answer(nil, invalid("since and until must be RFC 3339 times."))
		return
	}
	offset := 0
	if p.Cursor != "" {
		n, err := strconv.Atoi(strings.TrimPrefix(p.Cursor, "o_"))
		if err != nil || n < 0 || !strings.HasPrefix(p.Cursor, "o_") {
			answer(nil, invalid("The cursor isn't one the runner gave."))
			return
		}
		offset = n
	}

	query := ftsQuery(p.Query)
	hits := []map[string]any{}
	var next any
	if query != "" {
		summaries, e := x.sessions.Matching(ctx, sessions.ListParams{ProjectID: p.ProjectID, LineID: p.LineID, FolderID: p.FolderID, State: p.State})
		if e != nil {
			answer(nil, e)
			return
		}
		byID := map[string]map[string]any{}
		for _, s := range summaries {
			if updated, _ := s["updatedAt"].(string); within(updated, since, until) {
				byID[s["sessionId"].(string)] = s
			}
		}
		matches, err := x.store.Search(ctx, query)
		if err != nil {
			x.log.Warn("couldn't search", "error", err)
			answer(nil, &sessions.Error{Code: -32603, Message: "The runner failed."})
			return
		}
		kept := matches[:0]
		for _, m := range matches {
			if byID[m.SessionID] != nil {
				kept = append(kept, m)
			}
		}
		page := kept[min(offset, len(kept)):min(offset+pageSize, len(kept))]
		if offset+pageSize < len(kept) {
			next = "o_" + strconv.Itoa(offset+pageSize)
		}
		for _, m := range page {
			messageID, role, snippet, err := x.store.Snippet(ctx, query, m)
			if err != nil {
				x.log.Warn("couldn't make a snippet", "error", err)
				answer(nil, &sessions.Error{Code: -32603, Message: "The runner failed."})
				return
			}
			var id any
			if messageID != "" {
				id = messageID
			}
			hits = append(hits, map[string]any{"session": byID[m.SessionID], "messageId": id, "role": role, "snippet": snippet})
		}
	}
	answer(map[string]any{"hits": hits, "nextCursor": next, "indexing": x.indexing.Load()}, nil)
}

// parseTime parses an optional RFC 3339 time, which is the zero time when it's left out.
func parseTime(s string) (time.Time, bool) {
	if s == "" {
		return time.Time{}, true
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	return t, err == nil
}

// within is whether updatedAt is at or after since and before until, each when it's set.
func within(updatedAt string, since, until time.Time) bool {
	if since.IsZero() && until.IsZero() {
		return true
	}
	t, err := time.Parse(time.RFC3339Nano, updatedAt)
	return err == nil && (since.IsZero() || !t.Before(since)) && (until.IsZero() || t.Before(until))
}

// ftsQuery turns a person's query into an FTS5 one: every word and every phrase in double
// quotes has to match, and the last word, when it isn't in quotes, matches as a prefix. Each is
// quoted, so nothing in the query is taken for FTS5's own syntax. It's "" when nothing in the
// query can match.
func ftsQuery(q string) string {
	type term struct {
		text   string
		phrase bool
	}
	var terms []term
	for i, part := range strings.Split(q, `"`) {
		if i%2 == 1 {
			terms = append(terms, term{part, true})
			continue
		}
		for _, word := range strings.Fields(part) {
			terms = append(terms, term{word, false})
		}
	}
	var out []string
	for i, t := range terms {
		if !strings.ContainsFunc(t.text, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
			continue
		}
		quoted := `"` + t.text + `"`
		if i == len(terms)-1 && !t.phrase {
			quoted += "*"
		}
		out = append(out, quoted)
	}
	return strings.Join(out, " ")
}
