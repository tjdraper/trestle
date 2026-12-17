package notifications

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/store"
)

var buildsNow = time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)

// atTime has the notifier tell time from at.
func (s *setup) atTime(at *time.Time) {
	s.now = func() time.Time { return *at }
}

func (s *setup) report(t *testing.T, deviceID, version, build string, expires time.Time) {
	t.Helper()
	if err := s.store.DeviceApp(t.Context(), deviceID, &store.AppBuild{Version: version, Build: build, ExpiresAt: &expires}); err != nil {
		t.Fatal(err)
	}
}

func (s *setup) check() {
	s.checkBuilds(s.ctx)
	s.Wait()
}

func alertOf(p received) map[string]any {
	return p.body["aps"].(map[string]any)["alert"].(map[string]any)
}

func trestleOf(p received) map[string]any {
	return p.body["trestle"].(map[string]any)
}

func TestABuild13DaysFromExpiringGetsThe14DayWarningOnceAndANewerBuildClearsIt(t *testing.T) {
	// Arrange
	s := start(t)
	now := buildsNow
	s.atTime(&now)
	s.report(t, phone, "2026.3", "11", now.Add(13*24*time.Hour))

	// Act
	s.check()
	s.check()
	warned := s.apple.received()
	s.report(t, phone, "2026.4", "12", now.Add(90*24*time.Hour))
	now = now.Add(11 * 24 * time.Hour)
	s.check()

	// Assert
	if len(warned) != 2 || s.tokens()[phoneToken] != 1 || s.tokens()[padToken] != 1 {
		t.Fatalf("warned %v, want the phone and the iPad once each", s.tokens())
	}
	for _, p := range warned {
		alert, about := alertOf(p), trestleOf(p)
		if alert["title"] != "Trestle expires in 13 days" || alert["subtitle"] != "Ivy" || about["kind"] != "buildExpiry" {
			t.Errorf("the warning is %v", p.body)
		}
		if p.token == phoneToken && (about["build"] != "11" || alert["body"] != "This TestFlight build, 2026.3 (11), stops opening then. Install a newer one from TestFlight.") {
			t.Errorf("the phone's own warning is %v", p.body)
		}
		if p.token == padToken && (about["build"] != nil || alert["body"] != "The TestFlight build on d_phone, 2026.3 (11), stops opening then. Install a newer one from TestFlight there.") {
			t.Errorf("the iPad's warning about the phone is %v", p.body)
		}
	}
	if warned[0].header.Get("Apns-Collapse-Id") != warned[1].header.Get("Apns-Collapse-Id") {
		t.Error("the warnings about one build collapse differently on each device")
	}
	if got := len(s.apple.received()); got != 2 {
		t.Errorf("after the phone reported a newer build, %d more warnings went out, want none", got-2)
	}
}

func TestEachBuildGetsThe14DayThenThe3DayWarningAndNoneOnceExpired(t *testing.T) {
	// Arrange
	s := start(t)
	now := buildsNow
	s.atTime(&now)
	s.report(t, phone, "2026.3", "11", now.Add(20*24*time.Hour))
	s.report(t, pad, "2026.3", "10", now.Add(2*24*time.Hour+time.Hour))
	if err := s.Choose(t.Context(), pad, store.ChoiceChanges{BuildExpiry: new(false)}); err != nil {
		t.Fatal(err)
	}
	var titles []string
	checkAt := func(at time.Time) {
		now = at
		before := len(s.apple.received())
		s.check()
		for _, p := range s.apple.received()[before:] {
			titles = append(titles, alertOf(p)["title"].(string))
		}
	}

	// Act
	checkAt(buildsNow)
	checkAt(buildsNow.Add(7 * 24 * time.Hour))
	checkAt(buildsNow.Add(17*24*time.Hour + time.Hour))
	checkAt(buildsNow.Add(18 * 24 * time.Hour))
	checkAt(buildsNow.Add(21 * 24 * time.Hour))

	// Assert
	want := []string{"Trestle expires in 3 days", "Trestle expires in 13 days", "Trestle expires in 3 days"}
	if len(titles) != len(want) {
		t.Fatalf("warned %q, want %q", titles, want)
	}
	for i := range want {
		if titles[i] != want[i] {
			t.Errorf("warning %d is %q, want %q", i, titles[i], want[i])
		}
	}
	if tokens := s.tokens(); tokens[padToken] != 0 {
		t.Errorf("the iPad, which turned the warnings off, got %d", tokens[padToken])
	}
}

func TestAWarningNeverGoesOutWhileTurnedOffAndWaitsForAPushKey(t *testing.T) {
	// Arrange
	s := start(t)
	now := buildsNow
	s.atTime(&now)
	s.report(t, phone, "2026.3", "11", now.Add(13*24*time.Hour))
	var enabled atomic.Bool
	s.WatchBuilds(enabled.Load)

	// Act
	s.BuildsChanged()
	time.Sleep(50 * time.Millisecond)
	whileOff := len(s.apple.received())
	if err := s.RemoveKey(); err != nil {
		t.Fatal(err)
	}
	enabled.Store(true)
	s.BuildsChanged()
	time.Sleep(50 * time.Millisecond)
	withoutKey := len(s.apple.received())
	if err := s.SetKey(testKeyID, testTeamID, s.keyText); err != nil {
		t.Fatal(err)
	}
	s.BuildsChanged()

	// Assert
	waitFor(t, func() bool { return len(s.apple.received()) == 2 })
	if whileOff != 0 || withoutKey != 0 {
		t.Errorf("%d warnings went out while turned off, and %d without a key, want none", whileOff, withoutKey)
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal("timed out")
}
