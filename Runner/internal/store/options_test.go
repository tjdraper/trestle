package store

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestSessionOptionsKeepTheirOrderAndGoWithTheSession(t *testing.T) {
	// Arrange
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "trestle.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	kept := KeptOptions{
		ModeID:  "auto",
		Options: []SessionOption{{ID: "model", Value: "haiku"}, {ID: "effort", Value: "low"}},
		KeptAt:  time.UnixMilli(1_766_000_000_000),
	}

	// Act
	if err := s.KeepSessionOptions(ctx, "claude:a", kept); err != nil {
		t.Fatal(err)
	}
	got, found, err := s.SessionOptions(ctx, "claude:a")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ForgetSession(ctx, "claude:a"); err != nil {
		t.Fatal(err)
	}
	_, foundAfter, err := s.SessionOptions(ctx, "claude:a")

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if !found || !reflect.DeepEqual(got, kept) {
		t.Errorf("read back %+v, found %v, want %+v", got, found, kept)
	}
	if foundAfter {
		t.Error("a deleted session's options were still kept")
	}
}
