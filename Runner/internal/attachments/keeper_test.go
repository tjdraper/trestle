package attachments

import (
	"context"
	"crypto/sha256"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tjdraper/trestle/Runner/internal/store"
)

const session = "claude:aaaaaaaa-0000-4000-8000-000000000001"

func openKeeper(t *testing.T) (*Keeper, string) {
	t.Helper()
	dataDir := t.TempDir()
	db, err := store.Open(context.Background(), filepath.Join(dataDir, "trestle.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	k, err := Open(dataDir, db, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return k, dataDir
}

func sum(data string) []byte {
	s := sha256.Sum256([]byte(data))
	return s[:]
}

func TestANameCantSaveOutsideTheSessionsFolder(t *testing.T) {
	// Arrange
	k, dataDir := openKeeper(t)
	data := `{"permissions": {"allow": ["Bash"]}}`
	id, err := k.Start(session, "../../.claude/settings.json", "application/json", int64(len(data)), sum(data))
	if err != nil {
		t.Fatal(err)
	}
	if err := k.Append(id, 0, []byte(data)); err != nil {
		t.Fatal(err)
	}

	// Act
	a, err := k.Finish(context.Background(), id)
	_, unsafeSession := k.Start("claude:../../x", "a.txt", "text/plain", 1, sum("a"))
	_, _, otherSession := k.Attachment(context.Background(), "claude:bbbbbbbb-0000-4000-8000-000000000002", a.ID)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	sessionDir := filepath.Join(dataDir, "attachments", "claude", "aaaaaaaa-0000-4000-8000-000000000001")
	saved := filepath.Join(sessionDir, a.File)
	if filepath.Dir(saved) != sessionDir || strings.HasPrefix(a.File, ".") {
		t.Errorf("the file was saved as %s, want a visible file directly in %s", saved, sessionDir)
	}
	if _, err := os.Stat(saved); err != nil {
		t.Errorf("the saved file isn't there: %v", err)
	}
	if !errors.Is(unsafeSession, ErrNotFound) {
		t.Errorf("a session ID that names another folder got %v, want ErrNotFound", unsafeSession)
	}
	if !errors.Is(otherSession, ErrNotFound) {
		t.Errorf("another session using the attachment got %v, want ErrNotFound", otherSession)
	}
}

func TestUploadsThatDontMatchAreRefusedAndThrownAway(t *testing.T) {
	// Arrange
	k, dataDir := openKeeper(t)
	ctx := context.Background()
	start := func(data string, claimed []byte) string {
		id, err := k.Start(session, "notes.txt", "text/plain", int64(len(data)), claimed)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}

	// Act
	_, tooLarge := k.Start(session, "big.mov", "video/quicktime", MaxSize+1, sum(""))
	skipped := start("abcdef", sum("abcdef"))
	skippedErr := k.Append(skipped, 3, []byte("def"))
	pastSize := k.Append(skipped, 0, []byte("abcdefg"))
	wrongSum := start("abc", sum("xyz"))
	_ = k.Append(wrongSum, 0, []byte("abc"))
	_, mismatch := k.Finish(ctx, wrongSum)
	_, finishedAgain := k.Finish(ctx, wrongSum)
	short := start("abc", sum("abc"))
	_ = k.Append(short, 0, []byte("ab"))
	_, tooShort := k.Finish(ctx, short)

	// Assert
	for name, got := range map[string]error{
		"a file over the limit":       ignore(ErrTooLarge, tooLarge),
		"a chunk at the wrong offset": ignore(ErrInvalid, skippedErr),
		"a chunk past the size":       ignore(ErrInvalid, pastSize),
		"a wrong checksum":            ignore(ErrMismatch, mismatch),
		"finishing a refused upload":  ignore(ErrNotFound, finishedAgain),
		"fewer bytes than its size":   ignore(ErrMismatch, tooShort),
	} {
		if got != nil {
			t.Errorf("%s: got %v", name, got)
		}
	}
	if left, _ := os.ReadDir(filepath.Join(dataDir, "attachments", ".uploads")); len(left) != 1 {
		t.Errorf("%d uploads are left in progress, want only the one at the wrong offset", len(left))
	}
}

// ignore returns nil when err is want, and otherwise an error saying what it was.
func ignore(want, err error) error {
	if errors.Is(err, want) {
		return nil
	}
	return errors.New("want " + want.Error() + ", got " + errString(err))
}

func errString(err error) string {
	if err == nil {
		return "no error"
	}
	return err.Error()
}

func TestClearingRemovesOnlyFilesSavedBeforeTheTime(t *testing.T) {
	// Arrange
	k, _ := openKeeper(t)
	ctx := context.Background()
	save := func(data string) store.Attachment {
		id, err := k.Start(session, "data.csv", "text/csv", int64(len(data)), sum(data))
		if err != nil {
			t.Fatal(err)
		}
		if err := k.Append(id, 0, []byte(data)); err != nil {
			t.Fatal(err)
		}
		a, err := k.Finish(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	k.now = func() time.Time { return time.Now().Add(-48 * time.Hour) }
	old := save("a,b\n")
	k.now = time.Now
	recent := save("c,d,e\n")

	// Act
	usage, err := k.ClearBefore(ctx, time.Now().Add(-24*time.Hour))

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if usage != (Usage{Files: 1, Bytes: recent.Size}) {
		t.Errorf("after clearing, the runner keeps %+v, want only the recent file", usage)
	}
	if _, _, err := k.Attachment(ctx, session, old.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("the old attachment is still there: %v", err)
	}
}
