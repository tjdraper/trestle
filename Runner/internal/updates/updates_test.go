package updates

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const feed = `<?xml version="1.0" encoding="UTF-8"?>
<rss xmlns:sparkle="http://www.andymatuschak.org/xml-namespaces/sparkle" version="2.0">
    <channel>
        <title>trestle for Linux</title>
        <item>
            <sparkle:version>2026.9</sparkle:version>
            <enclosure sparkle:os="linux-x86_64" url="https://example.com/x86_64-9.tar.gz" length="10" sparkle:edSignature="c2ln"/>
            <enclosure sparkle:os="linux-aarch64" url="https://example.com/aarch64-9.tar.gz" length="11" sparkle:edSignature="c2ln"/>
        </item>
        <item>
            <sparkle:version>2026.10</sparkle:version>
            <enclosure sparkle:os="linux-aarch64" url="https://example.com/aarch64-10.tar.gz" length="12" sparkle:edSignature="c2ln"/>
        </item>
        <item>
            <sparkle:version>2026.8.1</sparkle:version>
            <enclosure sparkle:os="linux-x86_64" url="https://example.com/x86_64-8.1.tar.gz" length="13" sparkle:edSignature="c2ln"/>
        </item>
    </channel>
</rss>`

func TestParseFeedKeepsOnlyThisArchitecture(t *testing.T) {
	// Arrange
	data := []byte(feed)

	// Act
	items, err := ParseFeed(data, "x86_64")

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].URL != "https://example.com/x86_64-9.tar.gz" || items[0].Length != 10 || items[1].Version != "2026.8.1" {
		t.Fatalf("items = %+v", items)
	}
}

func TestNewestComparesNumbers(t *testing.T) {
	// Arrange
	items, _ := ParseFeed([]byte(feed), "aarch64")

	// Act
	newest, found := Newest(items, "2026.9")
	_, foundPastNewest := Newest(items, "2026.10")

	// Assert
	if !found || newest.Version != "2026.10" {
		t.Fatalf("newest = %+v, %v", newest, found)
	}
	if foundPastNewest {
		t.Fatal("an update was found past the newest release")
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		left, right string
		sign        int
	}{
		{"2026.10", "2026.9", 1},
		{"2026.1", "2026.1.1", -1},
		{"2026.1.2", "2026.1.2", 0},
		{"2027.0", "2026.12", 1},
	}
	for _, c := range cases {
		got := CompareVersions(c.left, c.right)
		if (got > 0) != (c.sign > 0) || (got < 0) != (c.sign < 0) {
			t.Errorf("CompareVersions(%q, %q) = %d", c.left, c.right, got)
		}
	}
}

func TestIsReleaseVersionRefusesBuildsFromSource(t *testing.T) {
	for _, version := range []string{"dev", "", "2026", "v2026.1", "2026.1-3-gabc", "2026.1.2.3"} {
		if IsReleaseVersion(version) {
			t.Errorf("%q counted as a release", version)
		}
	}
	for _, version := range []string{"2026.1", "2026.1.2"} {
		if !IsReleaseVersion(version) {
			t.Errorf("%q didn't count as a release", version)
		}
	}
}

type entry struct {
	name     string
	body     string
	typeflag byte
	mode     int64
}

func tarball(t *testing.T, entries []entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		header := &tar.Header{Name: e.name, Typeflag: e.typeflag, Mode: e.mode, Size: int64(len(e.body))}
		if e.typeflag == tar.TypeSymlink {
			header.Linkname, header.Size = e.body, 0
		}
		if err := tw.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if e.typeflag == tar.TypeReg {
			if _, err := tw.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// release is a tarball whose trestle is a script that prints version, as the real one does.
func release(t *testing.T, version string) []byte {
	t.Helper()
	return tarball(t, []entry{
		{name: "trestle-" + version + "-x86_64/", typeflag: tar.TypeDir, mode: 0o755},
		{name: "trestle-" + version + "-x86_64/trestle", typeflag: tar.TypeReg, mode: 0o755, body: "#!/bin/sh\necho 'trestle " + version + "'\n"},
		{name: "trestle-" + version + "-x86_64/lines/claude/manifest.json", typeflag: tar.TypeReg, mode: 0o644, body: version},
	})
}

type fixture struct {
	dir     string
	server  *httptest.Server
	key     ed25519.PrivateKey
	updater Updater
	served  []byte
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{dir: t.TempDir(), key: private}
	f.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(f.served)
	}))
	t.Cleanup(f.server.Close)
	f.updater = Updater{
		PublicKey: base64.StdEncoding.EncodeToString(public),
		HTTP:      f.server.Client(),
		Dir:       f.dir,
		Arch:      "x86_64",
	}
	if err := os.WriteFile(filepath.Join(f.dir, "trestle"), []byte("old"), 0o755); err != nil { //nolint:gosec // G306: a test's stand-in binary.
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(f.dir, "lines", "claude"), 0o755); err != nil { //nolint:gosec // G301: a test folder.
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.dir, "lines", "claude", "manifest.json"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fixture) item(data []byte, signature []byte) Item {
	f.served = data
	return Item{
		Version:   "2026.9",
		URL:       f.server.URL + "/trestle.tar.gz",
		Length:    int64(len(data)),
		Signature: base64.StdEncoding.EncodeToString(signature),
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path) //nolint:gosec // G304: the test's own temporary folder.
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestInstallReplacesTrestleAndItsLines(t *testing.T) {
	// Arrange
	f := newFixture(t)
	data := release(t, "2026.9")
	item := f.item(data, ed25519.Sign(f.key, data))

	// Act
	err := f.updater.Install(context.Background(), item)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read(t, filepath.Join(f.dir, "trestle")), "trestle 2026.9") {
		t.Fatal("trestle wasn't replaced")
	}
	if read(t, filepath.Join(f.dir, "lines", "claude", "manifest.json")) != "2026.9" {
		t.Fatal("the lines weren't replaced")
	}
	leftovers, _ := filepath.Glob(filepath.Join(f.dir, ".update-*"))
	if len(leftovers) != 0 {
		t.Fatalf("left behind %v", leftovers)
	}
}

func TestInstallRefusesAnUpdateTheKeyDidNotSign(t *testing.T) {
	// Arrange
	f := newFixture(t)
	data := release(t, "2026.9")
	_, otherKey, _ := ed25519.GenerateKey(rand.Reader)
	item := f.item(data, ed25519.Sign(otherKey, data))

	// Act
	err := f.updater.Install(context.Background(), item)

	// Assert
	if !errors.Is(err, ErrSignature) {
		t.Fatalf("err = %v", err)
	}
	if read(t, filepath.Join(f.dir, "trestle")) != "old" || read(t, filepath.Join(f.dir, "lines", "claude", "manifest.json")) != "old" {
		t.Fatal("an unsigned update changed the install")
	}
}

func TestInstallRefusesAnUpdateChangedAfterSigning(t *testing.T) {
	// Arrange
	f := newFixture(t)
	signed := release(t, "2026.9")
	changed := release(t, "2026.6")
	item := f.item(changed, ed25519.Sign(f.key, signed))

	// Act
	err := f.updater.Install(context.Background(), item)

	// Assert
	if !errors.Is(err, ErrSignature) {
		t.Fatalf("err = %v", err)
	}
}

func TestInstallRefusesAnUpdateNamingAnotherVersion(t *testing.T) {
	// Arrange
	f := newFixture(t)
	data := release(t, "2026.6")
	item := f.item(data, ed25519.Sign(f.key, data))

	// Act
	err := f.updater.Install(context.Background(), item)

	// Assert
	if err == nil || !strings.Contains(err.Error(), "not 2026.9") {
		t.Fatalf("err = %v", err)
	}
	if read(t, filepath.Join(f.dir, "trestle")) != "old" {
		t.Fatal("an older release replaced trestle")
	}
}

func TestInstallRefusesPlainHTTP(t *testing.T) {
	// Arrange
	f := newFixture(t)
	data := release(t, "2026.9")
	item := f.item(data, ed25519.Sign(f.key, data))
	item.URL = strings.Replace(item.URL, "https://", "http://", 1)

	// Act
	err := f.updater.Install(context.Background(), item)

	// Assert
	if err == nil || !strings.Contains(err.Error(), "isn't an HTTPS address") {
		t.Fatalf("err = %v", err)
	}
}

func TestInstallRefusesATarballReachingOutside(t *testing.T) {
	cases := map[string][]entry{
		"a path up and out": {
			{name: "top/trestle", typeflag: tar.TypeReg, mode: 0o755, body: "x"},
			{name: "top/lines/../../escape", typeflag: tar.TypeReg, mode: 0o644, body: "x"},
		},
		"an absolute path": {
			{name: "/etc/escape", typeflag: tar.TypeReg, mode: 0o644, body: "x"},
		},
		"a symlink": {
			{name: "top/trestle", typeflag: tar.TypeReg, mode: 0o755, body: "x"},
			{name: "top/lines/claude", typeflag: tar.TypeSymlink, body: "/etc"},
		},
		"a file that isn't trestle's": {
			{name: "top/trestle", typeflag: tar.TypeReg, mode: 0o755, body: "x"},
			{name: "top/.bashrc", typeflag: tar.TypeReg, mode: 0o644, body: "x"},
		},
		"no trestle": {
			{name: "top/lines/claude/manifest.json", typeflag: tar.TypeReg, mode: 0o644, body: "x"},
		},
	}
	for name, entries := range cases {
		t.Run(name, func(t *testing.T) {
			// Arrange
			f := newFixture(t)
			data := tarball(t, entries)
			item := f.item(data, ed25519.Sign(f.key, data))

			// Act
			err := f.updater.Install(context.Background(), item)

			// Assert
			if err == nil {
				t.Fatal("installed")
			}
			if read(t, filepath.Join(f.dir, "trestle")) != "old" {
				t.Fatal("trestle was replaced")
			}
			if _, err := os.Stat(filepath.Join(filepath.Dir(f.dir), "escape")); err == nil {
				t.Fatal("wrote outside the install folder")
			}
		})
	}
}

func TestCheckFindsTheNewestRelease(t *testing.T) {
	// Arrange
	f := newFixture(t)
	f.served = []byte(feed)
	f.updater.FeedURL = f.server.URL + "/runner-appcast.xml"

	// Act
	item, found, err := f.updater.Check(context.Background(), "2026.8")

	// Assert
	if err != nil || !found || item.Version != "2026.9" {
		t.Fatalf("item = %+v, found = %v, err = %v", item, found, err)
	}
}
