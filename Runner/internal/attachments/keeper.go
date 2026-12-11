// Package attachments keeps the files clients upload for their prompts, in a folder for each
// session under the runner's data directory, and turns each into the content its line gets (§9
// of the plan, Protocol/spec.md §11).
package attachments

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/tjdraper/trestle/Runner/internal/store"
)

const (
	// MaxSize is the largest file the runner accepts.
	MaxSize = 1 << 30
	// ChunkSize is the most an upload's chunk carries. Base64 makes it a third larger, which still
	// fits a message (Protocol/spec.md §2).
	ChunkSize = 1 << 20
	// uploadLife is how long an upload has to finish before it's thrown away.
	uploadLife = time.Hour
)

var (
	// ErrNotFound is returned for an upload or attachment that doesn't exist, has expired, or
	// belongs to another session.
	ErrNotFound = errors.New("attachments: no such attachment")
	// ErrTooLarge is returned for a file over MaxSize.
	ErrTooLarge = errors.New("attachments: the file is too large")
	// ErrMismatch is returned when the bytes received don't match the size or checksum the upload
	// started with.
	ErrMismatch = errors.New("attachments: the file doesn't match its size or checksum")
	// ErrInvalid is returned for an upload's parameters the runner can't use, such as a chunk at
	// the wrong offset.
	ErrInvalid = errors.New("attachments: invalid upload")
)

// Keeper keeps uploads in progress and the attachments they become.
type Keeper struct {
	// dir holds a folder for each line, holding one for each of its sessions with attachments.
	dir   string
	store *store.Store
	log   *slog.Logger
	now   func() time.Time

	mu      sync.Mutex
	uploads map[string]*upload
}

type upload struct {
	sessionID string
	name      string
	mimeType  string
	size      int64
	sha256    []byte
	started   time.Time

	mu       sync.Mutex
	file     *os.File
	hash     hash.Hash
	received int64
	done     bool
}

// Open keeps attachments in the data directory's attachments folder. Uploads a runner that
// stopped left unfinished are thrown away, since nobody can finish them.
func Open(dataDir string, db *store.Store, log *slog.Logger) (*Keeper, error) {
	k := &Keeper{dir: filepath.Join(dataDir, "attachments"), store: db, log: log, now: time.Now, uploads: map[string]*upload{}}
	if err := os.RemoveAll(k.uploadsDir()); err != nil {
		return nil, fmt.Errorf("attachments: removing unfinished uploads: %w", err)
	}
	if err := os.MkdirAll(k.uploadsDir(), 0o700); err != nil {
		return nil, fmt.Errorf("attachments: creating the attachments folder: %w", err)
	}
	return k, nil
}

// uploadsDir holds uploads in progress. A line's ID never starts with a dot, so it can't be a
// line's folder.
func (k *Keeper) uploadsDir() string {
	return filepath.Join(k.dir, ".uploads")
}

// sessionDir is the session's folder, or false for a session ID that can't name one safely, since
// the harness's part of it comes from the client.
func (k *Keeper) sessionDir(sessionID string) (string, bool) {
	lineID, harnessID, ok := strings.Cut(sessionID, ":")
	for _, part := range []string{lineID, harnessID} {
		if !ok || part == "" || strings.HasPrefix(part, ".") || strings.ContainsAny(part, "/\\\x00") {
			return "", false
		}
	}
	return filepath.Join(k.dir, lineID, harnessID), true
}

// Start starts an upload for the session, and returns its attachment ID.
func (k *Keeper) Start(sessionID, name, mimeType string, size int64, sum []byte) (string, error) {
	switch {
	case strings.TrimSpace(name) == "" || mimeType == "" || size < 0 || len(sum) != sha256.Size:
		return "", ErrInvalid
	case size > MaxSize:
		return "", ErrTooLarge
	}
	if _, ok := k.sessionDir(sessionID); !ok {
		return "", ErrNotFound
	}
	k.throwAwayExpired()

	id := newID()
	f, err := os.OpenFile(filepath.Join(k.uploadsDir(), id), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // G304: a random ID in the runner's own data directory.
	if err != nil {
		return "", fmt.Errorf("attachments: creating an upload: %w", err)
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.uploads[id] = &upload{
		sessionID: sessionID, name: name, mimeType: mimeType, size: size, sha256: sum, started: time.Now(),
		file: f, hash: sha256.New(),
	}
	return id, nil
}

// Append adds a chunk at offset, which has to be the bytes received so far.
func (k *Keeper) Append(id string, offset int64, data []byte) error {
	u := k.upload(id)
	if u == nil {
		return ErrNotFound
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	switch {
	case u.done:
		return ErrNotFound
	case offset != u.received || len(data) > ChunkSize || u.received+int64(len(data)) > u.size:
		return ErrInvalid
	}
	if _, err := u.file.Write(data); err != nil {
		k.throwAway(id, u)
		return fmt.Errorf("attachments: writing an upload: %w", err)
	}
	u.hash.Write(data)
	u.received += int64(len(data))
	return nil
}

// Finish checks the upload's size and checksum, and saves it in its session's folder. An upload
// that doesn't match is thrown away.
func (k *Keeper) Finish(ctx context.Context, id string) (store.Attachment, error) {
	u := k.upload(id)
	if u == nil {
		return store.Attachment{}, ErrNotFound
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.done {
		return store.Attachment{}, ErrNotFound
	}
	defer k.throwAway(id, u)
	if u.received != u.size || !bytes.Equal(u.hash.Sum(nil), u.sha256) {
		return store.Attachment{}, ErrMismatch
	}

	dir, _ := k.sessionDir(u.sessionID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return store.Attachment{}, fmt.Errorf("attachments: creating the session's folder: %w", err)
	}
	a := store.Attachment{
		ID: id, SessionID: u.sessionID, Name: u.name, MimeType: u.mimeType, Size: u.size,
		File: id + "-" + fileName(u.name), SavedAt: k.now(),
	}
	if err := os.Rename(u.file.Name(), filepath.Join(dir, a.File)); err != nil {
		return store.Attachment{}, fmt.Errorf("attachments: saving an upload: %w", err)
	}
	if err := k.store.AddAttachment(ctx, a); err != nil {
		_ = os.Remove(filepath.Join(dir, a.File))
		return store.Attachment{}, err
	}
	k.log.Info("attachment saved", "size", a.Size, "duration", time.Since(u.started).Round(time.Millisecond))
	return a, nil
}

// upload returns the upload with the ID, throwing it away first when it has expired.
func (k *Keeper) upload(id string) *upload {
	k.mu.Lock()
	u := k.uploads[id]
	k.mu.Unlock()
	if u != nil && time.Since(u.started) > uploadLife {
		u.mu.Lock()
		k.throwAway(id, u)
		u.mu.Unlock()
		return nil
	}
	return u
}

// throwAway forgets an upload and removes what it received, unless Finish saved it. The caller
// holds u.mu.
func (k *Keeper) throwAway(id string, u *upload) {
	if !u.done {
		u.done = true
		_ = u.file.Close()
		_ = os.Remove(u.file.Name())
	}
	k.mu.Lock()
	delete(k.uploads, id)
	k.mu.Unlock()
}

func (k *Keeper) throwAwayExpired() {
	k.mu.Lock()
	var expired []string
	for id, u := range k.uploads {
		if time.Since(u.started) > uploadLife {
			expired = append(expired, id)
		}
	}
	k.mu.Unlock()
	for _, id := range expired {
		k.upload(id)
	}
}

// Attachment returns the session's attachment with the ID, and the path of its file.
func (k *Keeper) Attachment(ctx context.Context, sessionID, id string) (store.Attachment, string, error) {
	a, ok, err := k.store.Attachment(ctx, id)
	if err != nil {
		return store.Attachment{}, "", err
	}
	dir, safe := k.sessionDir(sessionID)
	if !ok || !safe || a.SessionID != sessionID {
		return store.Attachment{}, "", ErrNotFound
	}
	return a, filepath.Join(dir, a.File), nil
}

// Remove removes an attachment and its file, such as once its line has it in the transcript.
func (k *Keeper) Remove(ctx context.Context, a store.Attachment) error {
	dir, _ := k.sessionDir(a.SessionID)
	if err := os.Remove(filepath.Join(dir, a.File)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("attachments: removing a file: %w", err)
	}
	return k.store.RemoveAttachment(ctx, a.ID)
}

// RemoveSession removes the session's folder, and throws away its uploads in progress. The store
// forgets its attachments with the rest of the session.
func (k *Keeper) RemoveSession(sessionID string) error {
	k.mu.Lock()
	var ofSession []string
	for id, u := range k.uploads {
		if u.sessionID == sessionID {
			ofSession = append(ofSession, id)
		}
	}
	k.mu.Unlock()
	for _, id := range ofSession {
		if u := k.upload(id); u != nil {
			u.mu.Lock()
			k.throwAway(id, u)
			u.mu.Unlock()
		}
	}
	dir, ok := k.sessionDir(sessionID)
	if !ok {
		return nil
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("attachments: removing a session's folder: %w", err)
	}
	return nil
}

// Usage is how many attachments the runner keeps, and their bytes.
type Usage struct {
	Files int   `json:"files"`
	Bytes int64 `json:"bytes"`
}

// Usage returns how much the runner keeps.
func (k *Keeper) Usage(ctx context.Context) (Usage, error) {
	files, n, err := k.store.AttachmentUsage(ctx)
	return Usage{Files: files, Bytes: n}, err
}

// ClearBefore removes every attachment saved before t, and returns how much the runner keeps
// after.
func (k *Keeper) ClearBefore(ctx context.Context, t time.Time) (Usage, error) {
	old, err := k.store.AttachmentsSavedBefore(ctx, t)
	if err != nil {
		return Usage{}, err
	}
	for _, a := range old {
		if err := k.Remove(ctx, a); err != nil {
			return Usage{}, err
		}
	}
	k.log.Info("attachments cleared", "files", len(old))
	return k.Usage(ctx)
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "a_" + hex.EncodeToString(b)
}

// fileName is the client's name for a file made safe to save: no path separators, so it can't
// name another folder, and no leading dots, so it can't be hidden or name a parent. File systems
// allow 255 bytes in a name, and the attachment's ID comes before it.
func fileName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r < ' ' {
			return -1
		}
		return r
	}, name)
	name = strings.TrimLeft(name, ".")
	for len(name) > 200 {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}
	if name == "" {
		return "attachment"
	}
	return name
}
