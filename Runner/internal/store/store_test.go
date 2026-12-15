package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestOpenAppliesOnlyMigrationsNotYetApplied(t *testing.T) {
	// Arrange
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "trestle.db")
	first := []string{"CREATE TABLE a (n INTEGER)"}
	s, err := open(ctx, path, first)
	if err != nil {
		t.Fatalf("first open: %v", err)
	}
	if _, err := s.db.ExecContext(ctx, "INSERT INTO a VALUES (7)"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	// Act
	// Running the first migration again would fail, since table a exists.
	s, err = open(ctx, path, append(first, "CREATE TABLE b (n INTEGER)", "INSERT INTO b SELECT n * 2 FROM a"))

	// Assert
	if err != nil {
		t.Fatalf("second open: %v", err)
	}
	defer func() { _ = s.Close() }()
	var version, n int
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRowContext(ctx, "SELECT n FROM b").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if version != 3 || n != 14 {
		t.Errorf("user_version %d and b.n %d, want 3 and 14", version, n)
	}
}

func TestOpenRefusesDatabaseFromNewerRunner(t *testing.T) {
	// Arrange
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "trestle.db")
	s, err := open(ctx, path, []string{"CREATE TABLE a (n INTEGER)", "CREATE TABLE b (n INTEGER)"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	// Act
	_, err = open(ctx, path, []string{"CREATE TABLE a (n INTEGER)"})

	// Assert
	if !errors.Is(err, ErrNewerStore) {
		t.Errorf("open returned %v, want ErrNewerStore", err)
	}
}

func TestOpenRollsBackFailedMigration(t *testing.T) {
	// Arrange
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "trestle.db")

	// Act
	_, err := open(ctx, path, []string{"CREATE TABLE a (n INTEGER); CREATE TABLE a (n INTEGER)"})

	// Assert
	if err == nil {
		t.Fatal("open succeeded with a failing migration")
	}
	s, err := open(ctx, path, []string{"CREATE TABLE a (n INTEGER)"})
	if err != nil {
		t.Fatalf("open after the failure: %v", err)
	}
	_ = s.Close()
}

func TestOpenCreatesDatabaseOnlyItsUserCanRead(t *testing.T) {
	// Arrange
	path := filepath.Join(t.TempDir(), "trestle.db")

	// Act
	s, err := Open(context.Background(), path)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("database mode %o, want 600", mode)
	}
}

func TestFavoritesKeepTheOrderTheyAreGiven(t *testing.T) {
	// Arrange
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "trestle.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	ids := map[string]int64{}
	for _, path := range []string{"/a", "/b", "/c", "/d"} {
		p, err := s.ProjectFor(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		ids[path] = p.ID
	}
	for _, path := range []string{"/c", "/a", "/b"} {
		if _, err := s.SetFavorite(ctx, ids[path], true); err != nil {
			t.Fatal(err)
		}
	}

	// Act
	// Another device's order names /b, /d, which isn't a favorite, and /c, and leaves /a out.
	if err := s.OrderFavorites(ctx, []int64{ids["/b"], ids["/d"], ids["/c"]}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetFavorite(ctx, ids["/c"], false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetFavorite(ctx, ids["/c"], true); err != nil {
		t.Fatal(err)
	}
	projects, err := s.Projects(ctx)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range projects {
		got = append(got, fmt.Sprintf("%s %t", p.Path, p.Favorite))
	}
	want := []string{"/b true", "/a true", "/c true", "/d false"}
	if !slices.Equal(got, want) {
		t.Errorf("projects %q, want %q", got, want)
	}
}
