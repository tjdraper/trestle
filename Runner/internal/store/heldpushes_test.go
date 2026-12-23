package store

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestAHeldPushIsReplacedByANewerOneAndGoesWithItsSession(t *testing.T) {
	// Arrange
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "trestle.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	first := time.UnixMilli(1_766_000_000_000)
	older := HeldPush{SessionID: "claude:a", What: "Finished", FinishedAt: first}
	newer := HeldPush{SessionID: "claude:a", What: "Failed", FinishedAt: first.Add(time.Second)}
	held := func() []HeldPush {
		t.Helper()
		pushes, err := s.HeldPushes(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return pushes
	}

	// Act
	for _, p := range []HeldPush{older, newer} {
		if err := s.HoldPush(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	dropErr := s.DropHeldPush(ctx, "claude:a", older.FinishedAt)
	kept := held()
	forgetErr := s.ForgetSession(ctx, "claude:a")

	// Assert
	if dropErr != nil || forgetErr != nil {
		t.Fatal(dropErr, forgetErr)
	}
	if !reflect.DeepEqual(kept, []HeldPush{newer}) {
		t.Errorf("held %v, want only the newer, which dropping the older leaves", kept)
	}
	if left := held(); len(left) != 0 {
		t.Errorf("held %v once its session was deleted", left)
	}
}
