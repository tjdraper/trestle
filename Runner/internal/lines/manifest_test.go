package lines

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func writeManifest(t *testing.T, sessionMeta any) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), `a "quoted" line`)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest, _ := json.Marshal(map[string]any{
		"id":          "claude",
		"name":        "Claude",
		"agent":       map[string]any{"command": "agent"},
		"oversight":   map[string]any{"modes": []string{"default"}},
		"sessionMeta": sessionMeta,
	})
	if err := os.WriteFile(filepath.Join(dir, manifestFile), manifest, 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestSessionMetaFillsInTheLinesFolder(t *testing.T) {
	// Arrange
	dir := writeManifest(t, map[string]any{"claudeCode": map[string]any{"options": map[string]any{
		"plugins": []any{map[string]any{"type": "local", "path": "${lineDir}/plugin"}},
	}}})

	// Act
	m, err := ReadManifest(dir)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"claudeCode": map[string]any{"options": map[string]any{
		"plugins": []any{map[string]any{"type": "local", "path": dir + "/plugin"}},
	}}}
	if got := m.SessionMeta(); !reflect.DeepEqual(got, want) {
		t.Errorf("the session meta is %v, want %v", got, want)
	}
	if m.RawSessionMeta["claudeCode"].(map[string]any)["options"].(map[string]any)["plugins"].([]any)[0].(map[string]any)["path"] != "${lineDir}/plugin" {
		t.Error("filling in the session meta changed the manifest's own")
	}
}

func TestSessionMetaNamesNoOtherVariable(t *testing.T) {
	// Arrange
	dir := writeManifest(t, map[string]any{"env": []any{"${harness}"}})

	// Act
	_, err := ReadManifest(dir)

	// Assert
	if err == nil {
		t.Error("ReadManifest took a session meta naming ${harness}, which isn't known when it's read")
	}
}

func TestAManifestWithoutSessionMetaAddsNone(t *testing.T) {
	// Arrange
	dir := writeManifest(t, nil)

	// Act
	m, err := ReadManifest(dir)

	// Assert
	if err != nil || m.SessionMeta() != nil {
		t.Errorf("ReadManifest gave session meta %v and error %v, want neither", m.SessionMeta(), err)
	}
}

func TestNoLineTakesAnImportedSessionsID(t *testing.T) {
	// Arrange
	dir := writeManifest(t, nil)
	path := filepath.Join(dir, manifestFile)
	if err := os.WriteFile(path, []byte(`{"id":"imported-amp","name":"Amp","agent":{"command":"agent"}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	// Act
	_, err := ReadManifest(dir)

	// Assert
	if err == nil {
		t.Error("a line whose ID starts with imported- was accepted")
	}
}
