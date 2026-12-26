package tui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/tjdraper/trestle/Runner/internal/client"
)

func event(position int, update string) client.Notification {
	return client.Notification{
		Method: "session/event",
		Params: json.RawMessage(fmt.Sprintf(`{"sessionId":"claude:a","position":"s:%d","update":%s}`, position, update)),
	}
}

func message(position int, role, id, text string) client.Notification {
	quoted, _ := json.Marshal(text)
	return event(position, fmt.Sprintf(`{"sessionUpdate":%q,"messageId":%q,"content":{"type":"text","text":%s}}`, role+"_message_chunk", id, quoted))
}

// drawn is a whole transcript's text at a width, without styling.
func drawn(tr *transcript, width int) string {
	v := newTranscriptView()
	v.transcript, v.width = tr, width
	items := v.shown()
	var rows []string
	for i := range items {
		for _, r := range v.rows(items, i) {
			rows = append(rows, plainText(r.text))
		}
	}
	return strings.Join(rows, "\n")
}

func drawMarkdown(text string, width int) []row { return (*elements)(nil).markdown(text, width, false) }

func drawnMarkdown(text string, width int) string {
	var rows []string
	for _, r := range drawMarkdown(text, width) {
		rows = append(rows, strings.TrimRight(plainText(r.text), " "))
	}
	return strings.Join(rows, "\n")
}

func fixtureNotifications(t *testing.T, path string) []client.Notification {
	t.Helper()
	data, err := os.ReadFile(path) //nolint:gosec // G304: a fixture in this repository.
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Exchange []struct {
			From    string              `json:"from"`
			Message client.Notification `json:"message"`
		} `json:"exchange"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	var out []client.Notification
	for _, m := range fixture.Exchange {
		if m.From == "runner" && m.Message.Method != "" {
			out = append(out, m.Message)
		}
	}
	return out
}

func TestEveryFixtureDraws(t *testing.T) {
	t.Parallel()

	paths, _ := filepath.Glob(filepath.Join("..", "..", "..", "Protocol", "fixtures", "*.json"))
	if len(paths) == 0 {
		t.Fatal("no fixtures")
	}
	for _, path := range paths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			// Arrange
			tr := newTranscript(nil)

			// Act
			for _, n := range fixtureNotifications(t, path) {
				tr.apply(n)
			}

			// Assert
			for _, width := range []int{20, 100} {
				if text := drawn(tr, width); len(tr.items) > 0 && strings.TrimSpace(text) == "" {
					t.Errorf("%d items drew nothing at %d columns", len(tr.items), width)
				}
			}
		})
	}
}

func TestUnknownElementShowsItsKindAndJSON(t *testing.T) {
	t.Parallel()

	// Arrange
	tr := newTranscript(nil)

	// Act
	tr.apply(event(1, `{"sessionUpdate":"hologram","shape":"cube"}`))

	// Assert
	text := drawn(tr, 80)
	for _, want := range []string{"Unknown content: hologram", `"shape": "cube"`} {
		if !strings.Contains(text, want) {
			t.Errorf("the unknown element doesn't show %q:\n%s", want, text)
		}
	}
}

func TestEarlierEventsJoinWhatIsAlreadyThere(t *testing.T) {
	t.Parallel()

	// Arrange
	all := []client.Notification{
		message(1, "user", "m1", "Fix it"),
		event(2, `{"sessionUpdate":"plan","entries":[{"content":"Look","status":"in_progress"}]}`),
		event(3, `{"sessionUpdate":"tool_call","toolCallId":"t1","title":"make test","kind":"execute","status":"pending"}`),
		message(4, "agent", "m2", "Looking"),
		event(5, `{"sessionUpdate":"plan","entries":[{"content":"Look","status":"completed"}]}`),
		event(6, `{"sessionUpdate":"tool_call_update","toolCallId":"t1","status":"failed","content":[{"type":"content","content":{"type":"text","text":"no rule"}}]}`),
		message(7, "agent", "m2", " again"),
	}
	whole := newTranscript(nil)
	for _, n := range all {
		whole.apply(n)
	}
	want := drawn(whole, 80)

	for cut := range all {
		// Act
		before := "s:1"
		late := newTranscript(&before)
		for _, n := range all[cut:] {
			late.apply(n)
		}
		got := drawn(late.withEarlier(all[:cut], nil), 80)

		// Assert
		if got != want {
			t.Errorf("split at %d drew:\n%s\nwant:\n%s", cut, got, want)
		}
	}
}

func TestReopeningAfterASubagentAddsOnlyThePromptAndReply(t *testing.T) {
	t.Parallel()

	// Arrange
	all := fixtureNotifications(t, filepath.Join("..", "..", "..", "Protocol", "fixtures", "24-reopening-after-a-subagent.json"))
	opened := func(earlier *string) *transcript {
		tr := newTranscript(earlier)
		tr.opened("Add a README")
		return tr
	}
	notes := func(tr *transcript) (out []string) {
		for _, row := range strings.Split(drawn(tr, 100), "\n") {
			if row = strings.TrimLeft(row, " ┊"); strings.HasPrefix(row, "· ") || strings.HasPrefix(row, "↳ ") {
				out = append(out, row)
			}
		}
		return out
	}
	whole := opened(nil)
	for _, n := range all {
		whole.apply(n)
	}

	// Assert
	want := []string{
		"↳ Subagent “Find the store” completed", "· Subagent “Find the store” model: Haiku 5.5",
		"↳ Subagent “Find the reader” running", "· Subagent “Find the reader” model: Haiku 5.5",
		"· Subagent “Find the reader” model: Opus 5.6", "· Title set to “Where notes are kept”",
	}
	if got := notes(whole); !slices.Equal(got, want) {
		t.Fatalf("whole, it shows\n%s", strings.Join(got, "\n"))
	}
	for cut := range all {
		// Act
		before := "s:1"
		late := opened(&before)
		for _, n := range all[cut:] {
			late.apply(n)
		}
		early, joined := notes(late), notes(late.withEarlier(all[:cut], nil))

		// Assert
		for _, note := range early {
			if !slices.Contains(want, note) {
				t.Errorf("cut at %d, before the rest loads it shows %q", cut, note)
			}
		}
		if !slices.Equal(joined, want) {
			t.Errorf("cut at %d, it shows\n%s", cut, strings.Join(joined, "\n"))
		}
	}
}

func TestToolCallWithoutItsStartWaitsForIt(t *testing.T) {
	t.Parallel()

	// Arrange
	before := "s:1"
	tr := newTranscript(&before)

	// Act
	tr.apply(event(2, `{"sessionUpdate":"tool_call_update","toolCallId":"t1","status":"completed"}`))

	// Assert
	if text := drawn(tr, 80); text != "" {
		t.Errorf("a tool call whose start hasn't loaded drew %q", text)
	}
}

func TestAnEventSentTwiceShowsOnce(t *testing.T) {
	t.Parallel()

	// Arrange
	tr := newTranscript(nil)
	n := message(1, "agent", "m1", "Once")

	// Act
	tr.apply(n)
	tr.apply(n)

	// Assert
	if text := drawn(tr, 80); strings.Count(text, "Once") != 1 {
		t.Errorf("drew %q", text)
	}
}

func TestAgentTextCannotControlTheTerminal(t *testing.T) {
	t.Parallel()

	attacks := []string{
		"\x1b]52;c;ZXZpbA==\x07", "\x1b[2J\x1b[H", "\u009b2J", "&#27;]52;c;ZXZpbA==&#7;", "&#x1b;[2J", "`&#x1B;[2J`", "[a](http://x/\x1b[2J)",
		"```\n\x1b[2J\n```", "<b>&#155;2J</b>",
	}
	for _, attack := range attacks {
		// Arrange
		tr := newTranscript(nil)
		quoted, _ := json.Marshal(attack)

		// Act
		tr.apply(message(1, "agent", "m1", attack))
		tr.apply(message(2, "user", "m2", attack))
		tr.apply(event(3, `{"sessionUpdate":"tool_call","toolCallId":"t1","title":`+string(quoted)+`,"status":"failed","content":[{"type":"content","content":{"type":"text","text":`+string(quoted)+`}}]}`))
		tr.apply(event(4, `{"sessionUpdate":"novel","text":`+string(quoted)+`}`))
		tr.apply(client.Notification{Method: "permission/requested", Params: json.RawMessage(`{"position":"s:5","permissionId":"p","request":{"toolCall":{"title":` + string(quoted) + `}}}`)})
		v := newTranscriptView()
		v.transcript, v.width, v.height = tr, 80, 100
		screen := strings.Join(v.view(), "\n")

		// Assert
		if strings.Contains(screen, "\x1b]52") || strings.Contains(screen, "\x1b[2J") || strings.Contains(screen, "\x1b[H") || strings.ContainsRune(screen, 0x9b) {
			t.Errorf("%q reached the terminal: %q", attack, screen)
		}
	}
}

func TestTextThatReordersACommandShows(t *testing.T) {
	t.Parallel()

	if got := clean("rm \u202egnp.exe"); !strings.ContainsRune(string(got), '\uFFFD') {
		t.Errorf("clean returned %q, hiding the character that reorders it", got)
	}
}

func TestMarkdownKeepsTagsAsText(t *testing.T) {
	t.Parallel()

	// Act
	text := drawnMarkdown("Use <Button> and `<a>` or <https://example.com>.\n\n```\n<div>\n```", 80)

	// Assert
	for _, want := range []string{"<Button>", "<a>", "https://example.com", "<div>"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is missing from:\n%s", want, text)
		}
	}
	if strings.Contains(text, `\`) {
		t.Errorf("an escape shows in:\n%s", text)
	}
}

func TestScrollingStopsAtBothEndsAndFollowsAtTheLast(t *testing.T) {
	t.Parallel()

	// Arrange
	v := newTranscriptView()
	v.width, v.height = 80, 10
	for i := range 50 {
		v.apply(message(i, "agent", fmt.Sprint("m", i), fmt.Sprint("Message ", i, ".")))
	}
	shows := func(text string) bool { return strings.Contains(ansi.Strip(strings.Join(v.view(), "\n")), text) }

	// Act and assert
	if !shows("Message 49.") {
		t.Fatal("it doesn't open at its end")
	}
	if v.scroll(-20); v.following || shows("Message 49.") {
		t.Error("scrolling up still follows the end")
	}
	v.apply(message(50, "agent", "m50", "Message 50."))
	if shows("Message 50.") {
		t.Error("a new message moved what's being read")
	}
	if v.scroll(-1000); !shows("Message 0.") {
		t.Error("it didn't reach the start")
	}
	if v.scroll(1000); !v.following || !shows("Message 50.") {
		t.Error("it didn't go back to following the end")
	}
	v.selectNext(0)
	v.selectNext(-30)
	if !shows("Message 20.") {
		t.Error("the selected message isn't in view")
	}
}

func TestLongSessionOpensQuickly(t *testing.T) {
	t.Parallel()

	// Arrange
	v := newTranscriptView()
	v.width, v.height = 100, 40

	// Act
	for i := range 5000 {
		v.apply(message(i, "agent", fmt.Sprint("m", i), "Some **Markdown** with `code`.\n\n```go\nfunc main() {}\n```"))
	}
	v.view()

	// Assert
	if len(v.drawn) > 50 {
		t.Errorf("it drew %d items to show one screen", len(v.drawn))
	}
}

func TestDiffShowsChangesWithTheLinesAroundThem(t *testing.T) {
	t.Parallel()

	// Act
	lines, added, removed := diffLines("a\nb\nc\nd\ne\nf\ng\nh\n", "a\nb\nc\nD\ne\nf\ng\nh\ni\n")

	// Assert
	var got strings.Builder
	for _, l := range lines {
		if l.sign == 0 {
			got.WriteString("…|")
		} else {
			got.WriteString(string(l.sign) + l.text + "|")
		}
	}
	if want := " b| c|-d|+D| e| f| g| h|+i|"; got.String() != want {
		t.Errorf("got %q, want %q", got.String(), want)
	}
	if added != 2 || removed != 1 {
		t.Errorf("counted +%d −%d", added, removed)
	}
}

func TestBackgroundTasksAreNotPartOfTheConversation(t *testing.T) {
	t.Parallel()

	// Arrange
	tr := newTranscript(nil)

	// Act
	tr.apply(event(1, `{"sessionUpdate":"async_task_state_update","asyncTaskId":"b1","state":"completed","summary":"Background command completed"}`))
	tr.apply(event(2, `{"sessionUpdate":"usage_update","size":"large"}`))

	// Assert
	if text := drawn(tr, 80); text != "" {
		t.Errorf("drew %q", text)
	}
}
