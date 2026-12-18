package cli

import "strings"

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
	if inv.json {
		answer := map[string]string{"runner": runner, "sessionId": session}
		if link != "" {
			answer["link"] = link
		}
		return inv.printJSON(answer)
	}
	inv.printf("Runner: %s\nSession: %s\n", runner, session)
	if link != "" {
		inv.printf("Link: %s\n", link)
	}
	inv.printf("A session on another runner sends this one a message with:\n  trestle --runner %s send %s <message>\n",
		strings.ToLower(runner), session)
	return nil
}
