package tui

import (
	"testing"
	"time"
)

func TestReadingDaysAPersonTypes(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 3, 10, 15, 0, 0, 0, time.Local)
	for text, want := range map[string]string{
		"2026-03-01":        "March 1",
		"mar 1":             "March 1",
		"1 March":           "March 1",
		"Dec 20":            "December 20, 2025",
		"dec 1 to dec 20":   "December 1, 2025 – December 20, 2025",
		"March 9 – March 2": "March 2 – March 9",
		"2026-3-1 - today":  "March 1 – March 10",
		"feb 29":            "",
		"feb 29, 2024":      "February 29, 2024",
		"soon":              "",
		"":                  "",
		"dec 1 to":          "",
		"yesterday":         "March 9",
	} {
		// Act
		r, ok := readDays(text, now)

		// Assert
		if got := r.title(now); ok != (want != "") || ok && got != want {
			t.Errorf("%q is %q, %v, want %q", text, got, ok, want)
		}
	}
}

func TestADayGoesFromMidnightToMidnight(t *testing.T) {
	t.Parallel()

	// Arrange
	newYork, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip(err)
	}
	// The clocks went forward on this day, so it's 23 hours long.
	now := time.Date(2026, 3, 8, 15, 0, 0, 0, newYork)
	at := func(day, hour int) time.Time { return time.Date(2026, 3, day, hour, 0, 0, 0, newYork).UTC() }
	for _, c := range []struct {
		days dayRange
		at   time.Time
		want bool
	}{
		{dayRange{kind: today}, at(8, 0), true},
		{dayRange{kind: today}, at(7, 23), false},
		{dayRange{kind: yesterday}, at(7, 23), true},
		{dayRange{kind: yesterday}, at(8, 0), false},
		{dayRange{kind: lastWeek}, at(2, 0), true},
		{dayRange{kind: lastWeek}, at(1, 23), false},
		{dayRange{kind: chosenDays, from: at(5, 0).In(newYork), through: at(6, 0).In(newYork)}, at(6, 23), true},
		{dayRange{kind: chosenDays, from: at(5, 0).In(newYork), through: at(6, 0).In(newYork)}, at(7, 0), false},
		{dayRange{}, at(1, 0), true},
	} {
		// Act
		got := c.days.includes(c.at, now)

		// Assert
		if got != c.want {
			t.Errorf("%v includes %v: %v", c.days.title(now), c.at.In(newYork), got)
		}
	}
}

func TestTheListShowsOnlyTheChosenDaysAndEscapeClearsThemFirst(t *testing.T) {
	t.Parallel()

	// Arrange
	now := time.Now()
	link := &runnerLink{name: "Ivy", sessions: map[string]summary{
		"now":  {SessionID: "now", UpdatedAt: now},
		"asks": {SessionID: "asks", UpdatedAt: now.AddDate(0, 0, -3), State: "waitingOnPerson"},
	}}
	d := newDashboard([]*runnerLink{link})
	d.narrow(link, project{})
	d.key(pressed("t"))
	for _, name := range []string{"t", "o", "d", "a", "y", "enter"} {
		d.key(pressed(name))
	}

	// Act
	shown := d.entries()
	d.key(pressed("esc"))
	afterOne, runner := d.entries(), d.runner
	d.key(pressed("esc"))

	// Assert
	if len(shown) != 1 || shown[0].session.SessionID != "now" {
		t.Errorf("today shows %v", shown)
	}
	if len(afterOne) != 2 || runner != link || d.runner != nil {
		t.Errorf("Escape left %d sessions, with the runner %v, then %v", len(afterOne), runner, d.runner)
	}
}
