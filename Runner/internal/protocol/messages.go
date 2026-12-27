package protocol

// Sender is the side that sends a message. Clients send only requests, and the runner
// sends only responses and notifications.
type Sender int

// The two senders.
const (
	SentByClient Sender = iota
	SentByRunner
)

// PersonRule says when a request needs a person to have chosen it.
type PersonRule int

// The person rules of spec §5.
const (
	NoPerson PersonRule = iota
	NeedsPerson
	NeedsPersonToLowerOversight
	NeedsPersonForSettingsCommand
	NeedsPersonToAllowRunners
)

// Message describes one message of the protocol, as the spec's message index lists it.
type Message struct {
	Method string
	Sender Sender
	// BeforeSignIn is true for the requests a TLS connection can send before signing in.
	BeforeSignIn bool
	Person       PersonRule
	// LocalOnly is true for the requests only a client on the runner's own computer can send.
	LocalOnly bool
	// NotForRunners is true for the requests a runner acting as a device is refused, besides
	// those that need a person, since nobody is at it (spec §5).
	NotForRunners bool
}

// Messages is every message of the protocol, in the order of the spec's message index.
var Messages = []Message{
	{Method: "hello", Sender: SentByClient, BeforeSignIn: true},
	{Method: "health", Sender: SentByClient, BeforeSignIn: true},
	{Method: "ping", Sender: SentByClient},
	{Method: "auth/challenge", Sender: SentByClient, BeforeSignIn: true},
	{Method: "auth/signIn", Sender: SentByClient, BeforeSignIn: true},
	{Method: "auth/token", Sender: SentByClient, BeforeSignIn: true},
	{Method: "runner/status", Sender: SentByClient},
	{Method: "runner/restart", Sender: SentByClient, NotForRunners: true},
	{Method: "lines/list", Sender: SentByClient},
	{Method: "line/login/start", Sender: SentByClient, NotForRunners: true},
	{Method: "line/login/input", Sender: SentByClient, NotForRunners: true},
	{Method: "line/login/cancel", Sender: SentByClient},
	{Method: "line/harness/update", Sender: SentByClient, Person: NeedsPerson, NotForRunners: true},
	{Method: "settings/get", Sender: SentByClient},
	{Method: "settings/update", Sender: SentByClient, Person: NeedsPersonToAllowRunners, NotForRunners: true},
	{Method: "projects/list", Sender: SentByClient},
	{Method: "projects/add", Sender: SentByClient},
	{Method: "projects/remove", Sender: SentByClient},
	{Method: "projects/organize", Sender: SentByClient},
	{Method: "projects/orderFavorites", Sender: SentByClient},
	{Method: "files/browse", Sender: SentByClient},
	{Method: "files/search", Sender: SentByClient},
	{Method: "files/read", Sender: SentByClient},
	{Method: "files/readChunk", Sender: SentByClient},
	{Method: "sessions/list", Sender: SentByClient},
	{Method: "sessions/search", Sender: SentByClient},
	{Method: "imports/list", Sender: SentByClient, LocalOnly: true},
	{Method: "import/start", Sender: SentByClient, LocalOnly: true},
	{Method: "import/append", Sender: SentByClient, LocalOnly: true},
	{Method: "import/finish", Sender: SentByClient, LocalOnly: true},
	{Method: "sessionFolders/list", Sender: SentByClient},
	{Method: "sessionFolders/save", Sender: SentByClient},
	{Method: "sessionFolders/delete", Sender: SentByClient},
	{Method: "session/organize", Sender: SentByClient},
	{Method: "session/new", Sender: SentByClient},
	{Method: "session/open", Sender: SentByClient},
	{Method: "session/earlier", Sender: SentByClient},
	{Method: "session/part", Sender: SentByClient},
	{Method: "session/image", Sender: SentByClient},
	{Method: "session/unfollow", Sender: SentByClient},
	{Method: "session/setReading", Sender: SentByClient},
	{Method: "session/prompt", Sender: SentByClient, Person: NeedsPersonForSettingsCommand},
	{Method: "session/cancel", Sender: SentByClient},
	{Method: "session/setMode", Sender: SentByClient, Person: NeedsPersonToLowerOversight},
	{Method: "session/setOption", Sender: SentByClient, Person: NeedsPersonToLowerOversight},
	{Method: "session/setTitle", Sender: SentByClient},
	{Method: "session/takeOver", Sender: SentByClient},
	{Method: "session/delete", Sender: SentByClient, NotForRunners: true},
	{Method: "permission/answer", Sender: SentByClient, Person: NeedsPerson},
	{Method: "form/answer", Sender: SentByClient, Person: NeedsPerson},
	{Method: "lineForms/list", Sender: SentByClient},
	{Method: "attachment/start", Sender: SentByClient},
	{Method: "attachment/append", Sender: SentByClient},
	{Method: "attachment/finish", Sender: SentByClient},
	{Method: "attachments/usage", Sender: SentByClient},
	{Method: "attachments/clear", Sender: SentByClient, NotForRunners: true},
	{Method: "devices/list", Sender: SentByClient},
	{Method: "devices/revoke", Sender: SentByClient, NotForRunners: true},
	{Method: "notifications/get", Sender: SentByClient},
	{Method: "notifications/update", Sender: SentByClient},
	{Method: "notifications/register", Sender: SentByClient},
	{Method: "notifications/setKey", Sender: SentByClient, NotForRunners: true},
	{Method: "notifications/removeKey", Sender: SentByClient, NotForRunners: true},
	{Method: "notifications/test", Sender: SentByClient},
	{Method: "notifications/setAtComputer", Sender: SentByClient, NotForRunners: true},
	{Method: "notifications/shouldShow", Sender: SentByClient},
	{Method: "pairing/open", Sender: SentByClient, Person: NeedsPerson},
	{Method: "pairing/close", Sender: SentByClient},
	{Method: "pairing/pair", Sender: SentByClient, BeforeSignIn: true},
	{Method: "runners/pair", Sender: SentByClient, LocalOnly: true},
	{Method: "runners/list", Sender: SentByClient, LocalOnly: true},
	{Method: "runners/forget", Sender: SentByClient, LocalOnly: true},
	{Method: "runners/relay", Sender: SentByClient, LocalOnly: true},
	{Method: "connection/closing", Sender: SentByRunner},
	{Method: "runner/changed", Sender: SentByRunner},
	{Method: "line/changed", Sender: SentByRunner},
	{Method: "line/login/prompt", Sender: SentByRunner},
	{Method: "line/login/finished", Sender: SentByRunner},
	{Method: "settings/changed", Sender: SentByRunner},
	{Method: "projects/changed", Sender: SentByRunner},
	{Method: "sessions/changed", Sender: SentByRunner},
	{Method: "session/event", Sender: SentByRunner},
	{Method: "session/caughtUp", Sender: SentByRunner},
	{Method: "session/reset", Sender: SentByRunner},
	{Method: "session/state", Sender: SentByRunner},
	{Method: "permission/requested", Sender: SentByRunner},
	{Method: "permission/resolved", Sender: SentByRunner},
	{Method: "form/requested", Sender: SentByRunner},
	{Method: "form/resolved", Sender: SentByRunner},
	{Method: "pairing/completed", Sender: SentByRunner},
}

// LookUp returns the message with this method, and whether there is one.
func LookUp(method string) (Message, bool) {
	for _, m := range Messages {
		if m.Method == method {
			return m, true
		}
	}
	return Message{}, false
}

// Error codes the fixtures' checks act on. The spec's §14 lists them all.
const (
	CodeUnauthenticated = 1001
	CodeNeedsPerson     = 1004
	CodeInvalidRequest  = -32600
)
