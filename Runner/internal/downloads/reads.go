// Package downloads reads files on the runner's computer for clients, such as a file a session's
// agent wrote, in chunks each client asks for (Protocol/spec.md §7).
package downloads

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

const (
	// ChunkSize is the most a chunk carries. Base64 makes it a third larger, which still fits a
	// message (Protocol/spec.md §2).
	ChunkSize = 1 << 20
	idleLife  = 5 * time.Minute
	maxReads  = 64
)

var (
	// ErrNotFound is returned for a read that ended, expired, or never existed.
	ErrNotFound = errors.New("downloads: no such read")
	// ErrInvalid is returned for a path that isn't absolute, or an offset outside the file.
	ErrInvalid = errors.New("downloads: invalid read")
)

// The reasons a file can't be read, as the spec names them.
const (
	Missing  = "missing"
	Folder   = "folder"
	NotAFile = "notAFile"
	Denied   = "denied"
	Changed  = "changed"
)

// UnreadableError says why a file can't be read, which the client shows.
type UnreadableError struct {
	Reason string
}

func (e *UnreadableError) Error() string { return "downloads: the file can't be read: " + e.Reason }

// Info describes a read that started.
type Info struct {
	ID       string
	Name     string
	MimeType string
	Size     int64
}

// Reads keeps the reads clients have started. A read belongs to the runner rather than a
// connection, so a download continues after the client reconnects.
type Reads struct {
	log *slog.Logger
	now func() time.Time

	mu    sync.Mutex
	reads map[string]*read
}

type read struct {
	file     *os.File
	size     int64
	lastUsed time.Time
}

// New makes an empty set of reads.
func New(log *slog.Logger, now func() time.Time) *Reads {
	return &Reads{log: log, now: now, reads: map[string]*read{}}
}

// Open starts reading the regular file at path.
func (r *Reads) Open(path string) (Info, error) {
	if !filepath.IsAbs(path) {
		return Info{}, ErrInvalid
	}
	file, size, err := openRegular(path)
	if err != nil {
		var unreadable *UnreadableError
		if errors.As(err, &unreadable) {
			r.log.Info("file read refused", "reason", unreadable.Reason)
		}
		return Info{}, err
	}
	info := Info{ID: newID(), Name: filepath.Base(path), MimeType: mimeType(file, path), Size: size}
	r.log.Info("file read started", "size", size)
	if size == 0 {
		_ = file.Close()
		return info, nil
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	r.sweep()
	if len(r.reads) >= maxReads {
		r.endLeastRecent()
	}
	r.reads[info.ID] = &read{file: file, size: size, lastUsed: r.now()}
	return info, nil
}

// openRegular opens path, refusing anything but a regular file with the reason.
func openRegular(path string) (*os.File, int64, error) {
	// O_NONBLOCK keeps opening a named pipe from waiting for a writer, if one replaced the file
	// since it was checked. A regular file ignores it.
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0) //nolint:gosec // G304: reading any file the user can is what files/read is for (spec §7).
	if err != nil {
		return nil, 0, openError(path, err)
	}
	stat, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, 0, fmt.Errorf("downloads: checking an opened file: %w", err)
	}
	switch {
	case stat.IsDir():
		_ = file.Close()
		return nil, 0, &UnreadableError{Reason: Folder}
	case !stat.Mode().IsRegular():
		_ = file.Close()
		return nil, 0, &UnreadableError{Reason: NotAFile}
	}
	return file, stat.Size(), nil
}

// openError turns a failure to open path into the reason a person sees.
func openError(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ENOTDIR), errors.Is(err, syscall.ELOOP):
		return &UnreadableError{Reason: Missing}
	case errors.Is(err, fs.ErrPermission):
		return &UnreadableError{Reason: Denied}
	}
	// A socket, or a device with nothing behind it, refuses to open with errors that vary by
	// system, so anything that exists and isn't a regular file is told apart by looking at it.
	if stat, statErr := os.Stat(path); statErr == nil && !stat.Mode().IsRegular() {
		if stat.IsDir() {
			return &UnreadableError{Reason: Folder}
		}
		return &UnreadableError{Reason: NotAFile}
	}
	return fmt.Errorf("downloads: opening a file: %w", err)
}

// mimeType names the file's type from its extension, or from its first bytes when the extension
// says nothing.
func mimeType(file *os.File, path string) string {
	if t := mime.TypeByExtension(filepath.Ext(path)); t != "" {
		return withoutParameters(t)
	}
	head := make([]byte, 512)
	n, _ := file.ReadAt(head, 0)
	return withoutParameters(http.DetectContentType(head[:n]))
}

func withoutParameters(t string) string {
	if media, _, err := mime.ParseMediaType(t); err == nil {
		return media
	}
	return "application/octet-stream"
}

// Chunk returns the ChunkSize bytes from offset, or the rest of the file. The read ends once the
// chunk holding its last byte is returned, or once the file turns out to have shrunk.
func (r *Reads) Chunk(id string, offset int64) ([]byte, error) {
	r.mu.Lock()
	r.sweep()
	rd, ok := r.reads[id]
	if ok {
		rd.lastUsed = r.now()
	}
	r.mu.Unlock()
	if !ok {
		return nil, ErrNotFound
	}
	if offset < 0 || offset >= rd.size {
		return nil, ErrInvalid
	}

	data := make([]byte, min(ChunkSize, rd.size-offset))
	n, err := rd.file.ReadAt(data, offset)
	switch {
	case errors.Is(err, os.ErrClosed):
		// Another request ended the read while this one was reading.
		return nil, ErrNotFound
	case n < len(data) && errors.Is(err, io.EOF):
		r.end(id)
		r.log.Info("file read refused", "reason", Changed)
		return nil, &UnreadableError{Reason: Changed}
	case n < len(data):
		r.end(id)
		return nil, fmt.Errorf("downloads: reading a file: %w", err)
	}
	if offset+int64(n) == rd.size {
		r.end(id)
	}
	return data, nil
}

// end ends the read with this ID, if it hasn't already.
func (r *Reads) end(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.remove(id)
}

// Close ends every read, as the runner stops.
func (r *Reads) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id := range r.reads {
		r.remove(id)
	}
}

func (r *Reads) remove(id string) {
	if rd, ok := r.reads[id]; ok {
		_ = rd.file.Close()
		delete(r.reads, id)
	}
}

// sweep ends the reads nobody has asked a chunk of for idleLife. r.mu is held.
func (r *Reads) sweep() {
	cutoff := r.now().Add(-idleLife)
	for id, rd := range r.reads {
		if rd.lastUsed.Before(cutoff) {
			r.remove(id)
		}
	}
}

// endLeastRecent ends the read asked of least recently. r.mu is held.
func (r *Reads) endLeastRecent() {
	oldest := ""
	var oldestUse time.Time
	for id, rd := range r.reads {
		if oldest == "" || rd.lastUsed.Before(oldestUse) {
			oldest, oldestUse = id, rd.lastUsed
		}
	}
	r.remove(oldest)
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "r_" + hex.EncodeToString(b)
}
