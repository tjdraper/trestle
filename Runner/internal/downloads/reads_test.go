package downloads

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func newReads(t *testing.T) (*Reads, *clock) {
	t.Helper()
	c := &clock{t: time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)}
	r := New(slog.New(slog.DiscardHandler), c.now)
	t.Cleanup(r.Close)
	return r, c
}

func write(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func reason(err error) string {
	var unreadable *UnreadableError
	if errors.As(err, &unreadable) {
		return unreadable.Reason
	}
	return ""
}

func TestAFileIsReadInChunksAndTheReadEndsAfterTheLast(t *testing.T) {
	// Arrange
	r, _ := newReads(t)
	data := bytes.Repeat([]byte("trestle!"), ChunkSize/8+2)
	path := write(t, "build.log", data)

	// Act
	info, err := r.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	first, err := r.Chunk(info.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	second, err := r.Chunk(info.ID, ChunkSize)
	if err != nil {
		t.Fatal(err)
	}
	_, again := r.Chunk(info.ID, ChunkSize)

	// Assert
	if info.Name != "build.log" || info.Size != int64(len(data)) {
		t.Errorf("got %+v, want build.log of %d bytes", info, len(data))
	}
	if !bytes.Equal(append(first, second...), data) {
		t.Error("the chunks don't add up to the file")
	}
	if !errors.Is(again, ErrNotFound) {
		t.Errorf("got %v once the last chunk was sent, want ErrNotFound", again)
	}
}

func TestWhatIsntARegularFileIsRefusedWithTheReason(t *testing.T) {
	// Arrange
	r, _ := newReads(t)
	dir := t.TempDir()
	file := write(t, "notes.txt", []byte("notes"))
	pipe := filepath.Join(dir, "pipe")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		dir:                               Folder,
		filepath.Join(dir, "missing.png"): Missing,
		filepath.Join(file, "inside.txt"): Missing,
		pipe:                              NotAFile,
		"/dev/null":                       NotAFile,
	}

	for path, want := range cases {
		// Act
		_, err := r.Open(path)

		// Assert
		if got := reason(err); got != want {
			t.Errorf("%s: got %v, want %s", path, err, want)
		}
	}
}

func TestAFileTheRunnerCantReadIsDenied(t *testing.T) {
	// Arrange
	if os.Geteuid() == 0 {
		t.Skip("root reads any file")
	}
	r, _ := newReads(t)
	path := write(t, "secret.txt", []byte("secret"))
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}

	// Act
	_, err := r.Open(path)

	// Assert
	if reason(err) != Denied {
		t.Errorf("got %v, want %s", err, Denied)
	}
}

func TestARelativePathIsRefused(t *testing.T) {
	// Arrange
	r, _ := newReads(t)

	// Act
	_, err := r.Open("build/screenshot.png")

	// Assert
	if !errors.Is(err, ErrInvalid) {
		t.Errorf("got %v, want ErrInvalid", err)
	}
}

func TestAFileThatShrankIsRefusedAndTheReadEnds(t *testing.T) {
	// Arrange
	r, _ := newReads(t)
	path := write(t, "report.csv", []byte("month,total\nJan,12\nFeb,15\n"))
	info, err := r.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, 5); err != nil {
		t.Fatal(err)
	}

	// Act
	_, shrank := r.Chunk(info.ID, 0)
	_, after := r.Chunk(info.ID, 0)

	// Assert
	if reason(shrank) != Changed {
		t.Errorf("got %v, want %s", shrank, Changed)
	}
	if !errors.Is(after, ErrNotFound) {
		t.Errorf("got %v after the refusal, want ErrNotFound", after)
	}
}

func TestAnOffsetOutsideTheFileIsRefused(t *testing.T) {
	// Arrange
	r, _ := newReads(t)
	info, err := r.Open(write(t, "a.txt", []byte("abc")))
	if err != nil {
		t.Fatal(err)
	}

	for _, offset := range []int64{-1, 3} {
		// Act
		_, err := r.Chunk(info.ID, offset)

		// Assert
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("offset %d: got %v, want ErrInvalid", offset, err)
		}
	}
}

func TestAnEmptyFilesReadEndsAtOnce(t *testing.T) {
	// Arrange
	r, _ := newReads(t)

	// Act
	info, err := r.Open(write(t, "empty.txt", nil))
	if err != nil {
		t.Fatal(err)
	}
	_, chunk := r.Chunk(info.ID, 0)

	// Assert
	if info.ID == "" || info.Size != 0 {
		t.Errorf("got %+v, want an ID and no bytes", info)
	}
	if !errors.Is(chunk, ErrNotFound) {
		t.Errorf("got %v, want ErrNotFound", chunk)
	}
}

func TestAReadNobodyAsksOfEnds(t *testing.T) {
	// Arrange
	r, c := newReads(t)
	info, err := r.Open(write(t, "a.txt", []byte("abc")))
	if err != nil {
		t.Fatal(err)
	}
	c.t = c.t.Add(idleLife + time.Second)

	// Act
	_, err = r.Chunk(info.ID, 0)

	// Assert
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("got %v, want ErrNotFound", err)
	}
}

func TestTheReadAskedOfLeastRecentlyEndsWhenTooManyAreOpen(t *testing.T) {
	// Arrange
	r, c := newReads(t)
	path := write(t, "large.bin", make([]byte, ChunkSize+1))
	ids := make([]string, maxReads)
	for i := range ids {
		info, err := r.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		ids[i] = info.ID
		c.t = c.t.Add(time.Millisecond)
	}
	if _, err := r.Chunk(ids[0], 0); err != nil {
		t.Fatal(err)
	}

	// Act
	if _, err := r.Open(path); err != nil {
		t.Fatal(err)
	}

	// Assert
	if _, err := r.Chunk(ids[0], 0); err != nil {
		t.Errorf("the read asked of most recently ended: %v", err)
	}
	if _, err := r.Chunk(ids[1], 0); !errors.Is(err, ErrNotFound) {
		t.Errorf("got %v for the read asked of least recently, want ErrNotFound", err)
	}
}

func TestTheTypeComesFromTheExtensionOrTheFirstBytes(t *testing.T) {
	// Arrange
	r, _ := newReads(t)
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	cases := map[string]struct {
		data []byte
		want string
	}{
		"shot.png":  {[]byte("not really"), "image/png"},
		"shot":      {png, "image/png"},
		"notes":     {[]byte("plain words\n"), "text/plain"},
		"blob.zzzq": {[]byte{0, 1, 2, 3, 0xff}, "application/octet-stream"},
	}

	for name, tc := range cases {
		// Act
		info, err := r.Open(write(t, name, tc.data))

		// Assert
		if err != nil {
			t.Fatal(err)
		}
		if info.MimeType != tc.want {
			t.Errorf("%s: got %s, want %s", name, info.MimeType, tc.want)
		}
	}
}
