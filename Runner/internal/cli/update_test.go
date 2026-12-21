package cli

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const updateFeed = `<rss xmlns:sparkle="http://www.andymatuschak.org/xml-namespaces/sparkle"><channel><item>
<sparkle:version>2026.9</sparkle:version>
<enclosure sparkle:os="linux-x86_64" url="https://example.com/a.tar.gz" length="1" sparkle:edSignature="c2ln"/>
<enclosure sparkle:os="linux-aarch64" url="https://example.com/b.tar.gz" length="1" sparkle:edSignature="c2ln"/>
</item></channel></rss>`

func updateEnv(t *testing.T) Env {
	t.Helper()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(updateFeed))
	}))
	t.Cleanup(server.Close)
	return Env{
		Version: "2026.8", Platform: "Linux", Executable: t.TempDir() + "/trestle",
		UpdatesFeed: server.URL + "/runner-appcast.xml", UpdatesKey: "key", HTTP: server.Client(),
		LoginProgram: func(context.Context) string { return "" },
	}
}

func TestUpdateRefusesCopiesThatDontUpdateThemselves(t *testing.T) {
	cases := map[string]func(*Env){
		"on the Mac":                func(e *Env) { e.Platform = "macOS" },
		"built without a feed":      func(e *Env) { e.UpdatesFeed = "" },
		"built without a key":       func(e *Env) { e.UpdatesKey = "" },
		"built from a working tree": func(e *Env) { e.Version = "dev" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			// Arrange
			env := updateEnv(t)
			change(&env)

			// Act
			r := runWith(&lockedBuffer{}, env, "", "update", "--check")

			// Assert
			if r.code != exitFailed {
				t.Fatalf("code = %d, stdout = %q", r.code, r.stdout)
			}
		})
	}
}

func TestUpdateCheckSaysWhatsAvailable(t *testing.T) {
	// Arrange
	env := updateEnv(t)

	// Act
	r := runWith(&lockedBuffer{}, env, "", "update", "--check")

	// Assert
	if r.code != 0 || !strings.Contains(r.stdout, "trestle 2026.9 is available") {
		t.Fatalf("code = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
	}
}

func TestUpdateSaysWhenItsTheNewest(t *testing.T) {
	// Arrange
	env := updateEnv(t)
	env.Version = "2026.9"

	// Act
	r := runWith(&lockedBuffer{}, env, "", "update")

	// Assert
	if r.code != 0 || !strings.Contains(r.stdout, "is the newest") {
		t.Fatalf("code = %d, stdout = %q, stderr = %q", r.code, r.stdout, r.stderr)
	}
}

func TestUpdateRefusesAFolderItCantChange(t *testing.T) {
	// Arrange
	env := updateEnv(t)
	env.Executable = "/usr/lib/trestle/trestle"

	// Act
	r := runWith(&lockedBuffer{}, env, "", "update")

	// Assert
	if r.code != exitFailed || !strings.Contains(r.stderr, "package manager") {
		t.Fatalf("code = %d, stderr = %q", r.code, r.stderr)
	}
}
