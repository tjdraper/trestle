package cli

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/client"
	"github.com/tjdraper/trestle/Runner/internal/search"
	"github.com/tjdraper/trestle/Runner/internal/socket"
	"github.com/tjdraper/trestle/Runner/internal/store"
)

// withSearch gives a runner its search index, which indexes each turn as it ends.
func withSearch(t *testing.T) func(*socket.Server, *store.Store) {
	return func(server *socket.Server, db *store.Store) {
		index := search.New(db, server.Sessions, slog.New(slog.DiscardHandler))
		server.Sessions.TurnEnded = index.TurnEnded
		server.Search = index
		go index.Run(t.Context())
	}
}

func TestAgentOnOneRunnerDrivesAnotherThroughItsRunner(t *testing.T) {
	// Arrange
	ivyPath := startPairableRunner(t, "Ivy", "queued.json", withSearch(t))
	cluPath := startPairableRunner(t, "Clu", "idle.json", withSearch(t))
	ivy := Env{Terminal: true, SocketPath: ivyPath, Version: "test", Platform: "macOS"}
	cluDir := t.TempDir()
	// The agent has no terminal, and Clu's CLI never paired with Ivy itself, so everything it does
	// on Ivy goes through Clu's runner.
	agent := Env{SocketPath: cluPath, Version: "test", Platform: "Linux", DataDir: cluDir, Getenv: func(name string) string {
		return map[string]string{"TRESTLE_LINE": "claude", "TRESTLE_SESSION_ENV": "CLAUDE_CODE_SESSION_ID", "CLAUDE_CODE_SESSION_ID": "c1u0"}[name]
	}}
	cluPerson := agent
	cluPerson.Terminal = true
	run := func(env Env, stdin string, args ...string) result {
		return runWith(&lockedBuffer{}, env, stdin, args...)
	}
	cwd := t.TempDir()

	// Act
	windowWhileNotAllowed := run(ivy, "y\n", "pair", "--for-runner")
	allowedByAgent := run(agent, "y\n", "--runner", "ivy", "status")
	allowWithoutTerminal := run(Env{SocketPath: ivyPath, Version: "test", Platform: "macOS"}, "y\n", "runners", "allow")
	allowed := run(ivy, "y\n", "runners", "allow")
	code, window := openWindow(t, ivy, "y\n", "--for-runner")
	paired := run(agent, "", "pair", "--as-runner", code)
	opened := <-window

	// The agent starts a session on Ivy and follows it, while a turn there waits on a person.
	followOut := &lockedBuffer{}
	followDone := make(chan result, 1)
	go func() {
		followDone <- runWith(followOut, agent, "", "--runner", "ivy", "new", "--follow", "--json", "--cwd", cwd, "clean up")
	}()
	followOut.waitFor(t, "permission/requested")
	answeredThroughRunner := run(cluPerson, "1\ny\n", "--runner", "ivy", "answer", sessionA)
	report := run(agent, "", "--runner", "ivy", "send", sessionA, "the report")
	deleted := run(agent, "", "--runner", "ivy", "delete", "--yes", sessionA)
	answeredAtIvy := run(ivy, "1\ny\n", "answer", sessionA)
	followed := <-followDone
	shown := waitForOutput(t, "Got the report.", func() result { return run(agent, "", "--runner", "ivy", "show", sessionA) })
	// The index takes in a turn moments after it ends.
	searched := waitForOutput(t, `"runner":"Ivy"`, func() result { return run(agent, "", "search", "--all", "--json", "report") })
	self := run(agent, "", "self", "--json")

	disallowed := run(ivy, "", "runners", "disallow")
	afterDisallowing := run(agent, "", "--runner", "ivy", "status")
	forgot := run(agent, "", "runners", "forget", "ivy")
	afterForgetting := run(agent, "", "--runner", "ivy", "status")

	// Assert
	if windowWhileNotAllowed.code != exitFailed || !strings.Contains(windowWhileNotAllowed.stderr, "trestle runners allow") {
		t.Errorf("a window for a runner before runners are allowed exited %d: %q", windowWhileNotAllowed.code, windowWhileNotAllowed.stderr)
	}
	if allowedByAgent.code != exitFailed || !strings.Contains(allowedByAgent.stderr, "has paired with ivy") {
		t.Errorf("reaching Ivy before pairing exited %d: %q", allowedByAgent.code, allowedByAgent.stderr)
	}
	if allowWithoutTerminal.code != exitNeedsPerson {
		t.Errorf("allowing runners without a terminal exited %d, want %d", allowWithoutTerminal.code, exitNeedsPerson)
	}
	if allowed.code != 0 || paired.code != 0 || !strings.Contains(paired.stdout, "Clu's runner paired with Ivy") {
		t.Fatalf("allowing and pairing exited %d and %d: %q %q", allowed.code, paired.code, allowed.stderr, paired.stdout+paired.stderr)
	}
	if opened.code != 0 || !strings.Contains(opened.stdout, "Paired Clu (") {
		t.Errorf("the window exited %d: %q", opened.code, opened.stdout)
	}
	if followed.code != 0 || !strings.Contains(followed.stdout, `"stopReason":"end_turn"`) {
		t.Errorf("new --follow through Clu's runner exited %d: %q %q", followed.code, followed.stdout, followed.stderr)
	}
	// A person at Clu, going through Clu's runner, is still refused by Ivy: a runner never answers.
	if answeredThroughRunner.code != exitNeedsPerson || !strings.Contains(answeredThroughRunner.stderr, "runner acting for another computer") {
		t.Errorf("answering through Clu's runner exited %d: %q", answeredThroughRunner.code, answeredThroughRunner.stderr)
	}
	if deleted.code != exitNeedsPerson {
		t.Errorf("deleting through Clu's runner exited %d: %q, want %d", deleted.code, deleted.stderr, exitNeedsPerson)
	}
	if report.code != 0 || !strings.Contains(report.stdout, "Queued.") {
		t.Errorf("sending mid-turn exited %d: %q %q", report.code, report.stdout, report.stderr)
	}
	if answeredAtIvy.code != 0 {
		t.Errorf("answering at Ivy exited %d: %q", answeredAtIvy.code, answeredAtIvy.stderr)
	}
	if !strings.Contains(shown.stdout, "> the report") {
		t.Errorf("show printed %q, want the queued report after the first turn", shown.stdout)
	}
	var found struct {
		Hits []struct {
			Runner  string `json:"runner"`
			Session struct {
				SessionID string `json:"sessionId"`
			} `json:"session"`
		} `json:"hits"`
		Unreachable []any `json:"unreachable"`
	}
	if err := json.Unmarshal([]byte(searched.stdout), &found); err != nil || searched.code != 0 {
		t.Fatalf("search --all exited %d: %q %q", searched.code, searched.stdout, searched.stderr)
	}
	if len(found.Hits) == 0 || found.Hits[0].Runner != "Ivy" || found.Hits[0].Session.SessionID != sessionA || len(found.Unreachable) != 0 {
		t.Errorf("search --all found %+v, want Ivy's session, with every runner reached", found)
	}
	if !strings.Contains(self.stdout, `"runner":"Clu"`) || !strings.Contains(self.stdout, `"sessionId":"claude:c1u0"`) ||
		!strings.Contains(self.stdout, `"link":"trestle://session/`) || !strings.Contains(self.stdout, `/claude:c1u0"`) {
		t.Errorf("self printed %q %q", self.stdout, self.stderr)
	}
	// Through the relay, the link names Ivy by the key Clu's runner pinned, which is the one Ivy reports.
	if link := `"link":"` + sessionLink(reportedKeyHash(t, ivyPath), sessionA) + `"`; !strings.Contains(followed.stdout, link) {
		t.Errorf("new through Clu's runner printed %q, want %s", followed.stdout, link)
	}
	if disallowed.code != 0 || afterDisallowing.code != exitNoRunner || !strings.Contains(afterDisallowing.stderr, "refused this runner") {
		t.Errorf("after disallowing runners, reaching Ivy exited %d: %q", afterDisallowing.code, afterDisallowing.stderr)
	}
	if forgot.code != 0 || afterForgetting.code != exitFailed {
		t.Errorf("forgetting exited %d, then reaching Ivy exited %d: %q", forgot.code, afterForgetting.code, afterForgetting.stderr)
	}
}

// reportedKeyHash is the key hash the runner at a socket reports in its answer to hello.
func reportedKeyHash(t *testing.T, socketPath string) string {
	t.Helper()
	c, err := client.Dial(t.Context(), socketPath, client.Hello{Name: "test", Version: "test", Platform: "macOS"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	return c.Runner().KeyHash
}

// waitForOutput runs a command until its output holds want.
func waitForOutput(t *testing.T, want string, command func() result) result {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for {
		r := command()
		if strings.Contains(r.stdout, want) || ctx.Err() != nil {
			return r
		}
		time.Sleep(20 * time.Millisecond)
	}
}
