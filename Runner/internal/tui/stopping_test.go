package tui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/tjdraper/trestle/Runner/internal/socket/sockettest"
)

// stoppable is a recording of a turn that runs until it's cancelled, and then ends.
func stoppable(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(recording("stopped-and-sent.json"))
	if err != nil {
		t.Fatal(err)
	}
	type step struct {
		From    string         `json:"from"`
		Message map[string]any `json:"message"`
	}
	var all struct {
		Runs [][]step `json:"runs"`
	}
	if err := json.Unmarshal(data, &all); err != nil {
		t.Fatal(err)
	}
	// Leaves out the title the recording waits for, and the prompt after it.
	all.Runs[0] = slices.DeleteFunc(all.Runs[0], func(s step) bool { return s.Message["id"] == 4.0 || s.Message["id"] == 5.0 })
	for i, s := range all.Runs[0] {
		if update, ok := s.Message["params"].(map[string]any); ok && s.From == "agent" && strings.Contains(string(mustJSON(t, update)), "agent_message_chunk") {
			all.Runs[0] = all.Runs[0][:i]
			break
		}
	}
	return write(t, filepath.Join(t.TempDir(), "stoppable.json"), string(mustJSON(t, all)), 0o600)
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestStoppingATurn(t *testing.T) {
	t.Parallel()

	for name, stop := range map[string]func(*terminal){
		"with Esc twice in the prompt": func(term *terminal) {
			term.press("esc")
			term.waitFor("Press Esc again to stop the agent.")
			if !term.app.showing.busy() {
				t.Error("one Esc stopped it")
			}
			term.press("esc")
		},
		"with Esc twice in the transcript": func(term *terminal) { term.press("tab", "esc", "esc") },
		"with a click": func(term *terminal) {
			for y, r := range strings.Split(term.text(), "\n") {
				if before, _, ok := strings.Cut(r, "Stop (Esc Esc)"); ok {
					x := ansi.StringWidth(before)
					term.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
					term.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y})
					return
				}
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// Arrange
			term := newTerminal(t, sockettest.Start(t, "Ivy", stoppable(t)))
			term.startSession()
			if strings.Contains(term.text(), "Stop (Esc Esc)") {
				t.Error("it offers to stop before anything runs")
			}
			term.typeText("clean up")
			term.press("enter")
			term.waitFor("sleep 30")
			term.waitFor("Stop (Esc Esc)")

			// Act
			stop(term)

			// Assert
			term.waitUntil("the turn stopped", func() bool { return !term.app.showing.busy() })
			if strings.Contains(term.text(), "Stop (Esc Esc)") {
				t.Error("it still offers to stop")
			}
		})
	}
}
