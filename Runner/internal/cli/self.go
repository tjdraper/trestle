package cli

import (
	"strings"

	"github.com/tjdraper/trestle/Runner/internal/client"
)

// runSelf names the session the command runs in and its runner, from what the runner put in the
// line's environment: the line's ID, and the name of the variable the harness sets to the
// session's own ID, such as Claude Code's CLAUDE_CODE_SESSION_ID. A session passes these to one
// it starts on another runner, so that one can send its result back.
func runSelf(inv *invocation, args []string) error {
	if _, err := inv.parse(inv.flags(true), args, 0, 0); err != nil {
		return err
	}
	if inv.runner != "" {
		return usageError("trestle self names this computer's session, so it takes no --runner")
	}
	getenv := inv.env.Getenv
	if getenv == nil {
		getenv = func(string) string { return "" }
	}
	line, variable := getenv("TRESTLE_LINE"), getenv("TRESTLE_SESSION_ENV")
	harnessID := ""
	if variable != "" {
		harnessID = getenv(variable)
	}
	if line == "" || harnessID == "" {
		return failure("This isn't running in a session a Trestle runner started, or its line can't name its sessions.")
	}
	c, err := inv.connectLocal()
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	runner, session := c.Runner().Name, line+":"+harnessID
	link := sessionLink(c.Runner().KeyHash, session)
	settings := inv.sessionSettings(c, session)
	if inv.json {
		answer := map[string]string{"runner": runner, "sessionId": session}
		if link != "" {
			answer["link"] = link
		}
		for _, s := range settings {
			answer[s.name] = s.value
		}
		return inv.printJSON(answer)
	}
	inv.printf("Runner: %s\nSession: %s\n", runner, session)
	if link != "" {
		inv.printf("Link: %s\n", link)
	}
	if len(settings) > 0 {
		flags := ""
		for _, s := range settings {
			inv.printf("%s: %s\n", capitalized(s.name), s.value)
			flags += " --" + s.name + " " + s.value
		}
		inv.printf("A session like this one starts with:\n  trestle new%s --cwd <folder> <prompt>\n", flags)
	}
	inv.printf("A session on another runner sends this one a message with:\n  trestle --runner %s send %s <message>\n",
		strings.ToLower(runner), session)
	return nil
}

type sessionSetting struct{ name, value string }

// sessionSettings are the session's model, effort, and mode as they are now, which trestle new
// takes, so an agent can start a session like its own. A line that offers none has none.
func (inv *invocation) sessionSettings(c *client.Client, id string) []sessionSetting {
	var opened struct {
		ACP struct {
			ConfigOptions []struct {
				ID           string `json:"id"`
				CurrentValue any    `json:"currentValue"`
			} `json:"configOptions"`
			Modes struct {
				CurrentModeID string `json:"currentModeId"`
			} `json:"modes"`
		} `json:"acp"`
	}
	if c.Call(inv.ctx, "session/open", map[string]any{"sessionId": id, "readOnly": true, "reading": false}, &opened) != nil {
		return nil
	}
	var settings []sessionSetting
	for _, name := range []string{"model", "effort"} {
		for _, option := range opened.ACP.ConfigOptions {
			if value, ok := option.CurrentValue.(string); ok && option.ID == name && value != "" {
				settings = append(settings, sessionSetting{name, value})
			}
		}
	}
	if mode := opened.ACP.Modes.CurrentModeID; mode != "" {
		settings = append(settings, sessionSetting{"mode", mode})
	}
	return settings
}
