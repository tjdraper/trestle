package tui

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/tjdraper/trestle/Runner/internal/client"
)

// offers makes the runner's line offer what the recordings' sessions do, as it would once one had
// started.
func (term *terminal) offers(acp string) {
	term.t.Helper()
	// Until the line has settled, the runner sends it whole again, without this.
	term.settle()
	if err := json.Unmarshal([]byte(acp), &term.app.links[0].lines[0].Offered.ACP); err != nil {
		term.t.Fatal(err)
	}
	term.send(nil)
}

const offeredACP = `{
	"modes": {"currentModeId": "default", "availableModes": [
		{"id": "plan", "name": "Plan"}, {"id": "default", "name": "Manual"}, {"id": "bypassPermissions", "name": "Bypass"}]},
	"configOptions": [
		{"id": "model", "name": "Model", "category": "model", "currentValue": "opus", "options": [{"value": "opus", "name": "Opus"}, {"value": "haiku", "name": "Haiku"}]},
		{"id": "effort", "name": "Effort", "category": "thought_level", "currentValue": "medium", "options": [{"value": "medium", "name": "Medium"}, {"value": "low", "name": "Low"}]}]
}`

// pick opens one of a draft's choices, and picks a row from it by typing.
func (term *terminal) pick(label, typed string) {
	term.t.Helper()
	s := term.app.showing
	for _, c := range s.draftChoices() {
		if c.label == label {
			term.run(c.open())
			term.waitUntil("a picker", func() bool { return s.panel != nil })
			term.typeText(typed)
			term.press("enter")
			return
		}
	}
	term.t.Fatalf("a draft has no %s to choose", label)
}

func TestFirstPromptStartsTheSessionWithItsChoices(t *testing.T) {
	t.Parallel()

	// Arrange
	term := openTerminal(t, "started-with-choices.json")
	term.draftSession()
	term.offers(offeredACP)
	s := term.app.showing

	// Act
	term.pick("Effort", "low")
	term.pick("Model", "haiku")
	term.pick("Mode", "bypass")
	term.waitFor("“Bypass” gives the agent less oversight. Switch to it?")

	// Assert
	if s.draft == nil || s.modeName() != "Manual" {
		t.Fatalf("before it was confirmed, the mode is %q", s.modeName())
	}

	// Act
	term.press("y")
	term.settle()

	// Assert
	if s.id != "" || s.modeName() != "Bypass" {
		t.Fatalf("choosing left the mode at %q, with the session started: %v", s.modeName(), s.id != "")
	}

	// Act
	term.typeText("Go")
	term.press("enter")

	// Assert
	term.waitFor("Done.")
	term.waitFor("Now run the tests")
	if s.draft != nil || s.modeName() != "Bypass" || len(s.changes) != 0 {
		t.Errorf("it started in %q, with %d changes left", s.modeName(), len(s.changes))
	}
	if text := term.text(); !strings.Contains(text, "Haiku") || !strings.Contains(text, "Low") {
		t.Errorf("it didn't start with the model and effort chosen:\n%s", text)
	}
}

func TestSuggestedPromptIsTakenAndNeverSent(t *testing.T) {
	t.Parallel()

	// Arrange
	s := newScreen(t, 100, 30)
	open := s.app.showing
	suggest := func() { open.suggestion = "Now run the tests" }

	// Act
	suggest()
	s.send(pressed("enter"))

	// Assert
	if open.prompt.area.Value() != "" || open.unsent != nil {
		t.Fatal("Return did something with a suggestion")
	}
	s.find("Now run the tests")

	// Act
	s.send(pressed("tab"))
	s.send(pressed("!"))

	// Assert
	if got := open.prompt.area.Value(); got != "Now run the tests!" || open.focus != onComposer {
		t.Errorf("Tab put in %q", got)
	}

	// Act
	s.send(pressed("tab"))

	// Assert
	if open.focus != onTranscript {
		t.Error("with something in the box, Tab didn't go to the transcript")
	}
}

func TestSessionLikeOneWithLessOversightStartsWithoutThat(t *testing.T) {
	t.Parallel()

	// Arrange
	l := line{LineID: "claude", State: "running"}
	l.Oversight.Modes = []string{"plan", "default", "bypassPermissions"}
	if err := json.Unmarshal([]byte(offeredACP), &l.Offered.ACP); err != nil {
		t.Fatal(err)
	}
	link := &runnerLink{name: "Ivy", lines: []line{l}}
	open := newSession(link, summary{SessionID: "claude:a", LineID: "claude", Cwd: "/code/app"})

	for mode, want := range map[string]string{"bypassPermissions": "Manual", "plan": "Plan"} {
		// Act
		open.acp = l.Offered.ACP.with([]change{{option: "model", value: "haiku"}, {value: mode}})
		s := newDraft(open.place())

		// Assert
		if s.modeName() != want || s.acp.valueOf("model") != "haiku" || s.draft.folder != "/code/app" {
			t.Errorf("like one in %s, it starts in %q with %q in %q", mode, s.modeName(), s.acp.valueOf("model"), s.draft.folder)
		}
	}
	if l.Offered.ACP.valueOf("") != "default" || l.Offered.ACP.valueOf("model") != "opus" {
		t.Error("choosing changed what the line offers")
	}
}

func TestDraftThatCannotStartKeepsItsPrompt(t *testing.T) {
	t.Parallel()

	// Arrange
	term := openTerminal(t, "idle.json")
	term.draftSession()
	s := term.app.showing
	s.draft.folder = "/no/such/folder"

	// Act
	term.typeText("Go")
	term.press("enter")

	// Assert
	term.waitFor("Couldn’t start the session")
	if s.draft == nil || s.draft.starting || s.prompt.area.Value() != "Go" {
		t.Errorf("it's a draft: %v, holding %q", s.draft != nil, s.prompt.area.Value())
	}
}

func TestDraftWithoutAFolderAsksForOne(t *testing.T) {
	t.Parallel()

	// Arrange
	term := openTerminal(t, "idle.json")
	term.waitFor("No sessions here")
	term.press("n")
	term.waitFor("New session in")
	term.press("esc")
	term.typeText("Go")

	// Act
	term.press("enter")

	// Assert
	term.waitFor("New session in")
	if got := term.app.showing.prompt.area.Value(); got != "Go" {
		t.Errorf("the prompt is %q", got)
	}
}

func TestChoiceIsKeptThroughADroppedConnectionAndDroppedOnceRefused(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		err  error
		left int
	}{
		"the connection dropped": {client.ErrClosed, 1},
		"the line refused it":    {errors.New("no such model"), 0},
	} {
		// Arrange
		s := newScreen(t, 80, 30).app.showing
		choice := change{option: "model", value: "haiku", name: "Haiku"}
		s.changes = []change{choice}
		s.unsent = &outgoing{key: "k", text: "Go"}

		// Act
		s.sent(promptSent{session: s, prompt: s.unsent, failed: &choice, err: c.err})

		// Assert
		if len(s.changes) != c.left || s.prompt.area.Value() != "Go" || !strings.Contains(s.notice, "Haiku") {
			t.Errorf("when %s, %d choices are left, the box holds %q, and it says %q", name, len(s.changes), s.prompt.area.Value(), s.notice)
		}
	}
}

func TestOptionsStayOpenToChangeMoreThanOne(t *testing.T) {
	t.Parallel()

	// Arrange
	term := openTerminal(t, "started-with-choices.json")
	term.draftSession()
	term.offers(offeredACP)
	s := term.app.showing
	list := func() bool { return s.panel != nil && s.panel == panel(s.settings) }

	// Act
	term.send(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	term.typeText("model")
	term.press("enter")
	term.typeText("haiku")
	term.press("enter")

	// Assert
	if !list() || s.settings.cursor != 1 || s.settings.matching()[1].detail != "Haiku" {
		t.Fatalf("after changing the model, the options aren't open on it:\n%s", term.text())
	}

	// Act
	term.press("down", "enter", "esc", "up", "up", "enter")
	term.typeText("bypass")
	term.press("enter", "y")

	// Assert
	if !list() || s.modeName() != "Bypass" {
		t.Fatalf("after confirming a mode, it's %q, with the options open: %v", s.modeName(), list())
	}

	// Act
	term.press("esc")

	// Assert
	if s.panel != nil || s.settings != nil {
		t.Error("Escape didn't close the options")
	}

	// Act
	term.press("shift+tab", "esc")

	// Assert
	if s.panel != nil {
		t.Error("the mode's own key left the options open")
	}
}
