package tui

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/tjdraper/trestle/Runner/internal/client"
)

// askUserQuestion is Claude Code's tool for asking a person questions, whose record stands for its
// form's.
const askUserQuestion = "AskUserQuestion"

type itemKind int

const (
	itemMessage itemKind = iota
	itemThought
	itemTool
	itemPlan
	itemNote
	itemCompaction
	itemSubagent
	itemPermission
	itemForm
	itemUnknown
)

// item is one element of a transcript. ACP sends a message as many chunks and a tool call as a call
// and its updates, so an item gathers everything that belongs to it.
type item struct {
	// id finds the item again, for a later update and across a rebuild with earlier events.
	id       string
	kind     itemKind
	subagent string
	version  int
	// startless is set when only updates to the item have come, so its start lies in events that
	// haven't loaded.
	startless bool

	fromUser  bool
	messageID string
	parts     []part

	// title is also a note's text, a subagent's title, and an unknown element's kind.
	title    cleanText
	status   string
	tone     string
	tool     toolCall
	plan     []planEntry
	planText cleanText

	request    json.RawMessage
	resolved   bool
	optionID   string
	response   *formResponse
	answeredBy string

	unknown json.RawMessage
}

// part is a run of text, or a block that isn't text.
type part struct {
	text  []byte
	block *contentBlock
}

type contentBlock struct {
	Type     string    `json:"type"`
	Text     cleanText `json:"text"`
	Name     cleanText `json:"name"`
	URI      cleanText `json:"uri"`
	MimeType cleanText `json:"mimeType"`
	Resource *struct {
		URI  cleanText `json:"uri"`
		Text cleanText `json:"text"`
	} `json:"resource"`
	Meta struct {
		Trestle struct {
			Size   int `json:"size"`
			Width  int `json:"width"`
			Height int `json:"height"`
		} `json:"trestle"`
	} `json:"_meta"`
	raw json.RawMessage
}

func (b *contentBlock) UnmarshalJSON(data []byte) error {
	type plainBlock contentBlock
	if err := json.Unmarshal(data, (*plainBlock)(b)); err != nil {
		return err
	}
	b.raw = append(json.RawMessage{}, data...)
	return nil
}

type toolCall struct {
	name      string
	kind      string
	content   []toolContent
	locations []location
	rawInput  json.RawMessage
}

type toolContent struct {
	Type    string        `json:"type"`
	Content *contentBlock `json:"content"`
	Path    cleanText     `json:"path"`
	OldText *cleanText    `json:"oldText"`
	NewText cleanText     `json:"newText"`
}

type location struct {
	Path cleanText `json:"path"`
	Line *int      `json:"line"`
}

type planEntry struct {
	Content cleanText `json:"content"`
	Status  string    `json:"status"`
}

// transcript turns a session's notifications into items.
type transcript struct {
	items []*item
	byID  map[string]*item
	// seen are the positions it has, since opening a session again can send events twice.
	seen map[string]bool
	// events is everything the items came from, kept to build them again once earlier events load.
	events []client.Notification
	// earlier is the position to ask for what comes before the first event, or nil at the start.
	earlier *string
	// modeNames are the names of the session's modes, and options its options as last announced.
	modeNames map[string]string
	options   map[string]string
	// last is the position of the latest event, for picking up after a reconnect.
	last string
}

func newTranscript(earlier *string) *transcript {
	return &transcript{byID: map[string]*item{}, seen: map[string]bool{}, earlier: earlier}
}

// withEarlier is the transcript with the events just before it in front.
func (t *transcript) withEarlier(events []client.Notification, earlier *string) *transcript {
	whole := newTranscript(earlier)
	whole.modeNames = t.modeNames
	for _, n := range events {
		whole.apply(n)
	}
	for _, n := range t.events {
		whole.apply(n)
	}
	whole.last = t.last
	return whole
}

func (t *transcript) apply(n client.Notification) {
	var p sessionNews
	if json.Unmarshal(n.Params, &p) != nil {
		return
	}
	if t.seen[p.Position] {
		return
	}
	if p.Position != "" {
		t.last, t.seen[p.Position] = p.Position, true
	}
	switch n.Method {
	case "session/event":
		t.update(p)
	case "permission/requested":
		it := t.touch("permission:"+p.PermissionID, itemPermission, p.Subagent)
		it.request = p.Request
	case "permission/resolved":
		it := t.known("permission:"+p.PermissionID, itemPermission, p.Subagent)
		it.resolved = true
		if p.Outcome != nil {
			it.optionID = p.Outcome.OptionID
		}
		it.answeredBy = answerer(p)
	case "form/requested":
		it := t.touch("form:"+p.FormID, itemForm, p.Subagent)
		it.request = p.Request
	case "form/resolved":
		it := t.known("form:"+p.FormID, itemForm, p.Subagent)
		it.resolved = true
		if p.Response != nil {
			it.response = p.Response
		}
		if p.AnsweredBy != nil {
			it.answeredBy = answerer(p)
		}
	default:
		return
	}
	t.events = append(t.events, n)
}

// toolCallOf is the tool call a request is about, or nil when it isn't here.
func (t *transcript) toolCallOf(subagent, toolCallID string) *item {
	return t.byID["tool:"+subagent+":"+toolCallID]
}

func answerer(p sessionNews) string {
	if p.AnsweredBy == nil {
		return ""
	}
	return p.AnsweredBy.Name.line()
}

// touch finds the item to change, or adds it.
func (t *transcript) touch(id string, kind itemKind, subagent string) *item {
	it := t.byID[id]
	if it == nil {
		it = &item{id: id, kind: kind, subagent: subagent}
		t.byID[id] = it
		t.items = append(t.items, it)
	}
	it.version++
	return it
}

// known is touch for an update that isn't an item's start.
func (t *transcript) known(id string, kind itemKind, subagent string) *item {
	isNew := t.byID[id] == nil
	it := t.touch(id, kind, subagent)
	it.startless = it.startless || isNew
	return it
}

func (t *transcript) update(p sessionNews) {
	var u struct {
		SessionUpdate string            `json:"sessionUpdate"`
		MessageID     string            `json:"messageId"`
		Content       json.RawMessage   `json:"content"`
		ToolCallID    string            `json:"toolCallId"`
		Title         *cleanText        `json:"title"`
		Name          cleanText         `json:"name"`
		Kind          string            `json:"kind"`
		Status        string            `json:"status"`
		Severity      string            `json:"severity"`
		Locations     *[]location       `json:"locations"`
		RawInput      json.RawMessage   `json:"rawInput"`
		Entries       []planEntry       `json:"entries"`
		Plan          json.RawMessage   `json:"plan"`
		ModeID        string            `json:"currentModeId"`
		ConfigOptions []configOption    `json:"configOptions"`
		CompactionID  string            `json:"compactionId"`
		Error         cleanText         `json:"error"`
		Summary       []json.RawMessage `json:"summary"`
		SessionID     string            `json:"sessionId"`
		SubagentID    string            `json:"subagentSessionId"`
		State         json.RawMessage   `json:"state"`
		Size          int               `json:"size"`
		Meta          struct {
			ClaudeCode struct {
				ToolName string `json:"toolName"`
			} `json:"claudeCode"`
		} `json:"_meta"`
	}
	if json.Unmarshal(p.Update, &u) != nil {
		// A field of a kind this version doesn't expect still leaves the update to show.
		var kind struct {
			SessionUpdate cleanText `json:"sessionUpdate"`
		}
		_ = json.Unmarshal(p.Update, &kind)
		t.addUnknown(p, kind.SessionUpdate, p.Update)
		return
	}
	switch u.SessionUpdate {
	case "user_message_chunk":
		t.chunk(p, "user", u.MessageID, u.Content)
	case "agent_message_chunk", "session_message_chunk":
		t.chunk(p, "agent", u.MessageID, u.Content)
	case "session_message":
		var blocks []json.RawMessage
		_ = json.Unmarshal(u.Content, &blocks)
		for _, b := range blocks {
			t.chunk(p, "agent", u.MessageID, b)
		}
	case "agent_thought_chunk":
		t.chunk(p, "thought", u.MessageID, u.Content)

	case "tool_call", "tool_call_update":
		id := "tool:" + p.Subagent + ":" + u.ToolCallID
		var it *item
		if u.SessionUpdate == "tool_call" {
			it = t.touch(id, itemTool, p.Subagent)
			it.startless = false
		} else {
			it = t.known(id, itemTool, p.Subagent)
		}
		if u.Title != nil {
			it.title = *u.Title
		}
		if u.Kind != "" {
			it.tool.kind = u.Kind
		}
		if u.Status != "" {
			it.status = u.Status
		}
		if u.Meta.ClaudeCode.ToolName != "" {
			it.tool.name = u.Meta.ClaudeCode.ToolName
		}
		// ACP replaces a tool call's content and locations with each update that carries them.
		var content []toolContent
		if json.Unmarshal(u.Content, &content) == nil && content != nil {
			it.tool.content = content
		}
		if u.Locations != nil {
			it.tool.locations = *u.Locations
		}
		if len(u.RawInput) > 0 {
			it.tool.rawInput = u.RawInput
		}

	case "plan":
		t.setPlan(p, u.Entries, "")
	case "plan_update":
		var plan struct {
			Type     string      `json:"type"`
			Entries  []planEntry `json:"entries"`
			Markdown cleanText   `json:"markdown"`
			Content  cleanText   `json:"content"`
		}
		_ = json.Unmarshal(u.Plan, &plan)
		switch {
		case plan.Type == "items":
			t.setPlan(p, plan.Entries, "")
		case plan.Type == "markdown" && plan.Markdown != "":
			t.setPlan(p, nil, plan.Markdown)
		case plan.Type == "markdown":
			t.setPlan(p, nil, plan.Content)
		default:
			t.addUnknown(p, clean(u.SessionUpdate), p.Update)
		}

	case "session_info_update":
		if u.Title != nil && *u.Title != "" {
			t.note(p, "Title set to “"+u.Title.line()+"”", "info")
		}
	case "current_mode_update":
		name := t.modeNames[u.ModeID]
		if name == "" {
			name = clean(u.ModeID).line()
		}
		t.note(p, "Mode changed to "+name, "info")
	case "config_option_update":
		// The update carries every option, and only those that changed are news. The mode is an option
		// too for some lines, which announce it on its own.
		var options []string
		current := map[string]string{}
		for _, o := range u.ConfigOptions {
			current[o.ID] = o.current()
			if before, known := t.options[o.ID]; o.ID != "mode" && (!known || before != o.current()) {
				options = append(options, o.Name.line()+": "+o.currentName())
			}
		}
		t.options = current
		if len(options) > 0 {
			t.note(p, strings.Join(options, " · "), "info")
		}
	case "notice":
		if u.Title != nil {
			t.note(p, u.Title.line(), u.Severity)
		}

	case "compaction_update", "compaction_summary_chunk":
		it := t.touch("compaction:"+u.CompactionID, itemCompaction, p.Subagent)
		if u.SessionUpdate == "compaction_summary_chunk" {
			it.add(u.Content)
			break
		}
		if u.Status != "" {
			it.status = u.Status
		}
		if u.Error != "" {
			it.title = u.Error
		}
		if u.Summary != nil {
			it.parts = nil
			for _, b := range u.Summary {
				it.add(b)
			}
		}

	// The Claude adapter sends the last two in place of subagent_update (spec §9).
	case "subagent_update", "subagent_spawned", "subagent_state_update":
		id := u.SessionID
		if id == "" {
			id = u.SubagentID
		}
		it := t.touch("subagent:"+id, itemSubagent, p.Subagent)
		switch {
		case u.Title != nil && *u.Title != "":
			it.title = *u.Title
		case u.Name != "":
			it.title = u.Name
		}
		if state := subagentState(u.State); state != "" {
			it.status = state
		} else if it.status == "" {
			it.status = "running"
		}

	case "_trestle_too_large":
		t.note(p, fmt.Sprintf("An update (%s) of %s was too large to show.", clean(u.Kind).line(), fileSize(u.Size)), "warning")

	// These describe the composer or what runs between turns, not the conversation.
	case "available_commands_update", "prompt_suggestions_update", "cursor_update", "plan_removed", "usage_update",
		"async_task_spawned", "async_task_progress", "async_task_state_update":
	default:
		t.addUnknown(p, clean(u.SessionUpdate), p.Update)
	}
}

// subagentState reads a state sent as a word, or as an object holding one.
func subagentState(raw json.RawMessage) string {
	var word cleanText
	_ = json.Unmarshal(raw, &word)
	if word == "" {
		var object struct {
			State cleanText `json:"state"`
		}
		_ = json.Unmarshal(raw, &object)
		word = object.State
	}
	return word.line()
}

func (t *transcript) chunk(p sessionNews, role, messageID string, content json.RawMessage) {
	kind := itemMessage
	if role == "thought" {
		kind = itemThought
	}
	id := "message:" + role + ":" + p.Subagent + ":" + messageID
	if messageID == "" {
		// Chunks with no ID belong together until something else comes.
		id = "at:" + p.Position
		if n := len(t.items); n > 0 {
			last := t.items[n-1]
			if last.kind == kind && last.messageID == "" && last.fromUser == (role == "user") && last.subagent == p.Subagent {
				id = last.id
			}
		}
	}
	it := t.touch(id, kind, p.Subagent)
	it.fromUser, it.messageID = role == "user", messageID
	it.add(content)
}

func (it *item) add(content json.RawMessage) {
	block := &contentBlock{}
	if json.Unmarshal(content, block) != nil {
		return
	}
	if block.Type != "text" {
		it.parts = append(it.parts, part{block: block})
		return
	}
	if n := len(it.parts); n == 0 || it.parts[n-1].block != nil {
		it.parts = append(it.parts, part{})
	}
	last := &it.parts[len(it.parts)-1]
	last.text = append(last.text, block.Text...)
}

// setPlan changes the turn's plan in place, or adds the turn's first.
func (t *transcript) setPlan(p sessionNews, entries []planEntry, text cleanText) {
	id := "at:" + p.Position
	for i := len(t.items) - 1; i >= 0; i-- {
		it := t.items[i]
		if it.kind == itemMessage && it.fromUser {
			break
		}
		if it.kind == itemPlan && it.subagent == p.Subagent {
			id = it.id
			break
		}
	}
	it := t.touch(id, itemPlan, p.Subagent)
	it.plan, it.planText = entries, text
}

func (t *transcript) note(p sessionNews, text, tone string) {
	it := t.touch("at:"+p.Position, itemNote, p.Subagent)
	it.title, it.tone = cleanText(text), tone
}

func (t *transcript) addUnknown(p sessionNews, kind cleanText, raw json.RawMessage) {
	it := t.touch("at:"+p.Position, itemUnknown, p.Subagent)
	it.title, it.unknown = kind, raw
}

// hidden is whether an item has nothing to show: its start hasn't loaded, or another item already
// tells it.
func (t *transcript) hidden(it *item) bool {
	if it.startless && (t.earlier != nil || it.kind == itemPermission || it.kind == itemForm) {
		return true
	}
	if it.kind == itemForm {
		var request struct {
			ToolCallID string `json:"toolCallId"`
		}
		_ = json.Unmarshal(it.request, &request)
		tool := t.toolCallOf(it.subagent, request.ToolCallID)
		return tool != nil && tool.tool.name == askUserQuestion
	}
	return false
}

func fileSize(bytes int) string {
	switch {
	case bytes < 1024:
		return fmt.Sprintf("%d bytes", bytes)
	case bytes < 1024*1024:
		return fmt.Sprintf("%.0f KB", float64(bytes)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(bytes)/1024/1024)
}
