package protocol

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const protocolDir = "../../../Protocol"

type fixture struct {
	Description string                       `json:"description"`
	Connections map[string]fixtureConnection `json:"connections"`
	Exchange    []fixtureStep                `json:"exchange"`
}

type fixtureConnection struct {
	Transport   string `json:"transport"`
	Interactive bool   `json:"interactive"`
	// Runner is a runner acting as a device. A connection relayed to another runner is one too,
	// once runners/relay answers.
	Runner bool `json:"runner"`
}

type fixtureStep struct {
	Connection string          `json:"connection"`
	From       string          `json:"from"`
	Message    json.RawMessage `json:"message"`
}

type envelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
	Result  json.RawMessage `json:"result"`
	Error   *struct {
		Code    *int   `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// What a response to a request must be, decided when the request is sent.
type pendingRequest struct {
	method      string
	mustFail    int // an error code, or 0
	mustNotFail int // an error code the answer mustn't have, or 0
}

type connectionState struct {
	fixtureConnection
	saidHello bool
	signedIn  bool
	pending   map[string]pendingRequest
}

func TestMessagesMatchTheSpecIndex(t *testing.T) {
	// Arrange
	spec := readSpecIndex(t)

	// Act
	var got []string
	for _, m := range Messages {
		got = append(got, describe(m))
	}

	// Assert
	if strings.Join(got, "\n") != strings.Join(spec, "\n") {
		t.Errorf("Messages doesn't match the spec's message index.\nGo:\n%s\nSpec:\n%s",
			strings.Join(got, "\n"), strings.Join(spec, "\n"))
	}
}

func TestFixtures(t *testing.T) {
	errorCodes := readSpecErrorCodes(t)
	for _, path := range fixturePaths(t) {
		t.Run(filepath.Base(path), func(t *testing.T) {
			checkFixture(t, readFixture(t, path), errorCodes)
		})
	}
}

func TestEveryMessageAppearsInAFixture(t *testing.T) {
	// Arrange
	seen := map[string]bool{}
	for _, path := range fixturePaths(t) {
		for _, step := range readFixture(t, path).Exchange {
			var env envelope
			if err := json.Unmarshal(step.Message, &env); err == nil && env.Method != "" {
				seen[env.Method] = true
			}
		}
	}

	// Act
	var missing []string
	for _, m := range Messages {
		if !seen[m.Method] {
			missing = append(missing, m.Method)
		}
	}

	// Assert
	if len(missing) > 0 {
		t.Errorf("no fixture has %s", strings.Join(missing, ", "))
	}
}

func checkFixture(t *testing.T, f fixture, errorCodes map[int]bool) {
	t.Helper()
	if f.Description == "" || len(f.Connections) == 0 || len(f.Exchange) == 0 {
		t.Fatal("a fixture needs a description, connections, and an exchange")
	}
	connections := map[string]*connectionState{}
	for name, c := range f.Connections {
		if c.Transport != "local" && c.Transport != "tls" {
			t.Fatalf("connection %s has transport %q", name, c.Transport)
		}
		connections[name] = &connectionState{fixtureConnection: c, signedIn: c.Transport == "local", pending: map[string]pendingRequest{}}
	}

	for i, step := range f.Exchange {
		conn, ok := connections[step.Connection]
		if !ok {
			t.Fatalf("step %d: unknown connection %q", i, step.Connection)
		}
		limit := MaxMessageSize
		if !conn.signedIn {
			limit = MaxUnauthenticatedMessageSize
		}
		checkFraming(t, i, step.Message, limit)
		env := decodeEnvelope(t, i, step.Message)
		switch step.From {
		case "client":
			checkClientMessage(t, i, conn, env)
		case "runner":
			checkRunnerMessage(t, i, conn, env, errorCodes)
		default:
			t.Fatalf("step %d: from is %q", i, step.From)
		}
	}

	for name, conn := range connections {
		for id, req := range conn.pending {
			t.Errorf("connection %s: request %s (%s) has no answer", name, id, req.method)
		}
	}
}

func checkClientMessage(t *testing.T, i int, conn *connectionState, env envelope) {
	t.Helper()
	if len(env.ID) == 0 || env.Method == "" || env.Result != nil || env.Error != nil {
		t.Fatalf("step %d: a client sends only requests", i)
	}
	m, ok := LookUp(env.Method)
	if !ok || m.Sender != SentByClient {
		t.Fatalf("step %d: %s isn't a client request in the spec", i, env.Method)
	}
	if !conn.saidHello && env.Method != "hello" {
		t.Fatalf("step %d: the first message on a connection is hello, not %s", i, env.Method)
	}
	conn.saidHello = true
	if env.Method == "hello" {
		var p struct {
			Interactive bool `json:"interactive"`
		}
		if err := json.Unmarshal(env.Params, &p); err != nil || p.Interactive != conn.Interactive {
			t.Fatalf("step %d: hello's interactive doesn't match the fixture's connection", i)
		}
	}

	id := string(env.ID)
	if _, dup := conn.pending[id]; dup {
		t.Fatalf("step %d: request ID %s is already waiting for an answer", i, id)
	}
	req := pendingRequest{method: env.Method}
	switch {
	case !conn.signedIn && !m.BeforeSignIn:
		req.mustFail = CodeUnauthenticated
	case m.LocalOnly && conn.Transport != "local":
		req.mustFail = CodeInvalidRequest
	case conn.Runner && m.NotForRunners:
		req.mustFail = CodeNeedsPerson
	default:
		person := conn.Interactive && !conn.Runner && saysByPerson(env.Params)
		switch needsPerson(m, env.Params) {
		case personRequired:
			if !person {
				req.mustFail = CodeNeedsPerson
			}
		case personNotRequired:
			req.mustNotFail = CodeNeedsPerson
		}
	}
	conn.pending[id] = req
}

func checkRunnerMessage(t *testing.T, i int, conn *connectionState, env envelope, errorCodes map[int]bool) {
	t.Helper()
	if env.Method != "" {
		if len(env.ID) != 0 {
			t.Fatalf("step %d: the runner sends no requests", i)
		}
		if m, ok := LookUp(env.Method); !ok || m.Sender != SentByRunner {
			t.Fatalf("step %d: %s isn't a runner notification in the spec", i, env.Method)
		}
		if !conn.signedIn {
			t.Fatalf("step %d: the runner sent %s to a connection that hasn't signed in", i, env.Method)
		}
		var p struct {
			Error *struct {
				Code *int `json:"code"`
			} `json:"error"`
		}
		if err := json.Unmarshal(env.Params, &p); err == nil && p.Error != nil && (p.Error.Code == nil || !errorCodes[*p.Error.Code]) {
			t.Fatalf("step %d: error code in %s isn't in the spec's §14", i, env.Method)
		}
		return
	}

	id := string(env.ID)
	req, ok := conn.pending[id]
	if !ok {
		t.Fatalf("step %d: a response to %s, which no request is waiting on", i, id)
	}
	delete(conn.pending, id)
	if (env.Result == nil) == (env.Error == nil) {
		t.Fatalf("step %d: a response has a result or an error, never both or neither", i)
	}
	if env.Error != nil {
		if env.Error.Code == nil || !errorCodes[*env.Error.Code] {
			t.Fatalf("step %d: error code isn't in the spec's §14", i)
		}
		if env.Error.Message == "" {
			t.Fatalf("step %d: an error needs a message", i)
		}
	}
	if req.mustFail != 0 && (env.Error == nil || *env.Error.Code != req.mustFail) {
		t.Fatalf("step %d: %s must be refused with %d", i, req.method, req.mustFail)
	}
	if req.mustNotFail != 0 && env.Error != nil && *env.Error.Code == req.mustNotFail {
		t.Fatalf("step %d: %s mustn't be refused with %d", i, req.method, req.mustNotFail)
	}
	if req.method == "hello" && env.Result != nil {
		var r struct {
			SignedIn bool            `json:"signedIn"`
			Runner   json.RawMessage `json:"runner"`
		}
		if err := json.Unmarshal(env.Result, &r); err != nil || r.SignedIn != conn.signedIn || (!r.SignedIn && r.Runner != nil) {
			t.Fatalf("step %d: hello's answer must say whether the connection is signed in, and name the runner only then", i)
		}
	}
	if env.Error == nil && (req.method == "auth/signIn" || req.method == "auth/token") {
		conn.signedIn = true
	}
	if env.Error == nil && req.method == "runners/relay" {
		conn.Runner = true
	}
}

func checkFraming(t *testing.T, i int, message json.RawMessage, limit int) {
	t.Helper()
	var compact bytes.Buffer
	if err := json.Compact(&compact, message); err != nil {
		t.Fatalf("step %d: %v", i, err)
	}
	var wire bytes.Buffer
	if err := WriteMessage(&wire, compact.Bytes()); err != nil {
		t.Fatalf("step %d: framing: %v", i, err)
	}
	got, err := ReadMessage(&wire, limit)
	if err != nil {
		t.Fatalf("step %d: unframing: %v", i, err)
	}
	if !bytes.Equal(got, compact.Bytes()) {
		t.Fatalf("step %d: the message changed through framing", i)
	}
}

func decodeEnvelope(t *testing.T, i int, message json.RawMessage) envelope {
	t.Helper()
	var env envelope
	if err := json.Unmarshal(message, &env); err != nil {
		t.Fatalf("step %d: %v", i, err)
	}
	if env.JSONRPC != "2.0" {
		t.Fatalf("step %d: jsonrpc is %q", i, env.JSONRPC)
	}
	return env
}

type personNeed int

const (
	personUnknown personNeed = iota
	personRequired
	personNotRequired
)

// The fixtures' Claude line lists its modes from most oversight to least (spec §16), so
// switching to the last always lowers oversight and switching to the first never does.
// Between them, the answer depends on the session's current mode, which this test doesn't track.
var (
	mostOversightMode  = "plan"
	leastOversightMode = "bypassPermissions"
	settingsCommands   = []string{"/plugin", "/mcp", "/permissions"}
)

func needsPerson(m Message, params json.RawMessage) personNeed {
	switch m.Person {
	case NeedsPerson:
		return personRequired
	case NeedsPersonToLowerOversight:
		var p struct {
			ModeID *string `json:"modeId"`
		}
		if json.Unmarshal(params, &p) != nil || p.ModeID == nil {
			return personUnknown
		}
		switch *p.ModeID {
		case mostOversightMode:
			return personNotRequired
		case leastOversightMode:
			return personRequired
		}
		return personUnknown
	case NeedsPersonForSettingsCommand:
		var p struct {
			Prompt []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"prompt"`
		}
		if json.Unmarshal(params, &p) != nil || len(p.Prompt) == 0 || p.Prompt[0].Type != "text" {
			return personNotRequired
		}
		command := strings.Fields(p.Prompt[0].Text + " ")[0]
		for _, c := range settingsCommands {
			if command == c {
				return personRequired
			}
		}
		return personNotRequired
	case NeedsPersonToAllowRunners:
		var p struct {
			Settings struct {
				AllowRunners *bool `json:"allowRunners"`
			} `json:"settings"`
		}
		if json.Unmarshal(params, &p) == nil && p.Settings.AllowRunners != nil && *p.Settings.AllowRunners {
			return personRequired
		}
		return personNotRequired
	}
	return personNotRequired
}

func saysByPerson(params json.RawMessage) bool {
	var p struct {
		ByPerson bool `json:"byPerson"`
	}
	return json.Unmarshal(params, &p) == nil && p.ByPerson
}

func describe(m Message) string {
	sender := map[Sender]string{SentByClient: "client", SentByRunner: "runner"}[m.Sender]
	person := map[PersonRule]string{NoPerson: "", NeedsPerson: "always", NeedsPersonToLowerOversight: "lowering oversight", NeedsPersonForSettingsCommand: "settings commands", NeedsPersonToAllowRunners: "allowing runners"}[m.Person]
	return strings.Join([]string{m.Method, sender, strconv.FormatBool(m.BeforeSignIn), person}, " | ")
}

var tableRow = regexp.MustCompile(`^\|(.*)\|$`)

// specTable returns the cells of the rows of the table under the spec's heading.
func specTable(t *testing.T, heading string) [][]string {
	t.Helper()
	file, err := os.Open(filepath.Join(protocolDir, "spec.md"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()

	var rows [][]string
	inSection := false
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "## ") {
			inSection = line == heading
			continue
		}
		match := tableRow.FindStringSubmatch(line)
		if !inSection || match == nil || strings.HasPrefix(line, "| ---") {
			continue
		}
		var cells []string
		for _, cell := range strings.Split(match[1], "|") {
			cells = append(cells, strings.TrimSpace(cell))
		}
		rows = append(rows, cells)
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if len(rows) < 2 {
		t.Fatalf("the spec has no table under %q", heading)
	}
	return rows[1:]
}

func readSpecIndex(t *testing.T) []string {
	t.Helper()
	var index []string
	for _, cells := range specTable(t, "## 15. Message index") {
		method := strings.Trim(cells[0], "`")
		index = append(index, strings.Join([]string{method, cells[1], strconv.FormatBool(cells[2] == "yes"), cells[3]}, " | "))
	}
	return index
}

func readSpecErrorCodes(t *testing.T) map[int]bool {
	t.Helper()
	codes := map[int]bool{}
	for _, cells := range specTable(t, "## 14. Errors") {
		code, err := strconv.Atoi(cells[0])
		if err != nil {
			t.Fatalf("error table: %v", err)
		}
		codes[code] = true
	}
	return codes
}

func fixturePaths(t *testing.T) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(protocolDir, "fixtures", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("no fixtures")
	}
	sort.Strings(paths)
	return paths
}

func readFixture(t *testing.T, path string) fixture {
	t.Helper()
	data, err := os.ReadFile(path) //nolint:gosec // G304: the path comes from globbing the repository's fixtures.
	if err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var f fixture
	if err := decoder.Decode(&f); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return f
}
