package sessions

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestRestartingRefusesNewTurnsAndWaitsForTheOneUnderWay(t *testing.T) {
	// Arrange
	m := startCoordinator(t, "queued.json")
	ctx := context.Background()
	mac, agent := newFollower("Trestle on macOS", true), newFollower("trestle on CLI", false)
	if _, err := call(func(a Answer) { m.New(ctx, mac, "claude", t.TempDir(), a) }); err != nil {
		t.Fatal(err)
	}
	first := prompt("clean up")
	first.SessionID = sessionA
	if _, err := call(func(a Answer) { m.Prompt(ctx, mac, first, a) }); err != nil {
		t.Fatal(err)
	}
	requested := mac.waitFor(t, "the permission request", func(m message) bool { return m.Method == "permission/requested" })
	report := prompt("the report")
	report.SessionID = sessionA

	// Act
	running := m.StopNewTurns()
	_, refused := call(func(a Answer) { m.Prompt(ctx, agent, report, a) })
	shortWait, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	stillRunning := m.AwaitTurns(shortWait, 10*time.Millisecond)
	outcome, _ := json.Marshal(map[string]string{"outcome": "selected", "optionId": "allow-once"})
	id, _ := requested.Params["permissionId"].(string)
	if _, err := call(func(a Answer) {
		m.AnswerRequest(ctx, mac, AnswerParams{PermissionID: id, Outcome: outcome, ByPerson: true}, false, a)
	}); err != nil {
		t.Fatal(err)
	}
	longWait, cancelLong := context.WithTimeout(ctx, 5*time.Second)
	defer cancelLong()
	afterTurn := m.AwaitTurns(longWait, 10*time.Millisecond)

	// Assert
	if running != 1 {
		t.Errorf("StopNewTurns reported %d turns under way, want 1", running)
	}
	if refused == nil || refused.Code != codeRestarting {
		t.Errorf("a prompt while restarting answered %v, want restarting (%d)", refused, codeRestarting)
	}
	if stillRunning != 1 {
		t.Errorf("waiting while the turn ran returned %d, want 1", stillRunning)
	}
	if afterTurn != 0 {
		t.Errorf("waiting after the turn ended returned %d, want 0", afterTurn)
	}
}
