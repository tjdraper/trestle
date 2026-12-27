package lines

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Manifest describes one line: how to start its ACP agent, the harness it needs, how to log the
// harness in, and what changing its options needs a person for (Lines/README.md).
type Manifest struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Icon      string    `json:"icon,omitempty"`
	Agent     Command   `json:"agent"`
	Harness   *Harness  `json:"harness,omitempty"`
	Login     *Command  `json:"login,omitempty"`
	Oversight Oversight `json:"oversight"`
	// Settings are the slash commands that change settings, plugins, MCP servers, or
	// permissions, which a prompt starts with only when a person sent it.
	Settings []string `json:"settingsCommands,omitempty"`
	// SessionEnv names the environment variable the harness sets, in the commands its agent runs,
	// to the session's own ID, so a session can tell another where to report back.
	SessionEnv string `json:"sessionEnv,omitempty"`
	// RawSessionMeta is what the runner adds to the _meta of every session it starts or loads, in
	// the form the line's agent reads, such as the Claude adapter's options naming the plugin
	// that carries Trestle's skill.
	RawSessionMeta map[string]any `json:"sessionMeta,omitempty"`

	icon *Icon
	dir  string
}

// Command is a program to run, with its arguments and the environment it adds.
type Command struct {
	Command string            `json:"command"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
}

// Harness is the program a line drives, which the runner checks is installed and new enough.
type Harness struct {
	Command     string   `json:"command"`
	VersionArgs []string `json:"versionArgs"`
	Minimum     string   `json:"minimum"`
	// FallbackDirs are folders, absolute or starting with ~/, searched when the login shell's PATH
	// doesn't have the harness, such as where the harness's installer puts it.
	FallbackDirs []string `json:"fallbackDirs,omitempty"`
	// Update is how the harness updates itself, when it can.
	Update *HarnessUpdate `json:"update,omitempty"`
}

// HarnessUpdate names where the harness's own updater learns of its latest release, and the
// arguments that run that updater.
type HarnessUpdate struct {
	// Latest is an https URL answering the latest release's version as text.
	Latest string   `json:"latest,omitempty"`
	Args   []string `json:"args,omitempty"`
}

// Oversight orders the line's modes, and the values of each config option that changes
// oversight, from most oversight to least (Protocol/spec.md §5).
type Oversight struct {
	Modes         []string            `json:"modes"`
	ConfigOptions map[string][]string `json:"configOptions,omitempty"`
}

// Icon is a line's icon, as clients get it.
type Icon struct {
	MimeType string `json:"mimeType"`
	Data     string `json:"data"`
}

const manifestFile = "manifest.json"

const maxIconSize = 256 << 10

// ImportedPrefix starts what an imported session has in place of a line's ID, so no line's can.
const ImportedPrefix = "imported-"

var lineID = regexp.MustCompile(`^[a-z0-9-]+$`)

// variables are what a manifest's commands, arguments, and environment can name.
var variables = []string{"${lineDir}", "${harness}"}

var iconTypes = map[string]string{".svg": "image/svg+xml", ".png": "image/png"}

// LoadManifests reads the manifest in each folder under each of dirs, in order. A folder whose
// manifest is broken, or names a line an earlier one already did, is skipped and logged, so one
// bad line never keeps the others from running. A dir that doesn't exist has no lines.
func LoadManifests(log *slog.Logger, dirs ...string) []Manifest {
	var manifests []Manifest
	seen := map[string]bool{}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				log.Warn("couldn't read a folder of lines", "error", err)
			}
			continue
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			m, err := ReadManifest(filepath.Join(dir, e.Name()))
			switch {
			case errors.Is(err, fs.ErrNotExist):
				continue
			case err != nil:
				log.Warn("skipped a line whose manifest is broken", "error", err)
				continue
			case seen[m.ID]:
				log.Warn("skipped a line whose ID another line has", "lineId", m.ID)
				continue
			}
			seen[m.ID] = true
			manifests = append(manifests, m)
		}
	}
	return manifests
}

// ReadManifest reads and checks the manifest in dir, and the icon it names.
func ReadManifest(dir string) (Manifest, error) {
	data, err := os.ReadFile(filepath.Join(dir, manifestFile)) //nolint:gosec // G304: a line's own folder.
	if err != nil {
		return Manifest{}, fmt.Errorf("reading a line's manifest: %w", err)
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, fmt.Errorf("reading a line's manifest: %w", err)
	}
	m.dir = dir
	if err := m.check(); err != nil {
		return Manifest{}, fmt.Errorf("line %q: %w", m.ID, err)
	}
	if m.Icon != "" {
		icon, err := readIcon(filepath.Join(dir, m.Icon))
		if err != nil {
			return Manifest{}, fmt.Errorf("line %q: %w", m.ID, err)
		}
		m.icon = icon
	}
	return m, nil
}

func (m Manifest) check() error {
	if !lineID.MatchString(m.ID) {
		return errors.New("its id must be lowercase letters, digits, and -")
	}
	if strings.HasPrefix(m.ID, ImportedPrefix) {
		return errors.New("its id can't start with " + ImportedPrefix + ", which names imported sessions")
	}
	if m.Name == "" {
		return errors.New("it has no name")
	}
	if m.Agent.Command == "" {
		return errors.New("it has no agent command")
	}
	if len(m.Oversight.Modes) == 0 {
		return errors.New("it lists no modes in oversight")
	}
	if m.SessionEnv != "" && !envName.MatchString(m.SessionEnv) {
		return errors.New("its sessionEnv isn't an environment variable's name")
	}
	if m.Harness != nil && (m.Harness.Command == "" || m.Harness.Minimum != "" && parseVersion(m.Harness.Minimum) == nil) {
		return errors.New("its harness needs a command, and a minimum that's a version such as 2.1.328")
	}
	if m.Harness != nil && m.Harness.Update != nil && m.Harness.Update.Latest != "" && !strings.HasPrefix(m.Harness.Update.Latest, "https://") {
		return errors.New("its harness's update.latest must be an https URL")
	}
	if m.Harness != nil {
		for _, dir := range m.Harness.FallbackDirs {
			if !filepath.IsAbs(dir) && !strings.HasPrefix(dir, "~/") {
				return errors.New("its harness's fallbackDirs must be absolute or start with ~/")
			}
		}
	}
	if err := walkStrings(m.RawSessionMeta, func(s string) error {
		if strings.Contains(strings.ReplaceAll(s, "${lineDir}", ""), "${") {
			return errors.New("its sessionMeta names a variable other than ${lineDir}")
		}
		return nil
	}); err != nil {
		return err
	}
	commands := []Command{m.Agent}
	if m.Login != nil {
		commands = append(commands, *m.Login)
	}
	for _, c := range commands {
		for _, s := range append(append([]string{c.Command}, c.Args...), values(c.Env)...) {
			if err := checkVariables(s, m.Harness != nil); err != nil {
				return err
			}
		}
	}
	return nil
}

func values(env map[string]string) []string {
	var vs []string
	for _, v := range env {
		vs = append(vs, v)
	}
	return vs
}

func checkVariables(s string, hasHarness bool) error {
	if !hasHarness && strings.Contains(s, "${harness}") {
		return errors.New("it names ${harness} without a harness")
	}
	for _, v := range variables {
		s = strings.ReplaceAll(s, v, "")
	}
	if strings.Contains(s, "${") {
		return errors.New("it names a variable other than ${lineDir} and ${harness}")
	}
	return nil
}

func readIcon(path string) (*Icon, error) {
	mimeType, ok := iconTypes[strings.ToLower(filepath.Ext(path))]
	if !ok {
		return nil, errors.New("its icon must be an SVG or PNG file")
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("reading its icon: %w", err)
	}
	if info.Size() > maxIconSize {
		return nil, errors.New("its icon is over 256 KiB")
	}
	data, err := os.ReadFile(path) //nolint:gosec // G304: a file in the line's own folder.
	if err != nil {
		return nil, fmt.Errorf("reading its icon: %w", err)
	}
	return &Icon{MimeType: mimeType, Data: base64.StdEncoding.EncodeToString(data)}, nil
}

// SessionMeta is what the runner adds to the _meta of every session it starts or loads, with
// ${lineDir} filled in, or nil when the manifest has none.
func (m Manifest) SessionMeta() map[string]any {
	if m.RawSessionMeta == nil {
		return nil
	}
	meta, _ := replaceStrings(m.RawSessionMeta, strings.NewReplacer("${lineDir}", m.dir)).(map[string]any)
	return meta
}

// replaceStrings copies a value decoded from JSON, replacing within each string, so a folder's
// name is never read as JSON.
func replaceStrings(v any, r *strings.Replacer) any {
	switch v := v.(type) {
	case string:
		return r.Replace(v)
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, e := range v {
			out[k] = replaceStrings(e, r)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, e := range v {
			out[i] = replaceStrings(e, r)
		}
		return out
	default:
		return v
	}
}

func walkStrings(v any, f func(string) error) error {
	switch v := v.(type) {
	case string:
		return f(v)
	case map[string]any:
		for _, e := range v {
			if err := walkStrings(e, f); err != nil {
				return err
			}
		}
	case []any:
		for _, e := range v {
			if err := walkStrings(e, f); err != nil {
				return err
			}
		}
	}
	return nil
}

// expand fills in the variables of c, with harness the path of the line's harness.
func (m Manifest) expand(c Command, harness string) (path string, args, env []string) {
	r := strings.NewReplacer("${lineDir}", m.dir, "${harness}", harness)
	for _, a := range c.Args {
		args = append(args, r.Replace(a))
	}
	for k, v := range c.Env {
		env = append(env, k+"="+r.Replace(v))
	}
	return r.Replace(c.Command), args, env
}
