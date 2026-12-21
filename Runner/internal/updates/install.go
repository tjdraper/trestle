package updates

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const (
	maxFeed     = 4 << 20
	maxDownload = 1 << 30
)

// ErrSignature is returned for a download the update key didn't sign, which is never installed.
var ErrSignature = errors.New("the download isn't signed by Trestle's update key")

// Updater checks the feed and installs into Dir, the folder holding trestle and its lines.
type Updater struct {
	FeedURL string
	// PublicKey is the update key's public half in base64, as Sparkle prints it.
	PublicKey string
	HTTP      *http.Client
	Dir       string
	Arch      string
}

// Check finds the newest release past current, if there is one.
func (u Updater) Check(ctx context.Context, current string) (Item, bool, error) {
	feed, err := u.get(ctx, u.FeedURL, maxFeed)
	if err != nil {
		return Item{}, false, fmt.Errorf("reading the update feed: %w", err)
	}
	items, err := ParseFeed(feed, u.Arch)
	if err != nil {
		return Item{}, false, err
	}
	item, found := Newest(items, current)
	return item, found, nil
}

// Install downloads item, checks its signature, and replaces trestle and its lines in Dir with
// what it holds. A running runner keeps the files it started from until it restarts.
func (u Updater) Install(ctx context.Context, item Item) error {
	if item.Length <= 0 || item.Length > maxDownload {
		return fmt.Errorf("the feed gives %d bytes for %s's download", item.Length, item.Version)
	}
	data, err := u.get(ctx, item.URL, item.Length)
	if err != nil {
		return fmt.Errorf("downloading %s: %w", item.Version, err)
	}
	if int64(len(data)) != item.Length {
		return fmt.Errorf("downloading %s: got %d bytes of %d", item.Version, len(data), item.Length)
	}
	if err := Verify(u.PublicKey, data, item.Signature); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(u.Dir, ".update-")
	if err != nil {
		return fmt.Errorf("making room for the update beside trestle: %w", err)
	}
	defer func() { _ = os.RemoveAll(stage) }()
	if err := extract(data, stage); err != nil {
		return err
	}
	if err := checkVersion(ctx, filepath.Join(stage, "trestle"), item.Version); err != nil {
		return err
	}
	return swap(u.Dir, stage)
}

// Verify checks signature, Sparkle's Ed25519 signature over the whole of data, against publicKey.
func Verify(publicKey string, data []byte, signature string) error {
	key, err := base64.StdEncoding.DecodeString(publicKey)
	if err != nil || len(key) != ed25519.PublicKeySize {
		return errors.New("the update key this copy carries isn't an Ed25519 public key")
	}
	sig, err := base64.StdEncoding.DecodeString(signature)
	if err != nil || len(sig) != ed25519.SignatureSize || !ed25519.Verify(ed25519.PublicKey(key), data, sig) {
		return ErrSignature
	}
	return nil
}

// get reads at most limit bytes from an HTTPS URL. Redirects are followed, as GitHub's downloads
// need, but only over HTTPS; the signature is what makes a download trusted.
func (u Updater) get(ctx context.Context, address string, limit int64) ([]byte, error) {
	if parsed, err := url.Parse(address); err != nil || parsed.Scheme != "https" {
		return nil, fmt.Errorf("%q isn't an HTTPS address", address)
	}
	httpClient := *u.HTTP
	httpClient.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" {
			return errors.New("redirected away from HTTPS")
		}
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, fmt.Errorf("asking for %s: %w", address, err)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("asking for %s: %w", address, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %s", address, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", address, err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s is larger than expected", address)
	}
	return data, nil
}

// extract unpacks the tarball's one top folder into stage. It holds trestle and lines/, and only
// files and folders: anything else, or a path that would land outside stage, refuses the update.
func extract(data []byte, stage string) error {
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("unpacking the update: %w", err)
	}
	archive := tar.NewReader(gz)
	for {
		header, err := archive.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("unpacking the update: %w", err)
		}
		name, ok := unpackedName(header.Name)
		if !ok {
			return fmt.Errorf("the update holds %q, which it shouldn't", header.Name)
		}
		if name == "" {
			continue
		}
		target := filepath.Join(stage, filepath.FromSlash(name))
		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil { //nolint:gosec // G301: the install folder's own permissions, as the tarball's are.
				return fmt.Errorf("unpacking the update: %w", err)
			}
		case tar.TypeReg:
			if err := writeFile(target, archive, header.FileInfo().Mode()); err != nil {
				return err
			}
		default:
			return fmt.Errorf("the update holds %q, which isn't a file or a folder", header.Name)
		}
	}
	if info, err := os.Stat(filepath.Join(stage, "trestle")); err != nil || !info.Mode().IsRegular() {
		return errors.New("the update has no trestle in it")
	}
	return nil
}

// unpackedName strips the top folder from a name in the tarball, and says whether it's one that
// belongs: trestle, or something under lines/.
func unpackedName(name string) (string, bool) {
	if strings.HasPrefix(name, "/") || strings.Contains(name, "\\") {
		return "", false
	}
	for part := range strings.SplitSeq(strings.TrimSuffix(name, "/"), "/") {
		if part == ".." {
			return "", false
		}
	}
	_, rest, _ := strings.Cut(path.Clean(name), "/")
	switch {
	case rest == "" || rest == "lines":
		return rest, true
	case rest == "trestle" || strings.HasPrefix(rest, "lines/"):
		return rest, true
	default:
		return "", false
	}
}

func writeFile(target string, contents io.Reader, mode fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil { //nolint:gosec // G301: as above.
		return fmt.Errorf("unpacking the update: %w", err)
	}
	perm := fs.FileMode(0o644)
	if mode&0o111 != 0 {
		perm = 0o755
	}
	file, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm) //nolint:gosec // G302,G304: inside the stage, with the tarball's executable bit.
	if err != nil {
		return fmt.Errorf("unpacking the update: %w", err)
	}
	if _, err := io.Copy(file, contents); err != nil { //nolint:gosec // G110: the archive is signed and its size capped.
		_ = file.Close()
		return fmt.Errorf("unpacking the update: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("unpacking the update: %w", err)
	}
	return nil
}

// checkVersion runs the unpacked trestle, which prints its version, to make sure it's the release
// the feed named and runs on this computer.
func checkVersion(ctx context.Context, program, version string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, program).Output() //nolint:gosec // G204: the signed update's own binary.
	if err != nil {
		return fmt.Errorf("the update's trestle doesn't run here: %w", err)
	}
	if !strings.HasPrefix(string(out), "trestle "+version+" ") && strings.TrimSpace(string(out)) != "trestle "+version {
		return fmt.Errorf("the update's trestle says it's %q, not %s", strings.TrimSpace(string(out)), version)
	}
	return nil
}

// swap moves the staged lines and trestle into dir. Each is renamed over the old, so a runner
// running from dir keeps the files it opened, and the lines go back if trestle can't be replaced.
func swap(dir, stage string) error {
	lines, old := filepath.Join(dir, "lines"), filepath.Join(stage, "old-lines")
	hadLines := true
	if err := os.Rename(lines, old); errors.Is(err, fs.ErrNotExist) {
		hadLines = false
	} else if err != nil {
		return fmt.Errorf("moving the old lines aside: %w", err)
	}
	restore := func() {
		if hadLines {
			_ = os.RemoveAll(lines)
			_ = os.Rename(old, lines)
		}
	}
	if err := os.Rename(filepath.Join(stage, "lines"), lines); err != nil && !errors.Is(err, fs.ErrNotExist) {
		restore()
		return fmt.Errorf("putting the new lines in place: %w", err)
	}
	if err := os.Rename(filepath.Join(stage, "trestle"), filepath.Join(dir, "trestle")); err != nil {
		restore()
		return fmt.Errorf("putting the new trestle in place: %w", err)
	}
	return nil
}
