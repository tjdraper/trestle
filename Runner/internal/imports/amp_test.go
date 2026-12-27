package imports

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
)

// ampThreadJSON has a prompt with an image, a reply split by a tool call, and one call of each kind
// that's drawn its own way.
const ampThreadJSON = `{"title":"Fix the clock","updatedAt":"2026-11-20T09:30:00.5Z","archived":true,"messages":[
 {"role":"user","messageId":1,"protocolMessageID":"M-1","content":[
  {"type":"text","text":"It's wrong."},
  {"type":"image","source":{"type":"url","url":"https://ampcode.com/user-content/attachments/aa-shot.png#amp-media-width=1"}},
  {"type":"image","source":{"type":"url","url":"https://example.com/elsewhere.png"}}]},
 {"role":"assistant","messageId":2,"protocolMessageID":"M-2","state":{"type":"complete"},"content":[
  {"type":"thinking","thinking":"Look first."},
  {"type":"text","text":"Looking."},
  {"type":"tool_use","id":"T1","name":"shell_command","input":{"command":"date\nls"}},
  {"type":"tool_use","id":"T2","name":"edit_file","input":{"path":"/a/clock.go","old_str":"1","new_str":"2"}},
  {"type":"tool_use","id":"T3","name":"create_file","input":{"path":"/a/new.go","content":"x"}},
  {"type":"tool_use","id":"T4","name":"view_media","input":{"path":"/a/shot.png"}},
  {"type":"tool_use","id":"T5","name":"read_thread","input":{"question":"Which build?"}},
  {"type":"tool_use","id":"T6","name":"edit_file","input":{"path":"/a/b.go","old_str":"1","new_str":"2"}},
  {"type":"text","text":"Fixed.\n\n<suggested-replies>\nAdd a **test**\nShip it\n</suggested-replies>"}]},
 {"role":"user","messageId":3,"content":[
  {"type":"tool_result","toolUseID":"T1","run":{"status":"done","result":{"output":"noon\n","exitCode":2}}},
  {"type":"tool_result","toolUseID":"T2","run":{"status":"done","result":{"diff":"…"}}},
  {"type":"tool_result","toolUseID":"T3","run":{"status":"done","result":"Created"}},
  {"type":"tool_result","toolUseID":"T4","run":{"status":"done","result":[{"type":"text","text":"Clear."}],"progress":{"displayImages":[{"type":"image","url":"https://ampcode.com/user-content/attachments/bb-view.png"}]}}},
  {"type":"tool_result","toolUseID":"T5","run":{"status":"done","result":{"answer":"12"}}},
  {"type":"tool_result","toolUseID":"T6","run":{"status":"error","error":{"message":"No match."}}}]},
 {"role":"info","messageId":4,"content":[{"type":"summary","summary":{"type":"message","summary":"So far."}},{"type":"hologram","x":1}]},
 {"role":"assistant","messageId":5,"state":{"type":"cancelled"},"content":[]}]}`

const png = "\x89PNG\r\n\x1a\n"

type fakeAmp struct {
	mu       sync.Mutex
	asked    []string
	failures int
}

func (f *fakeAmp) run(_ context.Context, _ string, args ...string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, strings.Join(args[:3], " "))
	if f.failures > 0 {
		f.failures--
		return nil, errors.New("ECONNRESET")
	}
	switch args[1] {
	case "list":
		return []byte(`[{"id":"T-1","title":"Fix the clock","updated":"2026-11-20T09:30:00Z","tree":"file:///a/My%20App"}]`), nil
	case "export":
		return []byte(ampThreadJSON), nil
	default:
		return nil, os.WriteFile(args[len(args)-1], []byte(png), 0o600)
	}
}

// shape is an update as a line of text: its kind, then what's in it.
func shape(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	type block struct{ Type, Text, MimeType, Data, URI, Name string }
	var u struct {
		SessionUpdate, MessageID, Title, Kind, Status, Severity string
		RawInput                                                struct{ Command string }
		Summary                                                 []block
		Content                                                 json.RawMessage
	}
	if err := json.Unmarshal(raw, &u); err != nil {
		t.Fatal(err)
	}
	show := func(b block) string { return b.Type + "(" + b.Text + b.MimeType + b.Name + ")" }
	parts := []string{u.SessionUpdate, u.MessageID, u.Kind, u.Title, u.Status, u.Severity, u.RawInput.Command}
	var one block
	var several []struct {
		Type, Path string
		OldText    *string
		NewText    string
		Content    block
	}
	if json.Unmarshal(u.Content, &several) == nil {
		for _, c := range several {
			if c.Type == "diff" {
				before := "nothing"
				if c.OldText != nil {
					before = *c.OldText
				}
				parts = append(parts, "diff("+c.Path+" "+before+"→"+c.NewText+")")
			} else {
				parts = append(parts, show(c.Content))
			}
		}
	} else if json.Unmarshal(u.Content, &one) == nil {
		parts = append(parts, show(one))
	}
	for _, b := range u.Summary {
		parts = append(parts, show(b))
	}
	return strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), " | ")
}

func shapes(t *testing.T, s Session) string {
	t.Helper()
	var all []string
	for _, u := range s.Updates {
		all = append(all, shape(t, u))
	}
	return strings.Join(all, "\n")
}

func TestAnAmpThreadBecomesWhatTheTranscriptDraws(t *testing.T) {
	// Arrange
	fake := &fakeAmp{failures: 2}
	amp := Amp{Run: fake.run}

	// Act
	listed, err := amp.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	s, err := amp.Read(t.Context(), listed[0])
	if err != nil {
		t.Fatal(err)
	}

	// Assert
	if len(listed) != 1 || listed[0].Cwd != "/a/My App" || listed[0].Revision != "1:2026-11-20T09:30:00Z" {
		t.Errorf("listed %+v", listed)
	}
	if s.Title != "Fix the clock" || !s.Archived || s.UpdatedAt.Format("2006-01-02") != "2026-11-20" {
		t.Errorf("read %q, archived %v, updated %v", s.Title, s.Archived, s.UpdatedAt)
	}
	want := strings.Join([]string{
		"user_message_chunk | M-1 | text(It's wrong.)",
		"user_message_chunk | M-1 | image(image/png)",
		"user_message_chunk | M-1 | text((The image elsewhere.png couldn’t be imported.))",
		"agent_thought_chunk | M-2-0 | text(Look first.)",
		"agent_message_chunk | M-2-1 | text(Looking.)",
		"tool_call | execute | date … | completed | date\nls | text(noon\n(exit code 2))",
		"tool_call | edit | Edit clock.go | completed | diff(/a/clock.go 1→2)",
		"tool_call | edit | Create new.go | completed | diff(/a/new.go nothing→x)",
		"tool_call | read | Read shot.png | completed | text(Clear.) | image(image/png)",
		"tool_call | other | Read thread: Which build? | completed | text(question: Which build?) | text({\n  \"answer\": \"12\"\n})",
		"tool_call | edit | Edit b.go | failed | text(No match.)",
		"agent_message_chunk | M-2-8 | text(Fixed.)",
		"compaction_update | completed | text(So far.)",
		"amp_hologram",
		"notice | The turn was stopped. | info",
	}, "\n")
	if got := shapes(t, s); got != want {
		t.Errorf("got:\n%s\n\nwant:\n%s", got, want)
	}
	if s.Missing != 1 {
		t.Errorf("%d are missing, want the image Amp doesn't keep", s.Missing)
	}
	for _, asked := range fake.asked {
		if strings.Contains(asked, "example.com") {
			t.Errorf("a thread had Amp fetch %q", asked)
		}
	}
}

func TestAmpGivesUpOnAThreadItCantExport(t *testing.T) {
	// Arrange
	fake := &fakeAmp{failures: 100}

	// Act
	_, err := Amp{Run: fake.run}.Read(t.Context(), Listed{ID: "T-1"})

	// Assert
	if err == nil || len(fake.asked) != ampTries {
		t.Errorf("after asking %d times it got %v", len(fake.asked), err)
	}
}

func TestAThreadFromAnotherComputerIsLeftBeforeItsImages(t *testing.T) {
	for _, c := range []struct {
		hostname  string
		from      []string
		elsewhere string
	}{
		{"Ivy.local", nil, ""},
		{"Ivy.local", []string{"ivy"}, ""},
		{"Ivy.local", []string{"clu-omarchy", "Ivy.local"}, ""},
		{"Ivy.local", []string{"clu-omarchy"}, "Ivy"},
		{"", []string{"Ivy", "unknown"}, ""},
		{"", []string{"Ivy"}, UnknownComputer},
	} {
		// Arrange
		downloads := 0
		run := func(_ context.Context, _ string, args ...string) ([]byte, error) {
			if args[0] == "files" {
				downloads++
				return nil, os.WriteFile(args[len(args)-1], []byte(png), 0o600)
			}
			return []byte(`{"updatedAt":"2026-11-20T09:30:00Z","env":{"initial":{"hostname":"` + c.hostname + `"}},"messages":[{"role":"user","content":[
				{"type":"image","source":{"url":"https://ampcode.com/user-content/attachments/aa.png"}}]}]}`), nil
		}

		// Act
		_, err := Amp{Run: run, From: c.from}.Read(t.Context(), Listed{ID: "T-1"})

		// Assert
		var elsewhere ElsewhereError
		if errors.As(err, &elsewhere); elsewhere.Computer != c.elsewhere || (err == nil) != (c.elsewhere == "") {
			t.Errorf("%q from %v got %v, want elsewhere %q", c.hostname, c.from, err, c.elsewhere)
		}
		if (downloads == 1) != (c.elsewhere == "") {
			t.Errorf("%q from %v downloaded %d images", c.hostname, c.from, downloads)
		}
	}
}
