package tui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/client"
	"github.com/tjdraper/trestle/Runner/internal/pairedrunners"
)

func TestNoticesSayWhatIsWrongWithARunner(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 26, 15, 0, 0, 0, time.Local)
	later, earlier := now.Add(time.Hour), now.Add(-time.Hour)
	withLine := func(change func(*line)) *runnerLink {
		ln := line{LineID: "claude", Name: "Claude", State: "running"}
		change(&ln)
		return &runnerLink{client: &client.Client{}, lines: []line{ln}}
	}
	limit := func(resets time.Time) func(*line) {
		return func(ln *line) {
			p := quotaPool{PoolID: "weekly", Label: "Weekly limit", State: "exhausted"}
			p.Meters = append(p.Meters, struct {
				Label    cleanText  `json:"label"`
				ResetsAt *time.Time `json:"resetsAt"`
				Status   string     `json:"status"`
			}{"Weekly limit", &resets, "exceeded"})
			ln.Quota.Pools = []quotaPool{p}
		}
	}
	for _, c := range []struct {
		name   string
		link   *runnerLink
		title  string
		detail string
		does   string
	}{
		{"connecting", &runnerLink{}, "", "", ""},
		{"stopped", &runnerLink{err: errors.New("the runner isn't running")}, "Clu isn’t answering", "The runner isn't running. Trestle keeps", "Try again"},
		{"refused", &runnerLink{err: pairedrunners.Refused("Clu refused this computer.")}, "Clu needs pairing again", "refused this computer. Press c", ""},
		{"newer", &runnerLink{err: client.VersionError{RunnerIsNewer: true}}, "This copy of Trestle needs updating", "Clu’s runner is newer", ""},
		{"older", &runnerLink{err: client.VersionError{}}, "Clu’s runner needs updating", "Update Trestle on Clu", ""},
		{"fine", withLine(func(*line) {}), "", "", ""},
		{"missing", withLine(func(ln *line) { ln.State, ln.Harness.LoginShell = "harnessMissing", "fish" }), "Claude isn’t on Clu", "PATH fish sets up", "Check again"},
		{"too old", withLine(func(ln *line) { ln.State, ln.Harness.Version, ln.Harness.Minimum = "harnessTooOld", "2.0", "2.1" }), "Claude on Clu is too old", "version 2.1 or later, and it’s 2.0", "Check again"},
		{"has an update", withLine(func(ln *line) { ln.Harness.Version, ln.Harness.Latest = "2.1", "2.2" }), "Claude 2.2 is available on Clu", "with its own command on Clu", ""},
		{"can be updated", withLine(func(ln *line) { ln.Harness.Version, ln.Harness.Latest, ln.Harness.Updatable = "2.1", "2.2", true }), "Claude 2.2 is available on Clu", "It has 2.1", "Update"},
		{"crashed", withLine(func(ln *line) { ln.State = "crashed" }), "Claude on Clu keeps crashing", "Restarting the runner", ""},
		{"logged out", withLine(func(ln *line) { ln.Login.State = "unauthenticated" }), "Claude on Clu isn’t logged in", "until someone logs in", "Log in"},
		{"at its limit", withLine(limit(later)), "Claude on Clu reached a limit: Weekly limit", "resets at 16:00", ""},
		{"past its limit", withLine(limit(earlier)), "", "", ""},
		{"no folder access", &runnerLink{client: &client.Client{}, projects: []project{{Name: "notes", Access: "denied"}}}, "Trestle can’t open some folders on Clu", "can’t use notes", ""},
	} {
		// Arrange
		c.link.name, c.link.keyHash = "Clu", "k"

		// Act
		got := c.link.notices(now)

		// Assert
		if c.title == "" {
			if len(got) != 0 {
				t.Errorf("%s: %v, want none", c.name, got)
			}
			continue
		}
		if len(got) != 1 || got[0].title != c.title || !strings.Contains(got[0].detail, c.detail) || got[0].does != c.does {
			t.Errorf("%s: got %+v", c.name, got)
		}
	}
}

func TestDismissingFailedPairingsHidesThemUntilAnother(t *testing.T) {
	t.Parallel()

	// Arrange
	now := time.Now()
	link := &runnerLink{name: "Clu", client: &client.Client{}, pairingFailures: &pairingFailures{Count: 3, Latest: now.Add(-time.Hour)}}
	d := newDashboard([]*runnerLink{link})
	d.key(pressed("w"))
	before := d.notices(now)

	// Act
	d.key(pressed("enter"))
	dismissed := d.notices(now)
	link.pairingFailures = &pairingFailures{Count: 4, Latest: now}

	// Assert
	if again := d.notices(now); len(before) != 1 || len(dismissed) != 0 || len(again) != 1 {
		t.Errorf("%d notices before, %d once dismissed, and %d after another", len(before), len(dismissed), len(again))
	}
}

func TestTheLatestNoticeComesFirst(t *testing.T) {
	t.Parallel()

	// Arrange
	ivy, clu := &runnerLink{name: "Ivy", keyHash: "i"}, &runnerLink{name: "Clu", keyHash: "c", err: errors.New("gone")}
	d := newDashboard([]*runnerLink{clu, ivy})
	now := time.Now()
	d.notices(now)

	// Act
	ivy.err = errors.New("gone")
	got := d.notices(now.Add(time.Minute))

	// Assert
	if len(got) != 2 || got[0].title != "Ivy isn’t answering" {
		t.Errorf("got %+v", got)
	}
}
