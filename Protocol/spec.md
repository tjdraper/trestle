# The Trestle protocol

Version 1. Every client (TrestleKit, the Linux app, and the CLI and TUI) and the runner implement this, and every client's tests read the fixtures in `fixtures/` (§16). A change to the protocol changes this file and the fixtures first, then each client.

The protocol carries what a client needs from a runner: its lines, projects, and sessions, a session's content as it streams, permission requests and forms for a person to answer, attachments, logging a line in, devices, and pairing. A session's content is ACP's (Agent Client Protocol v1), passed through from the line unchanged. A new ACP update or field reaches the apps without a change here. A new ACP feature that the client has to advertise needs the runner to advertise it (§9), which is a change to the runner but not to this protocol.

## 1. Conventions

- **Messages are JSON-RPC 2.0:** requests with `id`, `method`, and `params`, responses with the request's `id` and either `result` or `error`, and notifications with `method` and `params` but no `id`. Every message has `"jsonrpc": "2.0"`.
- **The client sends only requests. The runner sends only responses and notifications.** The runner never asks a client anything, so a client never has to answer. Everything the runner wants a person to answer, such as a permission request, is a notification, and a person answers it with a request.
- **Request IDs** are integers between -2^53 and 2^53, or strings, that the client chooses, unique among its requests that haven't been answered yet on that connection. The runner sends each ID back exactly as it came. Responses can arrive in a different order from their requests.
- **Notifications about one session arrive in order,** and a response comes before any notification its request causes, such as `session/open`'s answer before the session's events. Nothing else about ordering is promised.
- **Field names are camelCase,** and string values that work as a kind or state are camelCase too, as `waitingOnPerson`. ACP content keeps ACP's own names, which use snake_case values, such as `agent_message_chunk`.
- **Unknown fields are ignored,** by both sides. An unknown notification is ignored. An unknown request gets `-32601`.
- **Paths are absolute.** Times are RFC 3339 in UTC, such as `2026-12-11T15:04:05Z`. Binary data, such as keys, signatures, and attachment chunks, is standard base64 with padding.
- **IDs the runner makes,** such as a permission ID or a position, are opaque. A client compares them only for equality and never parses or builds one.
- **Sessions are named `<lineId>:<harness session ID>`,** such as `claude:4f9d2c1e-0000-4000-8000-000000000001`, so two lines can't collide. A line ID is lowercase letters, digits, and `-`, so it never holds the `:`. ACP content inside a message keeps the harness's own session IDs.

## 2. Framing

The same framing runs over the Unix socket on the runner's own computer and inside TLS 1.3 to other computers. There's no WebSocket, since neither Qt's `QWebSocket` nor `URLSessionWebSocketTask` reaches a Unix socket.

- **Each message is a 4-byte unsigned length, big-endian, followed by that many bytes of UTF-8 JSON,** holding one JSON object. A length of zero isn't allowed.
- **A message is at most 16 MiB.** Before a TLS connection has signed in (§4), it's at most 64 KiB. Attachments upload in chunks to fit (§11).
- **The receiver reads the length before anything else,** and when it's zero or over the limit, it closes the connection without reading the body or answering. The same goes for a body that isn't one JSON object. The runner never parses a message larger than the limit for the connection's state.
- **The runner's socket** is `runner.sock` in its data directory (§4 of the plan), which only its user can open. The runner also checks each connection's user with `getpeereid` on the Mac and `SO_PEERCRED` on Linux, and closes one from any other user without reading from it.

## 3. Connecting

The first message on every connection is `hello`. The runner closes a connection whose first message is anything else.

```json
{"jsonrpc": "2.0", "id": 1, "method": "hello", "params": {
  "protocolVersion": 1,
  "features": ["pieces"],
  "client": {"name": "Trestle", "version": "0.1.0", "platform": "macOS"},
  "interactive": true
}}
```

- **`protocolVersion`** is the latest major version the client speaks. A major version changes only for a change an older side can't ignore.
- **`features`** are names of additions within a major version that the client handles. A feature is used only when both sides list it. Version 1 has one, `pieces`, for opening a session in pieces (§9).
- **`interactive`** is `false` when no person can answer at this client, such as the CLI without a terminal or with `--json`, or a runner acting as a device (C2). §5 says what it changes.

The runner answers with the version they'll use:

```json
{"jsonrpc": "2.0", "id": 1, "result": {
  "protocolVersion": 1,
  "features": ["pieces"],
  "signedIn": true,
  "runner": {"name": "Ivy", "version": "0.1.0", "keyHash": "xF1Oc0e5n7xh4gCDOJPzCbeFsDqE/gs+AlCKoxDBJHc="}
}}
```

- **The version** is the client's when the runner speaks it, and otherwise the runner's latest. A client that doesn't speak the answered version closes the connection and says which side to update.
- **When the runner speaks no version as old as the client's,** it answers with `unsupportedVersion` (1000), with `data.supported` holding its oldest and latest, and closes the connection. The client says to update the app.
- **`signedIn`** is `true` on the Unix socket, where being the same user on the same computer is the check (§4 of the plan), and `false` on TLS until the client signs in (§4). `runner` is left out until then, so a connection that hasn't signed in learns nothing about the runner.
- **`runner.keyHash`** is the SHA-256 of the runner's public key in base64, the one devices pin (§4), so a client on the same computer can make and open session links (§17). A client over TLS uses the key it pinned instead.
- **The runner speaks ACP v1** with every line. When Trestle moves to ACP v2, that's a new major version of this protocol, unless the runner translates.

## 4. Signing in

Only TLS connections sign in. The runner's certificate is self-signed for its identity key, and the client pins the SHA-256 of that public key's X9.63 form, which it got when pairing (§12). It ignores the certificate's chain, name, and dates, and it refuses a connection whose key doesn't match without sending anything.

Every key here is P-256. A public key is its X9.63 uncompressed form, and a signature is ECDSA with SHA-256 in DER form, as the Secure Enclave makes it.

**Before signing in,** a TLS connection can send only `hello`, `health`, `auth/challenge` with the purpose `signIn`, `auth/signIn`, `auth/token`, and `pairing/pair` while a pairing window is open (§12). These are marked in the index (§15). For any other request, the runner parses the message, at most 64 KiB (§2), only as far as its JSON-RPC envelope, and answers `unauthenticated` (1001) without decoding or routing its parameters. A connection that hasn't signed in within 30 seconds is closed, and each address can hold at most 8 connections that haven't signed in.

```json
{"jsonrpc": "2.0", "id": 2, "method": "auth/challenge", "params": {"deviceId": "d_2kq7", "purpose": "signIn"}}
{"jsonrpc": "2.0", "id": 2, "result": {"challengeId": "c_81fz", "nonce": "q2Kp0wq8f1xY6nE3n1m7Qw==", "expiresAt": "2026-12-11T15:05:05Z"}}
```

The runner answers a challenge for any device ID, so asking can't tell anyone which devices exist. For an unknown device it checks the signature against a fixed dummy key, so the time an answer takes doesn't tell either. A challenge is single use, expires after a minute, and works only on the connection that asked for it, which can hold at most 4 at once. The device signs these bytes, lines joined with `\n` and no newline at the end:

```text
trestle-sign-in-v1
<runner key hash, base64>
<deviceId>
<nonce>
```

```json
{"jsonrpc": "2.0", "id": 3, "method": "auth/signIn", "params": {"deviceId": "d_2kq7", "challengeId": "c_81fz", "signature": "MEUCIQ…"}}
{"jsonrpc": "2.0", "id": 3, "result": {"token": "t_Jx0…", "expiresAt": "2026-12-11T16:04:05Z", "runner": {"name": "Ivy", "version": "0.1.0", "keyHash": "xF1Oc0e5n7xh4gCDOJPzCbeFsDqE/gs+AlCKoxDBJHc="}}}
```

- **`app`** in `auth/signIn` or `auth/token`, which a client may leave out, is the build of the app signing in: `{"version": "2026.3", "build": "11", "expiresAt": "2027-03-17T12:00:00Z"}`, with `expiresAt` when the build stops opening, such as a TestFlight build 90 days after it was uploaded, or `null` for one that doesn't. The runner keeps it for the device until the next sign-in, which may name another build or none, and warns before it expires (§12). A `version` or `build` that's empty, over 32 characters, or holds a control character, or an `expiresAt` that isn't an RFC 3339 time, leaves the build out, and the sign-in goes ahead. A runner acting as a device reports none.
- **The connection is signed in** from this answer until the token expires, an hour later. Before then the client signs in again on the same connection, and gets a new token. When it doesn't, the runner sends `connection/closing` and closes it.
- **`auth/token`** with `deviceId` and `token` signs a new connection in with a token that hasn't expired, and answers with its `expiresAt` and `runner`, so a phone that lost its connection for a moment reconnects without signing again. The token is a secret: the client keeps it in memory or the platform's secure storage, and the runner keeps only its hash.
- **Every failure is `signInFailed` (1002),** with the same message, whether the device is unknown or revoked, the signature is wrong, or the challenge or token has expired or was used.
- **Tokens, pairing tokens, and nonces** are at least 128 random bits.
- **Failed sign-ins and pairing attempts are rate limited** per address and per device ID, never for everyone at once: 5 failures within 15 minutes lock the address or device out until the oldest of them is 15 minutes old. An IPv6 address counts by its /64, since one computer usually holds a whole /64. Past an address's limit, the runner answers `rateLimited` (1003) with `data.retryAfter` in seconds, without checking the request. Past a device's limit, it still checks each signature and accepts a good one, since anyone can send a device ID and the limit mustn't lock the real device out. The runner keeps a bounded number of counters, dropping the oldest, and keeps none for device IDs it doesn't know.
- **Revoking a device** (§12) closes its connections at once, after `connection/closing` with the reason `revoked`, and its tokens stop working.

`health` answers `{}`, and nothing else, so a client or a monitor can tell that the runner is up before signing in.

## 5. Messages that need a person

A paired device or a program on the runner's computer can do what a person can, except these, which need a person there (§8 of the plan):

| Message | Needs a person |
| --- | --- |
| `permission/answer` | always |
| `form/answer` | always |
| `session/setMode`, `session/setOption` | when the change lowers the session's oversight |
| `session/prompt` | when the prompt starts with a slash command the line's manifest lists as changing settings, plugins, MCP servers, or permissions, such as Claude's `/plugin`, `/mcp`, and `/permissions`, which the Claude adapter runs without asking permission |
| `settings/update` | when it turns `allowRunners` on (§6), which lets other runners drive this one's sessions |
| `pairing/open` | always, and the runner checks that someone is there (below) |
| `line/harness/update` | always |

**What a client checks before sending one,** and sends `"byPerson": true` in its parameters only when it holds:

- **In the apps,** a person chose this in the app's native interface: the bar where permission requests are answered, a form sheet, or a mode picker. Never in the transcript's web view, whose bridge carries no answers, and never on a timer or as a default.
- **In the TUI,** the person also proved they were there when it opened, with Touch ID or the account password, and again whenever it had sat idle. It signs in as the app on the same computer, with the app's device key, so a runner sees one device.
- **In the CLI and TUI,** the person typed the choice at an interactive terminal and then confirmed it at a prompt. Without a terminal, or with `--json`, the client sends `"interactive": false` in `hello` and refuses before sending anything.

**What the runner refuses with `needsPerson` (1004),** without acting on the request:

- a request without `"byPerson": true`
- any of these from a connection that said `"interactive": false` in `hello`
- any of these from a runner acting as a device, whatever it says. A device is a runner when it paired through a window opened for a runner (§12), never because it says so.

**A runner acting as a device** acts for agents, with nobody at it. Besides the messages above, the runner refuses it these with `needsPerson`, whatever its parameters: `runner/restart`, `settings/update`, `devices/revoke`, `line/login/start`, `line/login/input`, `session/delete`, `attachments/clear`, `notifications/setKey`, `notifications/removeKey`, and `notifications/setAtComputer`. Everything else works, so it can start, prompt, follow, and cancel sessions (§12).

**Oversight** comes from the line's manifest, never from how the line labels an option. The manifest lists the line's modes from most oversight to least, such as `plan`, `default`, `acceptEdits`, `auto`, then `bypassPermissions` for Claude, and names each config option that changes oversight, with its values in the same order. A mode or value the manifest doesn't list counts as the least oversight of all, so a new mode in the harness needs a person until the manifest says otherwise. A config option the manifest doesn't name needs no person, so a manifest has to name every option that changes permissions.

**Opening a pairing window** needs proof that someone is there, in `presence`:

- `{"kind": "runner"}`: only on the Unix socket of a Mac. The runner asks on its own computer and waits up to a minute for Touch ID or the account password through LocalAuthentication.
- `{"kind": "password", "password": "…"}`: only on the Unix socket of a Linux runner, which runs as a service with nobody to ask. The client asks for the account password itself, at an interactive terminal or in the app's own dialog, and the runner checks it with PAM's `unix_chkpwd`. Neither side logs or keeps it, and wrong passwords count toward the rate limit (§4), so an agent on the socket can't guess its way in.
- `{"kind": "deviceKey", "challengeId": "…", "signature": "…"}`: from a paired device with a presence key, which it registered when it paired. The platform asks for Face ID, Touch ID, or the passcode before the key signs. The Linux app, which has no platform to ask, keeps the key encrypted with the account password of its computer, and asks for that each time. The password never goes to the runner. The TUI proves it with the app's key and the same rules: on a Mac the app's helper signs once a person answers the system's dialog, never over SSH, and on Linux the TUI asks for the account password again, even though it was given to open it. The device gets a challenge with `auth/challenge` and the purpose `presence`, and signs the same lines as signing in, with the first line `trestle-presence-v1` and a last line `pairing/open`.

A device without a presence key, such as the CLI on Linux, opens a pairing window only on the runner's own computer.

**What this doesn't stop.**

- Every program running as you can reach the Unix socket (§4 of the plan), and a paired device holds its key. Either could claim `"interactive": true` and `"byPerson": true`. So for everything but pairing, the person rule holds because Trestle's own clients keep it, and the runner's checks catch a client that says it can't ask a person, such as the CLI run plainly by an agent.
- The CLI's terminal check stops an agent that runs `trestle` as a command, but not one that drives it through a pseudo-terminal or tmux and types the confirmation itself. The TUI's password stops an agent that starts its own, but not one that types into a TUI a person left open in tmux before it locks.
- On Linux, any program running as you can read the app's device keys from an unlocked keyring, whether or not the TUI is there. On a Mac, only programs signed for the app's keychain group can.
- The runner can't tell that a presence key needs Face ID or Touch ID: a device registers its own presence key when it pairs, and a modified client could register an ordinary key. So `pairing/open` is checked by the runner itself only with `{"kind": "runner"}`. With `deviceKey`, it holds because Trestle's own apps keep the key in the Secure Enclave behind user presence, or on Linux encrypted with the account password. A program that reads the Linux app's keyring can still guess at that password offline, slowed by scrypt.
- A runner acting as a device is refused all of these, since its kind comes from how it paired. But any program on its computer can drive this runner through it (§12), so turning `allowRunners` on trusts every program running as you on each runner that pairs.

## 6. The runner and its lines

`runner/status` answers with the runner's name, version, and platform:

```json
{"runner": {"name": "Ivy", "version": "2026.1", "build": "2026.1", "os": "macOS", "arch": "arm64", "app": "/Applications/Trestle.app", "pairingFailures": {"count": 3, "latest": "2026-12-16T10:00:00Z"}}}
```

- **`build`** is the build of the app or package that carries the runner, which goes up with every release, so a client compares it to tell an older runner from a newer one. It's left out of a runner built outside a release, such as from source.
- **`app`** is the path of the `Trestle.app` that carries the runner, on a Mac, so the app can tell a runner registered from another copy of itself. Only a client on the Unix socket gets it.
- **`pairingFailures`** is how many `pairing/pair` attempts failed in the last 24 hours, and when the latest did: a wrong, used, or expired token, no pairing window open, or an address refused for too many failures (§4). It's left out when there were none. The runner keeps the count in memory only, so a restart forgets it, and logs only the count. A client shows it as a notice, since someone on the network may be guessing.
- **`runner/changed`** carries `runner`, exactly as `runner/status` would answer that connection, to every signed-in connection whenever `pairingFailures` changes. The runner sends at most one every 10 seconds, so a flood of attempts from many addresses can't flood the clients, and the one after the wait carries the latest state.

`runner/restart` restarts the runner, as after updating it (§4 of the plan). It answers at once with `turnsRunning`, the number of turns under way. The runner then starts no new turn, refusing a prompt with `restarting` (1006), and waits for the turns under way, and the prompts already waiting behind them, to end, for at most 10 minutes. It cancels any still running, closes every connection with `connection/closing` and the reason `runnerStopping`, and exits, so launchd or systemd starts it again, from the binary now at its path. A runner run in a terminal only exits. A runner acting as a device is refused it (§5).

```json
{"turnsRunning": 2}
```

`lines/list` answers with every line the runner has, in `lines`. Each line:

```json
{
  "lineId": "claude",
  "name": "Claude",
  "icon": {"mimeType": "image/svg+xml", "data": "PHN2Zy8+"},
  "state": "running",
  "harness": {"version": "2.1.330", "minimum": "2.1.328", "latest": "2.1.331", "updatable": true},
  "capabilities": {"prompt": {"image": true, "audio": false, "embeddedContext": true}, "setTitle": true, "delete": true, "read": true, "steer": true},
  "login": {"state": "authenticated", "accounts": [{"label": "Claude Max", "active": true}]},
  "quota": {"pools": [{"poolId": "five-hour", "label": "Claude usage", "state": "available", "meters": [{"meterId": "five-hour", "usedPercent": 40, "window": "5h", "resetsAt": "2026-12-16T15:00:00Z", "status": "ok"}]}]},
  "oversight": {"modes": ["plan", "default", "acceptEdits", "auto", "bypassPermissions"], "configOptions": {"mode": ["plan", "default", "acceptEdits", "auto", "bypassPermissions"]}},
  "settingsCommands": ["plugin", "mcp", "permissions"],
  "offered": {
    "acp": {"modes": {"currentModeId": "auto", "availableModes": [ ]}, "configOptions": [ ]},
    "commands": [{"name": "review", "description": "Review a pull request", "input": {"hint": "PR number"}}]
  }
}
```

- **`capabilities`** says what the line offers, from its ACP `initialize` answer: `prompt` is ACP's prompt capabilities, so a client knows which content it can attach, and `setTitle`, `delete`, and `read` say whether `session/setTitle` reaches the harness, `session/delete` works, and a session can be read without opening it (§9). `steer` says whether a person's prompt during a turn goes into it (§9, Sending), as the Claude adapter's `_session/steering` allows when its `initialize` answer has `_meta.steering.supported`. It's left out until the line has started.
- **`state`** is `starting`, `running`, `restarting` after a crash, `crashed` when it keeps crashing and the runner has stopped restarting it, `harnessMissing` when the runner can't find the harness, or `harnessTooOld` when it's older than `harness.minimum`. `harness.version` is left out when the runner can't tell.
- **`harness.latest`** is the newest release the harness publishes, from where its own updater looks, when it's newer than `harness.version`, and left out otherwise. The runner checks about once a day, and again after an update. `harness.updatable` is `true` when the manifest names an update command, so `line/harness/update` can run it.
- **While `harnessMissing`,** `harness.loginShell` names the login shell whose PATH the runner searched, such as `zsh`, and `harness.loginShellFailed` is `true` when that shell couldn't be read, so only the runner's own PATH was searched. On the Mac that's usually the shell waiting on a privacy prompt, such as for iCloud Drive, that nobody has answered. A client says the harness wasn't found on that shell's PATH, rather than that it isn't installed, since a terminal running another shell may find it. The runner also searches the manifest's fallback folders (`Lines/README.md`). Listing lines checks a missing harness again, reading the login shell's PATH again at most every few seconds.
- **`login`** is ACP's authentication status, passed through with ACP's own values: `state` is `authenticated`, `unauthenticated`, `not_required`, or `unknown`, and a client treats any other value as `unknown`. `accounts` is for display only, and clients never log it. ACP's `auth/status` is still unstable, so the runner uses it only when the line advertises it. Otherwise the line reports `unknown` until a request fails with ACP's `auth_required`, then `unauthenticated` until a login succeeds.
- **`quota`** is the line's usage limits, as ACP's `quota/status` answers it, passed through unchanged, so a client reads the fields it knows and ignores the rest. `pools` lists each pool of usage, such as a 5-hour and a weekly one: `poolId`, and optionally `label`, `description`, and `state` (`available`, `exhausted`, `unavailable`, or another value, which a client treats as `available`), and its `meters`, each with `meterId` and optionally `label`, `usedPercent`, `used`, `limit`, `remaining`, `unit`, `window`, `resetsAt` (ISO 8601), and `status` (`ok`, `warning`, `exceeded`, or another value, which a client treats as `ok`). ACP's quota is still unstable, so the runner asks `quota/status` once the line has started, only when the line advertises `agentCapabilities.quota`, and replaces what it keeps with each `quota/status_update`. The runner advertises nothing for it in `initialize`. `quota` is left out when the line doesn't report one, and while the line isn't running. Clients never log it.
- **`oversight`** and **`settingsCommands`** are the manifest's (§5 and `Lines/README.md`): its modes and the values of each config option that changes oversight, from most oversight to least, and the slash commands that change settings. A client uses them to ask a person before sending a change that needs one, rather than after the runner refuses it. The runner decides with its own copy either way.
- **`offered`** is what the line last offered a session, so a client can show a session's options and commands before the session is open in its line, such as in a draft of a new one. `acp` is the line's last answer to `session/new` as `session/open` passes it (§9): its modes, models, and config options, with their values in a new session. Until a session starts, it's the last answer to `session/load` or `session/resume`. `commands` is the `availableCommands` of the line's last `available_commands_update` from any session. The runner keeps both in its store, across restarts, and leaves out `offered` until it has either. A harness can change what it offers when it updates itself, such as adding a model, so the runner reads the harness's version every 15 minutes, and whenever a running line's harness isn't the version its `acp` came from, it opens a session with no prompt in an empty folder of its own, the same one each time, takes its answer and commands, and closes it. No model is asked anything, no client sees that session, and the runner tries once for each version. They're the lists the harness offered, never its settings, and a session's own come in its events once it's open.
- **`line/changed`** carries a whole line whenever any of it changes, to every signed-in connection.

### Updating a harness

`line/harness/update` with `lineId` runs the update command the line's manifest names, such as `claude update`, on the runner's computer, and answers once it has finished and the runner has read the harness's version again, with the line's `harness`. A line whose manifest names no update command is refused with `-32602`. It fails with `harnessUpdateFailed` (1025), with the command's last lines of output in `data.output`, when the command fails, runs for more than 5 minutes, or finishes with the harness's version unchanged while a newer release is out, as `claude update` does when a package manager installed Claude Code. A `line/changed` follows with the new version. Only one update runs per line at a time, and a second waits for the first. It needs a person (§5), since nothing updates without someone choosing to.

```json
{"harness": {"version": "2.1.331", "minimum": "2.1.328", "updatable": true}}
```

### Settings

The runner keeps its settings in its store. `settings/get` answers with `settings`, holding every one. `settings/update` with `settings`, holding only those to change, checks them all before changing any, refuses a value out of range or a setting it doesn't know with `-32602`, and answers with every setting. `settings/changed` then carries every setting to each signed-in connection.

```json
{"settings": {"allowRunners": false, "buildExpiryWarnings": true, "closeIdleSessionsAfter": 600, "listenAddresses": [], "listenPort": 4485}}
```

| Setting | Meaning |
| --- | --- |
| `allowRunners` | Whether other runners can pair with this one and drive its sessions (§12). `false` by default. Turning it on needs a person (§5). Turning it off closes every connection from a runner, and refuses runners signing in until it's on again, without forgetting them. |
| `buildExpiryWarnings` | Whether the runner warns before a build of the app a paired device runs expires (§12). `true` by default. With several runners, turning it off on all but one sends each warning once. |
| `closeIdleSessionsAfter` | Seconds a session stays open in its line while it's `idle` and nobody follows it, before the runner closes it so a terminal can resume it safely (§6 of the plan). From 60 to 86400, and 600 by default. |
| `listenAddresses` | The IP addresses the runner serves TLS on, beyond its Unix socket, such as its Tailscale address, or `["all"]` alone for every address the computer has. At most 16, and none by default. An address the computer doesn't have yet, such as Tailscale's before it logs in, is listened on within a few seconds of appearing. |
| `listenPort` | The TCP port for `listenAddresses`. From 1024 to 65535, and 4485 by default. |

### Logging a line in

The runner runs the manifest's login command, such as `claude auth login`, in a pseudo-terminal, and relays it to the one connection that started it, so you can log in to Claude on Ivy from your phone.

1. `line/login/start` with `lineId` answers with a `loginId`. Only one login runs per line at a time. A second start cancels the first.
2. `line/login/prompt` carries what the command asks: `text` to show, a `url` to offer to open in the browser when there is one, and `expectsInput` when it waits for something to be pasted back, such as a code.
3. `line/login/input` with `loginId` and `text` passes it to the command, followed by a newline. `text` is one line of at most 4 KiB with no control characters, since it goes into a terminal, and anything else is refused with `-32602`. Neither side logs it.
4. `line/login/finished` ends it, with `outcome` `succeeded`, `failed` with an `error` object (`loginFailed`, 1024), or `cancelled`. `line/login/cancel` stops it early. A `line/changed` with the new login state follows a success.

## 7. Projects and folders on disk

A project is a folder on the runner's computer where sessions run (§6 of the plan). Each project is `{"projectId", "path", "name", "sessionCount", "updatedAt", "favorite"}`, where `name` is the folder's name and `favorite` is whether it's one of the runner's favorite projects. It also has `access` when the runner can't list the folder: `denied` when it lacks permission to, and `waiting` when listing hasn't finished within 5 seconds, which on a Mac means a privacy prompt for `Trestle.app` that nobody has answered, since macOS blocks the read until someone does. `access` is left out when the folder can be read or is missing, and a session in a folder with `access` can fail or stall.

The runner checks every project's folder when it starts, when a project is added, and about every 5 minutes, by reading one entry of it on a goroutine of its own, so a blocked read stalls nothing. It runs one check per folder at a time, and a read that finishes late updates the result. It logs only how many folders are `denied` and `waiting`.

- `projects/list` answers with `projects`: the favorites first, in their order, then the rest by path.
- `projects/add` with `path` answers with `project`. Starting a session in a folder adds it too.
- `projects/remove` with `projectId` forgets the project in Trestle. Its sessions stay in the harness, and the project comes back when one is listed again.
- `projects/organize` with `projectId` and `favorite` adds the project to the favorites, at the end, or takes it out, and answers `{}`.
- `projects/orderFavorites` with `projectIds` puts those favorites first, in that order, with any it leaves out after them in their order, and answers `{}`. An ID that isn't a favorite is ignored, so two devices reordering at once never fail.
- **`projects/changed`** comes to every connection subscribed to the session list (§8) when a project is added, removed, or organized, the favorites' order changes, or any project's `access` changes, with the whole list in `projects`, as `projects/list` answers it.
- `files/browse` with `path`, or without it for the home folder, answers with `path`, `parent` (`null` at the root), and `folders`, each `{"name", "path"}`. It lists folders only, so a client can choose a project folder on another computer. A link or, on a Mac, a Finder alias to a folder is listed too; an alias's `path` is the folder it leads to.
- `files/search` with `path`, an absolute folder, and `query` answers with up to 50 `files`, each `{"path", "folder"}`, its path relative to `path` and whether it's a folder, best match first, for mentioning a project's files in a prompt. A match has the query's characters in order, ignoring case, and ranks higher the more of them start one of the path's parts, follow one another, or fall in its last part, then shorter paths first. An empty query answers with the shortest paths first. In a Git repository it searches what `git ls-files --cached --others --exclude-standard` lists, and the folders holding them, and otherwise every file and folder below `path` except hidden ones, up to 20,000 entries either way. It keeps a folder's listing for a few seconds, since a client searches again with each keystroke. A `path` that isn't an absolute folder is refused with `-32602`.

### Reading a file

A client reads a file on the runner's computer, such as one a session's agent wrote, only when a person chooses to, such as with Save As… or Load Image. The transcript's web view never asks for one (§10 of the plan). The bytes come in chunks the client asks for, as attachments upload them in reverse (§11).

1. `files/read` with `sessionId` and `path`, an absolute path, answers with a `readId`, the file's `name`, `mimeType`, and `size` in bytes, and the `chunkSize` to ask for, at most 1 MiB. It reads any regular file the runner's user can read, since a paired device can already run commands through the harness (§8 of the plan). A path that can't be read is refused with `fileUnreadable` (1031) and `data.reason`: `missing`, `folder`, `notAFile` for anything else that isn't a regular file, such as a socket or a device, or `denied`. A `path` that isn't absolute is refused with `-32602`, and a session whose line doesn't exist with `notFound`.
2. `files/readChunk` with `readId` and `offset` answers with `data`, the `chunkSize` bytes from `offset`, or the rest of the file. A client can ask for chunks in any order, and for one again, until the chunk holding the last byte is sent. Then the read ends, and its ID gets `notFound` with `data.kind` `read`. A file that shrank since `files/read` is refused with `fileUnreadable` and `data.reason` `changed`, and the read ends. Bytes added since are left out.

- **`mimeType`** comes from the file's extension, or from its first bytes when the extension says nothing, and is `application/octet-stream` when neither does.
- **A read belongs to the runner, not the connection,** so a download continues after a reconnect. One nobody asks a chunk of for 5 minutes ends, so a client that stops reading doesn't have to say so. An empty file's read ends at once, since there's nothing to ask for. The runner keeps at most 64 reads, ending the one asked of least recently when another starts.
- **The runner logs** each read and refusal with its size or reason, and never the file's path or name.

## 8. The session list

A session in a list is a summary:

```json
{
  "sessionId": "claude:4f9d2c1e-0000-4000-8000-000000000001",
  "lineId": "claude",
  "projectId": "p_3",
  "cwd": "/Users/example/Scratch/notes-app",
  "title": "Add a README",
  "updatedAt": "2026-12-11T14:58:00Z",
  "state": "idle",
  "turnStartedAt": null,
  "stopReason": "end_turn",
  "error": null,
  "folderId": "f_1",
  "pinned": false,
  "unread": true,
  "archived": false,
  "imported": false
}
```

`state` is the session's state (§9), `background` is what the agent started that goes on after its turn, as `session/state` carries it, left out when there's none, `turnStartedAt` is when the turn under way started, as `session/state` carries it, or `null` between turns, `stopReason` is how its last turn ended, if it's ended one since it was opened, `error` is `{"code", "message"}` when that turn failed instead, as `session/state` carries it, and `title` is the harness's title (§6 of the plan). `folderId` is `null` outside a folder. An imported session (below) has `imported` `true` and `importedFrom`, the name of where it came from for a person, such as `Amp`, which is left out otherwise.

**Read state and archive are Trestle's own,** kept on the runner so every device sees the same (§6 of the plan):

- **`unread`** is `true` when the session's last turn ended after a person last read it, or a person marked it unread. A turn a terminal ran counts. A session is read while a connection that said a person is at it (§3) follows it reading it (§9), and up to when the last such connection stops following it or reading it. Opening it from such a connection without `after` (§9) reads it and clears a mark, while reconnecting with `after` leaves the mark, so a session marked unread stays so until someone opens it again. Sessions whose last turn ended before the runner first kept read state count as read. A session's `updatedAt` can move a moment after its turn ends, so the runner allows 10 seconds.
- **`archived`** is `true` once a person archives the session, until anything new happens in it, such as a turn, in Trestle or a terminal, which unarchives it. The same 10 seconds apply, so `updatedAt` moving a moment after archiving doesn't unarchive it.

- **`sessions/list`** takes optional `projectId`, `lineId`, `folderId`, `state`, `archived`, and a `cursor` from an earlier answer, and answers with `sessions`, newest first, and `nextCursor`, which is `null` on the last page. Without `archived`, it lists archived sessions and the rest alike.
- **With `"subscribe": true`,** the runner also sends `sessions/changed` to this connection from then on, with summaries that changed in `changed` and session IDs that went away in `removed`, for every session, whatever the filters were. The runner sends at most one a second per connection, merging what changed in between, so a streaming reply doesn't send one per chunk.
- **`sessions/search`** finds sessions by what was said in them (below).
- **Folders** are Trestle's own, for organizing sessions (§6 of the plan). `sessionFolders/list` answers with `folders`, each `{"folderId", "name"}`. `sessionFolders/save` with `name`, and `folderId` to rename one, answers with `folder`. `sessionFolders/delete` with `folderId` deletes the folder, and its sessions go back to no folder.
- **`session/organize`** with `sessionId` and any of `folderId` (`null` for none), `pinned`, `read`, and `archived` changes where the session shows. `read: true` marks it read, clearing a mark, without opening it, and `read: false` marks it unread until someone opens it again.

### Search

The runner keeps a full-text index of its sessions in its store, holding the text of each user and agent message and nothing else, such as tool calls, thoughts, or attachments. It reads each session for the index through the line without opening it, from where its last read ended, such as with the Claude adapter's `_session/read`, so building the index never starts the harness. A session the runner has open in its line is indexed from what the runner holds of it at the end of each turn. The index is built in the background when the runner first starts, and kept up to date as sessions change, within about a minute for a change a terminal makes. A line that can't read a session without opening it (§6) has its sessions indexed only while the runner has them open.

`sessions/search` takes:

- **`query`,** the text to find. Every word has to appear in one message, in any order, ignoring case and accents. Words in double quotes have to appear together, as a phrase. The last word also matches the start of a longer word, so results can follow typing. A query that's empty is refused with `-32602`, and one with no letters or digits finds nothing.
- **Filters,** each optional: `projectId`, `lineId`, `folderId`, and `state`, as `sessions/list` takes them, and `since` and `until`, times a session's `updatedAt` has to be at or after, and before. A client turns a day or a range of days into times in its own time zone.
- **`cursor`,** from an earlier answer.

It answers with `hits`, one for each session with a matching message, best match first, at most 50 at a time; `nextCursor`, which is `null` on the last page; and `indexing`, which is `true` while the runner is reading sessions into the index, so a session that changed a moment ago may be missing.

```json
{
  "session": { "sessionId": "claude:4f9d…", "…": "a summary" },
  "messageId": "m_1",
  "role": "user",
  "snippet": [{"text": "Write a "}, {"text": "README", "match": true}, {"text": " that says how to run the app."}]
}
```

- **`messageId`** is the ACP `messageId` of the session's best matching message, so a client can open the session at it, or `null` when the line gave the message none, such as a prompt the runner echoed (§9). `role` is `user` or `agent`.
- **`snippet`** is the matching part of that message, up to about 24 words, in parts, with `"match": true` on each part that matched, so a client highlights them without parsing any markup. It starts or ends with `…` where the message goes on.

### Imported sessions

`trestle import` brings in sessions from a harness Trestle has no line for, such as Amp, to read and search (§14 of the plan). Nothing else keeps them for Trestle, so the runner keeps their content in its store, as the ACP updates it was given, and sends them as it sends any session's.

- **An imported session is only read.** It's listed, searched, opened, followed, organized, and deleted as any other, and its state is always `closed`. `session/prompt`, `cancel`, `setMode`, `setOption`, `setTitle`, and `takeOver` are refused with `-32602`. `session/delete` deletes the runner's copy, and nothing where it came from.
- **Its `sessionId`** is `imported-<source>:<the source's ID>`, such as `imported-amp:T-0123`, and its `lineId` is `imported-<source>`, which `lines/list` never has. No line's ID starts with `imported-`.
- **It's unread** only once a person marks it so, since no turn of it ends here.

An importer runs on the runner's own computer, so only a client on the Unix socket can send these, and any other is refused with `-32600`:

1. `imports/list` with `source`, such as `amp`, answers with `imports`, each `{"sourceId", "revision", "deleted"}`, so an importer sends only what's new or changed. `revision` is the importer's own, compared only by it. `deleted` is `true` for one a person deleted here, which an importer leaves alone.
2. `import/start` with `source`, in lowercase letters, digits, and `-`, `sourceName`, `sourceId`, `revision`, `title`, `cwd`, an absolute path or empty, and `updatedAt` answers with an `importId`.
3. `import/append` with `importId` and `updates`, ACP updates as `session/event` carries them, adds them after those it has, and answers `{}`. An update is never checked beyond having a `sessionUpdate`.
4. `import/finish` with `importId`, and `archived` to archive the session, answers with the `session`. What was sent becomes the whole of the session, in place of what an earlier import gave it, and its followers get `session/reset` with the reason `rewritten`.

Nothing shows until `import/finish`. An import whose connection closes first is dropped. At most 16 are under way at once.

## 9. A session

### States

| State | Meaning |
| --- | --- |
| `closed` | The runner doesn't have it open in its line. Opening it loads it. |
| `idle` | Open, between turns. |
| `running` | A turn is under way. |
| `waitingOnPerson` | A turn is waiting on at least one permission request or form (§10). |
| `heldByTerminal` | A terminal has it open, so Trestle follows it without sending (§6 of the plan). |

A session can be followed while `closed` or `heldByTerminal`. The runner then reads the stored session through the line, such as the Claude adapter's `_session/read`, without opening it in the line, so a terminal can still resume it safely.

`session/state` carries the state to every connection following the session, as `{"sessionId", "state"}` with:

- `stopReason`, ACP's reason, when a turn has just ended, such as `end_turn` or `cancelled`
- `error`, `{"code", "message"}`, when the turn failed instead
- `turnStartedAt`, while `running` or `waitingOnPerson`, when the turn started by the runner's clock, so every client shows the same time for it whenever it opens the session. It stays the same while the turn waits on a person and goes on. A client whose clock is behind shows no less than zero.
- `canTakeOver`, while `heldByTerminal`, once the terminal's turn has ended
- `queued`, how many prompts wait for the turn to end (Sending, below), whenever any do. A `session/state` with the same state comes each time one is queued.
- `background`, whenever the agent has started something that goes on after its turn and will wake it, such as a command it ran in the background, as `[{"name", "taskType"}]` in the order they started. `taskType` is the Claude adapter's, such as `shell`, `monitor`, or `workflow`, and `turn` while the agent works on a turn it started itself, which the runner doesn't count as `running`, since no prompt started it. A `session/state` with the same state comes each time the list changes, and one without `background` once it's empty. The runner keeps a session with background work open in its line, since closing it would stop the work.

**How the runner tells that a terminal has a session.** The Claude adapter guards against two writers: it refuses to load, resume, or prompt a session that another live Claude Code process holds, with ACP's `-32600` and `data.reason` `thread_active_writer`. When the runner's own `session/load` gets that refusal, the session is `heldByTerminal`. In the session list, a session the runner doesn't have open is `heldByTerminal` when the adapter's session index reports it `running` or `requires_action`, and `closed` otherwise, since the index reports a session a terminal holds between turns as `idle`, the same as one nobody holds.

While it follows a `heldByTerminal` session, the runner polls the adapter every 2 seconds, reading what the terminal added and the session's state, and sets `canTakeOver` once the state is no longer `running` or `requires_action`. The adapter can't tell the runner whether the terminal is still open, so `session/takeOver` can still be refused with `heldByTerminal` until you quit Claude in the terminal.

### Opening and following

`session/new` with `lineId` and `cwd` starts a session, and `session/open` with `sessionId` opens one. Both answer the same way, and the connection then follows the session until it sends `session/unfollow` or disconnects.

`session/open` with `"reading": false` follows a session without reading it (§8), for a follower that keeps up with a session while no person looks at it, such as a tab behind another. Opening that way never clears a mark as unread. `reading` is `true` when left out. `session/setReading` with `sessionId` and `reading` changes it for a session the connection already follows, and answers `{}`. Starting to read reads the session and clears a mark, as opening it does, and stopping reads it up to then, as unfollowing does. A session the connection doesn't follow is refused with `-32602`.

`session/open` with `"readOnly": true` follows a session without opening it in the line, as above, for viewing a past session or `trestle show`. It needs the line's `read` capability (§6), and leaves a `closed` session closed. A session that's already open is simply followed. To send to it, a client opens it again without `readOnly`.

```json
{"jsonrpc": "2.0", "id": 4, "result": {
  "session": { "sessionId": "claude:4f9d…", "state": "idle", "…": "a summary, as in §8" },
  "replay": "full",
  "acp": {"modes": {"currentModeId": "default", "availableModes": [ ]}}
}}
```

- **`acp`** is the ACP response to `session/new`, `session/load`, or `session/resume` without its `sessionId`: the modes, models, and config options when the line offers them, with the current mode and each option's current value as they are now, since a line may not announce a change made on request. Their later changes come as events.
- **Then the session's content follows,** as `session/event` notifications, then `session/caughtUp`. After that, events are live. Permission requests and forms come in the same stream (§10).

```json
{"jsonrpc": "2.0", "method": "session/event", "params": {
  "sessionId": "claude:4f9d…",
  "position": "s7:42",
  "update": {"sessionUpdate": "agent_message_chunk", "messageId": "m_9", "content": {"type": "text", "text": "Done."}}
}}
```

- **`update`** is ACP's `SessionUpdate`, exactly as the line sent it: messages, thoughts, tool calls with their diffs and output, plans, modes, config options, commands, usage, notices, compactions, and subagents.
- **`subagent`** is present when the update belongs to one of the session's subagents, holding that subagent's ACP session ID, which comes from an earlier `subagent_update`, or from `subagent_spawned`'s `subagentSessionId`, which the Claude adapter sends instead, with `subagent_state_update` for its state, to a client it takes for JetBrains Air, as it takes the runner.
- **Images** in ACP content, such as a screenshot a tool read, arrive as base64 `data` with a `mimeType`, and clients draw them from those bytes without loading anything. The Claude adapter sends a tool result's images inside `tool_call_update`'s `content` as `{"type": "content", "content": {"type": "image", …}}`, and the same on `session/load` and `_session/read`. An image with only a `uri` isn't fetched. A Markdown image in a reply is loaded only after a person chooses to (§10 of the plan).
- **Unknown content** is drawn, never dropped: an update whose `sessionUpdate` a client doesn't know, or a content block whose `type` it doesn't know, shows as a plain element naming the kind, with its JSON in a code block, rendered as Markdown (§5 of the plan). A field a client doesn't know, such as an unknown key in `_meta`, is ignored.
- **The runner echoes each prompt** as ACP `user_message_chunk` events, since ACP v1 doesn't report a prompt to the client that sent it, and every other device following needs to see it. Each prompt's echo has a `messageId` of its own, so two prompts with nothing between them, such as a steer the harness dropped when its turn was cancelled (Sending, below), show as two messages.
- **An update too large to send** in one message (§2), such as a huge tool output, comes as an event whose `update` is `{"sessionUpdate": "_trestle_too_large", "kind": "<its sessionUpdate>", "size": <bytes>}`, which clients show as content too large to show.

### In pieces

With the feature `pieces` (§3), a client can open a session at its end and ask for the rest, so a long session shows at once on a slow connection. Without it on both sides, none of this applies, and a session arrives whole with its images in it.

- **`session/open` with `tail`,** a size in bytes, sends only about that much of the end of the session when it sends the session in full. The answer then has:
  - **`earlier`:** the position of the first event sent, when events come before it, and `null` when none do.
  - **`earlierSize`:** how many bytes the events before that take, counted as `tail` is, so a client can show about how much of the session is above. A runner older than this field leaves it out.
  - **`standing`:** notifications from before that position that still hold, as `[{"method", "params"}]` in order: the latest `available_commands_update`, `usage_update`, and `prompt_suggestions_update`, and each permission request and form still waiting. They're for the client's own interface, not the transcript, where they come again with their piece.
- **`session/reset`** to a client that opened with `tail` sends about that much of the end too, with the same `earlier`, `earlierSize`, and `standing`.
- **`session/earlier`** with `sessionId`, `before`, and `limit` in bytes answers with the events just before the position `before`, as `{"events": [{"method", "params"}], "earlier"}`, oldest first, with `earlier` and `earlierSize` as above. `after`, when given, is the position of an event the client has, and the answer stops at it: it holds only events after it, with `earlier` `null` once it has reached it, and `earlierSize` counting only those left after it.
- **`session/part`** with `sessionId`, `before`, `limit`, and `messageId` answers with the events around that message, which may be any before the position `before`, such as for a search result. Without `messageId`, it answers with the start of the session. The answer is as for `session/earlier`, with `reachesBefore`, `true` when nothing lies between its last event and `before`. The client fills in what does with `session/earlier` and `after`. A message that isn't before `before` is refused with `notFound` and `data.kind` `message`.
- **Sizes** count what's sent, so not the images left out, and the runner treats anything over 1 MiB as 1 MiB. A piece never holds part of a message: it grows to take in the start of one. It always holds at least one event, when there is one. Everything else with several events, such as a tool call, can start in one piece and be updated in a later one, so a client that gets an update without its start keeps it until the start arrives.
- **A position the runner no longer has,** such as after `session/reset`, is refused with `notFound` and `data.kind` `position`. Only a connection following the session can ask, and any other is refused with `-32602`.
- **Images are left out** of every event sent to a client with the feature, live ones included. An image's `data` is `""`, and its `_meta.trestle` says what to show in its place: `imageId`, `size` in bytes, and `width` and `height` in pixels when the runner can read them from the image.
- **`session/image`** with `sessionId`, `imageId`, `offset`, and `limit` in bytes answers with `data`, the image's bytes from `offset`, and `size`, all of its bytes. An image the runner no longer has is refused with `notFound` and `data.kind` `image`.

A client asks for one piece or part of an image at a time on a connection, so anything else it sends waits behind one at most.

### What the runner advertises to the line

ACP sends some updates only to a client that advertised them, so the runner's `initialize` advertises everything the apps draw: `elicitation` with `form` and `url`, `plan`, `subagents`, `session.notices`, `session.compaction`, `session.cursors` for reading stored sessions, and `session.promptSuggestions`, for ACP's `prompt_suggestions_update` with the prompt the harness predicts you'll send next, which clients offer in the prompt box. It also declares three of the Claude adapter's extensions in `_meta.jetbrains.air`, which other agents ignore: `sessionIndex`, for each session's state in the session list, `sessionWriterGuard`, so the adapter refuses a session a terminal holds instead of letting two programs write it (§9, States), and `asyncTasks`, for the `async_task_spawned`, `async_task_progress`, and `async_task_state_update` updates from which the runner keeps a session's `background` (§9, States). Declaring any of them makes the adapter treat the runner as JetBrains Air, which shapes tool calls its way, so the apps draw them as Air gets them. It never advertises `fs`, `terminal`, or `auth.terminal`, so the harness uses its own tools and the runner logs a line in through its manifest (§6). Supporting a new ACP feature of this kind means adding it here and to the runner.

### Positions and reconnecting

Every event carries a `position`, and `session/caughtUp` carries the last one, or `null` when there are no events.

- **Positions never repeat** within a session, across reopening, resets, and restarts of the runner: the runner starts each stream with a random part of the position, so a position from before a restart can't match a new stream.
- **While a session is followed,** the runner holds its events in memory, from when it opened, so it can send any of them again, up to 64 MiB of them per session. Past it, the runner drops the oldest, so a full replay of a very long session starts partway through, and the harness still has all of it. It frees them when nobody follows the session and it's closed (§6 of the plan), and never writes them to disk, since the transcript is the harness's.
- **A client that reconnects** sends `session/open` with `after`, the last position it has. When the runner still has that position and every event after it, it answers `"replay": "resumed"` and sends only those events. Otherwise, such as after the runner restarted or the session was closed, it answers `"replay": "full"` and sends the whole session, or its end with `tail`, and the client throws away what it had. To a client that opens with `tail`, the runner also answers `full` when what it missed is over 1 MiB.
- **A client that falls behind,** with more than 1 MiB waiting to be sent to it, stops getting live notifications about its sessions, so the runner never waits for it or holds them for it. Once it has taken what was waiting, it gets what it missed, or `session/reset` with the reason `fellBehind` when the runner no longer has that or, for a client that opened with `tail`, when it's over 1 MiB. Then it gets the session's `session/state` as it is now.
- **`session/reset`** tells every follower to throw away the session's content, because the runner is sending it again from the start, then `session/caughtUp`. It carries the session's summary in `session` and its ACP state in `acp`, as `session/open` answers. `reason` says why: `takenOver`, `fellBehind` (above), `lineRestarted` after the line crashed and the runner loaded the session again, or `rewritten` when the transcript changed under it, such as a compaction while a terminal held it.

### Sending

- **`session/prompt`** with `sessionId`, `prompt` (ACP content blocks), and an `idempotencyKey` answers `{}` once the line has the prompt. The turn's progress comes as events and `session/state`. The key is the runner's own, since ACP v1 has none: it's unique to the session, the runner keeps it in its store for 24 hours, across restarts, and checks it before anything else. A prompt sent again with a key it has seen, such as after a dropped connection, answers `{}` again and isn't sent to the line, even while its own turn is running. The prompt can hold only the content the line's ACP prompt capabilities allow, and attachments as §11 says.
- **A person's prompt goes into the turn under way** when the line offers `steer` (§6). A session that's `running` or `waitingOnPerson` sends a prompt from a connection where a person can answer, one that said `"interactive": true` in `hello` and isn't a runner acting as a device (§5), into the turn through the adapter's `_session/steering`, and answers `{}` once the line has it. Its echo comes then, so it shows where it went in. The harness reads it at its next step, or once a waiting permission request or form is answered. The turn stays one turn: the session stays `running` or `waitingOnPerson` until the line answers the prompt that started the turn, and that answer's stop reason or error ends it. A prompt that reaches the line just as the turn ends goes next as a turn of its own, ahead of any queued, and answers `{"queued": true}` if the runner hasn't seen the turn end yet.
- **Any other prompt sent while a session is `running` or `waitingOnPerson` queues,** answering `{"queued": true}` at once, and the runner sends it to the line once the turn ends, however it ends, after any queued before it. That's an agent's prompt, such as another session's report, so it never lands in the middle of this session's work, a prompt for a line without `steer`, and any prompt sent after `session/cancel` until the turn it stopped ends. Its echo comes when it's sent. At most 16 wait at once, and past that the runner refuses with `sessionBusy` (1011). Queued prompts are kept only in memory, and are dropped, and logged, when the session leaves its line before they're sent, such as when the line crashes or the session is deleted.
- **A session that's `heldByTerminal`** refuses `session/prompt`, `cancel`, `setMode`, `setOption`, `setTitle`, and `delete` with `heldByTerminal` (1012). It still takes `session/open`, `unfollow`, `organize`, and `takeOver`. `session/takeOver` takes it once `canTakeOver` is true: the runner opens it in its line, sends `session/reset`, and it's `idle`.
- **`session/cancel`** ends the current turn. Any waiting permission request is answered with ACP's `cancelled` outcome, and resolved for every follower. A prompt that went into the turn and that the harness hasn't read yet ends with it: the Claude adapter drops it from Claude Code's queue, so it's never sent, though its echo stays until the session is loaded again. Prompts queued behind the turn stay queued, since each is a request someone made, such as another session's report.
- **`session/setMode`** with `modeId`, and **`session/setOption`** with `configId` and `value`, change the session's options through ACP's `session/set_mode` and `session/set_config_option`. Lowering oversight needs a person (§5). Every connection following the session, the one that asked included, gets the change as a `session/event` with ACP's `current_mode_update`, or `config_option_update` with every option as it is now, whether or not the line announces it.
- **The runner keeps a session's mode and options,** such as its model and effort, when it starts, whenever they change, after each turn, and when it closes the session, since Claude Code keeps no effort with a session, and the Claude adapter loads one with the model Claude Code's settings name, whatever model it had. A session that isn't open in its line answers `session/open` with them in `acp`, on the line's last offer, and loading it sets back any the line came back without, in the order the line lists them. The mode, and any option that changes oversight, are left alone when the session changed well after they were kept, such as in a terminal, which may have given it more oversight. The rest are set back all the same.
- **`session/setTitle`** with `title` sets the harness's title through ACP's `session/set_title` when the line offers it, so it shows in `claude --resume` too, and Trestle's own title when it doesn't.
- **`session/delete`** deletes it in the harness through ACP's `session/delete`, with its attachments. The client asks for confirmation first. Followers get `session/state` with `closed` and `"deleted": true`, and stop following it, and subscribers get it in `removed`.

An error the line returns for a request it handled, such as an ACP `-32602` for a title it rejects, comes back as `lineError` (1040), with ACP's error in `data.acp`.

## 10. Permission requests and forms

When a line asks for permission, every connection following the session gets it, and the first answer wins (§6 of the plan).

```json
{"jsonrpc": "2.0", "method": "permission/requested", "params": {
  "sessionId": "claude:4f9d…",
  "position": "s9:43",
  "permissionId": "pr_5",
  "request": {"toolCall": {"toolCallId": "tc_3", "title": "rm -rf build", "kind": "execute"}, "options": [
    {"optionId": "allow", "name": "Allow", "kind": "allow_once"},
    {"optionId": "reject", "name": "Reject", "kind": "reject_once"}
  ]}
}}
```

- **Requests and their answers are part of the session's stream.** `permission/requested`, `permission/resolved`, `form/requested`, and `form/resolved` carry a `position` like events, and the runner holds and replays them with the events (§9), so the transcript keeps its record of each request and how it was answered. The harness doesn't store these, so after the runner restarts, a full replay has the tool calls but not the requests.
- **The requests a client shows as waiting** are those its replay leaves unresolved, so opening a session again replaces the set it had. When the line crashes or the session closes, every waiting request is resolved as cancelled.
- **`subagent`** is present when a subagent asked, holding its ACP session ID, as on events (§9).
- **`request`** is ACP's `session/request_permission` parameters without `sessionId`. Clients show the tool call's commands and paths in full, and treat its `title` and the options' names as the agent's words (ACP's security rules).
- **`permission/answer`** with `permissionId`, `outcome` (ACP's `RequestPermissionOutcome`), and `"byPerson": true` answers it, and needs a person (§5). An `optionId` the request didn't offer is refused with `-32602`.
- **`permission/resolved`** goes to every follower once it's answered, with the `outcome` and `answeredBy`, `{"name"}` naming the device, or `null` when it was cancelled. A later answer gets `alreadyAnswered` (1013), with the same `answeredBy` in `data`.
- **Forms** are ACP's elicitation and work the same way: `form/requested` with a `formId` and `request`, the `elicitation/create` parameters without `sessionId`; `form/answer` with `formId`, `response` (ACP's `{"action", "content"}`), and `"byPerson": true`; and `form/resolved` with the `response` and `answeredBy`. For a URL form, a client shows the whole URL and opens it in the browser only after the person agrees.
- **A form outside any session,** such as an MCP server's login, has `lineId` in place of `sessionId` and no `position`, and goes to every signed-in connection that said `"interactive": true`. ACP's `elicitation/complete` for a URL form arrives as `form/resolved` with `"completed": true` and no `response`.
- **`lineForms/list`** answers with `forms`, the forms outside any session still waiting, oldest first, each as `form/requested` carried it, so a client that connects after one was asked, such as an iPhone opened from its push (§12), can answer it. A connection that didn't say `"interactive": true` gets none.

## 11. Attachments

Every attachment is uploaded, even on the runner's own computer (§9 of the plan).

1. `attachment/start` with `sessionId`, `name`, `mimeType`, `size` in bytes, and `sha256` (base64) answers with an `attachmentId` and the `chunkSize` to send, at most 1 MiB. A file over the runner's limit is refused with `attachmentRejected` (1030) and `data.reason` `tooLarge`.
2. `attachment/append` with `attachmentId`, `offset`, and `data` sends each chunk, in order. `offset` has to equal the bytes received so far, and each chunk is at most `chunkSize`. Anything else is refused with `-32602`.
3. `attachment/finish` checks the size and checksum, refusing with `attachmentRejected` and `data.reason` `mismatch` and throwing the upload away, and answers with `attachment`, `{"attachmentId", "name", "mimeType", "size"}`.

- **`name` is for display only.** The runner names the file it saves itself, from the attachment ID and the name with every path separator and leading dot removed, so a name like `../../.claude/settings.json` can't write anywhere but the session's folder.
- **An attachment belongs to its session.** A prompt to another session that names it gets `notFound` (1010).
- **An upload not finished within an hour** is thrown away, and its ID gets `notFound`.

The prompt names it with an ACP resource link, `{"type": "resource_link", "uri": "trestle-attachment:<attachmentId>", "name": "…"}`. Before sending the prompt to the line, the runner replaces it with what the line gets, and the echoed prompt shows that:

- **An image** of PNG, JPEG, GIF, or WebP, up to 5 MiB, becomes ACP image content when the line's prompt capabilities take images.
- **A text file** up to 256 KiB, in UTF-8, becomes ACP embedded-resource content with its `text`, when the line takes embedded context. CSV and tab-separated files are left out, since the agent analyzes data with its own tools.
- **Anything else** becomes a resource link to the file saved in the session's folder, `{"type": "resource_link", "uri": "file://…", "name", "mimeType", "size"}`, which the agent opens with its own tools.

The harness keeps an image or text sent in the prompt in its transcript, as Claude does, so once the line has the prompt, the runner deletes its own copy. A saved file stays until its session is deleted, or until it's cleared:

- **`attachments/usage`** answers with `files`, how many the runner keeps, and `bytes`, their size.
- **`attachments/clear`** with `before`, a time, deletes every file saved before it, and answers as `attachments/usage` does. A prompt sent later that links a cleared file still names its path, and the agent finds nothing there.

## 12. Devices and pairing

### Devices

A device is `{"deviceId", "name", "kind", "platform", "pairedAt", "lastSeenAt", "current", "app"}`, with `kind` `app`, `cli`, or `runner`, `current` true for the device on this connection, and `app` the build it last signed in with, as it reported it (§4), left out when it reported none. `devices/list` answers with `devices`, and `devices/revoke` with `deviceId` revokes one at once (§4).

### Pairing

1. **A paired client opens a window** with `pairing/open`, which needs a person and proof they're there (§5). It answers with a `pairingId`, the `code`, and `expiresAt`, five minutes later. While the runner listens on no network address (§6), it refuses with `-32602`, since the code would carry nowhere to connect. The client shows the code as a QR code and as text to copy. With `"forRunner": true`, the window pairs another runner (below), and is refused with `-32602` unless `allowRunners` is on (§6). A device that pairs through it is a runner (§5), whatever `device.kind` says, and one that pairs through any other window never is: its `device.kind` has to be `app` or `cli`, and anything else is refused with `-32602`.
2. **The code** is `trestle-pair-1.` and then base64url without padding of a JSON object: the runner's `name`, its `addresses` (each `host:port`), its `keyHash`, the one-time `token`, and `expiresAt`. There's no short code to type, since that would mean trusting the network for the key.
3. **The new device connects** to one of the addresses, checks the runner's key against `keyHash` before sending anything, sends `hello`, then `pairing/pair` with the `token`, its `device` (`name`, `kind`, and `platform`), its `publicKey`, and its `presenceKey` when it has one. It answers with the new `deviceId` and `runner`, `{"name"}`, and the device then signs in (§4).
4. **The opener gets `pairing/completed`** with the `pairingId` and the new device. The window closes once used, when it expires, or with `pairing/close`.

A token that's wrong, used, or expired, or a `pairing/pair` with no window open, gets `pairingRefused` (1005), and counts toward the rate limit (§4).

### Notifications

A device is told when a session needs a person or finishes (§12 of the plan). The runner keeps each device's choice of which to get, for every client alike. An iPhone or iPad gets them through Apple's push service, sent by the runner itself. A client that shows its own while it runs, as on the Mac and Linux, follows the same choice, from `sessions/changed`.

```json
{"notifications": {"needsYou": true, "finished": true, "buildExpiry": true}, "push": {"keyId": "ABC123DEFG", "registered": true}}
```

- **`notifications/get`** answers with the choices of the device on this connection, and what the runner has for pushing to it. `needsYou` is for a permission request or a form, `finished` for a turn that ended or failed, and `buildExpiry` for a build of the app that's about to expire (below). Each is `true` until changed. `push.keyId` is the ID of the runner's key for Apple's push service, or `null` without one, and `push.registered` is whether this device has registered a push token. On the Unix socket, the choices are those of the apps on the runner's own computer, which share one set.
- **`notifications/update`** with any of `needsYou`, `finished`, and `buildExpiry` changes them for this device, and answers as `notifications/get` does.
- **`notifications/register`** with `token`, the device's push token in hexadecimal, `environment`, `production` or `sandbox`, and `topic`, the app's bundle ID, has the runner push to this device. The app sends it each time it connects, since Apple can change the token. A token belongs to one device at a time, so one registered again under a new pairing leaves the old one. Only a device signed in over TLS registers, and the Unix socket is refused with `-32600`. The runner forgets the token when the device is revoked or Apple says it no longer works.
- **`notifications/setKey`** with `keyId`, `teamId`, and `key`, the text of the `.p8` file Apple gives for an APNs key, gives the runner its key, replacing any it had, and answers as `notifications/get` does. The runner keeps it where §8 of the plan keeps keys, and never sends it back. A key that isn't a P-256 private key, or an ID that isn't 10 capital letters and digits, is refused with `-32602`. **`notifications/removeKey`** forgets it. A runner acting as a device is refused both (§5).
- **`notifications/test`** pushes a test notification to this device, whatever its choices, and answers `{}` once Apple has accepted it. It fails with `pushFailed` (1060) and `data.reason`: `noKey`, `notRegistered`, `unreachable`, or `rejected`, with Apple's own reason in `data.apple`, such as `InvalidProviderToken` for a key that doesn't match its IDs.
- **`notifications/setAtComputer`** with `atComputer`, `true` or `false`, says whether a person is at the computer this connection comes from, where the app shows notifications of its own. The runner answers `{}`. An app on a Mac or Linux sends it each time it connects and whenever it changes: `true` while someone has used the keyboard or mouse in the last 2 minutes, in any app, and `false` otherwise, or as soon as the app can tell the screen is locked. A person can turn this off on a computer, such as one that agents drive and nobody works at, and its app then always sends `false`. It sends nothing else about what the person does. A connection that hasn't sent it, or has ended, has nobody there. An iPhone or iPad doesn't send it, since the pushes go to it. A connection that said `"interactive": false` is refused with `needsPerson` (1004), as is a runner acting as a device (§5). An older runner answers `-32601`, and the app carries on without it. The TUI sends it too, with `"terminal": true`: `true` while someone has used it in the last 2 minutes, and `false` otherwise.
- **`notifications/shouldShow`** asks whether to show an alert of the client's own, just before it does, so a person using an app and the TUI, on one computer or over SSH, is told once. It takes `kind`, `needsYou` or `finished`, the `sessionId`, left out for a form outside any session, and `"terminal": true` from the TUI. The runner answers `{"show": true}` or `false`. A client that gets no answer, such as from an older runner, shows it.

**Who shows an alert.** Of an app and a terminal, the one someone was at last, by `notifications/setAtComputer`, and the app when someone is at both, since typing in a terminal on the app's computer is using that computer. When nobody has been at either since the runner started, the terminal does. Of several terminals, the one used last does. A device that turned that kind off doesn't count, and is told `false`. An app is also told `false` while someone at a terminal is reading the session there. Between apps on several computers nothing is decided, and each shows it.

**When the runner pushes.** Someone at a computer sees the app's own notification there, so the runner holds a push back while any connection says someone is (`notifications/setAtComputer`), and for 30 seconds after the last one stops saying so, since an app that restarts looks the same.

- **A session that needs a person** is pushed at once when nobody is at a computer. While someone is, or while a person is reading the session (§8), the runner waits 30 seconds and pushes if the request is still unanswered, since a window left open doesn't mean anyone is at it.
- **A session that finished** is pushed after 30 seconds, or once nobody is at a computer if that's later. It isn't pushed if by then someone has read it on any device, it has been archived or deleted, or another turn has started. One that a person is reading (§8) when it finishes isn't pushed.

A runner that restarts keeps the pushes it held back for sessions that finished, and waits a minute for apps to connect again before it goes on. One held for a session that needed a person is dropped, since the request ended with the runner. A turn someone cancelled isn't pushed, nor one with a prompt waiting behind it.

**What a push holds.** The session's title, the runner's name, a word or two such as "Needs you" or "Finished", and in `trestle` the `deviceId` this runner gave the device, the `sessionId`, and `kind`, `needsYou`, `finished`, `buildExpiry`, or `test`. Nothing else from the session goes to Apple. A session's newest push replaces the one before it.

**A form outside any session** (§10) is pushed as a session that needs a person is, with `kind` `needsYou`, to each device that wants `needsYou`, after the same 30 seconds and only if it's still unanswered, since it goes to every app that's open. Its title is the line's name, and `trestle` holds `lineId` and `formId` in place of `sessionId`. Nothing of the form itself goes to Apple.

**Warning before a build expires.** While `buildExpiryWarnings` is on (§6), the runner looks each hour, and whenever a device reports its build, for builds that paired devices last signed in with and that expire. It warns 14 days before a build expires and 3 days before, once each per build, however many devices run it, by pushing to every device that wants `buildExpiry`. A build first reported with under 3 days left gets only the last warning, and an expired one gets none. Once no device signs in with a build, its warnings are forgotten, so a device that signs in with it again is warned again. Without a push key, or with no device that wants one, a warning waits until there is. The push says how many days are left and names the build, and the devices running it when they aren't the one it's sent to. Its `kind` is `buildExpiry`, and `build` is the build's `build` when the device it's sent to runs that build. A build's newer warning replaces the older one.

### Runners driving each other

A runner can pair with another runner as a device, so programs on its computer, such as a session's agent, drive the other runner's sessions through it without a device key of their own (§13 of the plan). Each direction is its own pairing, turned on by `allowRunners` on the runner being driven.

1. **On the runner to be driven,** a person turns `allowRunners` on (§6) and opens a window with `"forRunner": true` (Pairing, above).
2. **On the runner that drives it,** a client sends `runners/pair` with the `code`. The runner pairs as above, with its own name, `kind` `runner`, and no presence key, keeps its device key where §8 of the plan keeps keys, and signs in once to check it. It answers with `runner`, as `runners/list` gives it. Pairing again with a runner, or with another of the same name, replaces it. The other runner's refusals come back as they are, such as `pairingRefused` for a used code, and `-32602` for a code from a window that isn't for a runner.
3. **`runners/list`** answers with `runners`, each `{"name", "addresses", "pairedAt"}`. **`runners/forget`** with `name` forgets one and its key. The other runner lists this one as a device until it's revoked there.
4. **`runners/relay`** with `name` connects to that runner over TLS, signs in as this runner's device, and answers with `runner`, `{"name", "version", "keyHash"}`, as the other runner names itself, with the `keyHash` this runner pinned. From then on, every message the client sends on this connection goes to the other runner unchanged, and every message the other runner sends comes back unchanged, so the client speaks to the other runner as if it had connected there, without a second `hello`. The relaying runner keeps that connection alive and signed in with requests of its own, whose IDs are strings starting with `relay-` and whose answers it keeps, so a client never uses such IDs on a relayed connection. When either side closes, the relay closes the other.

- **These four answer only on the Unix socket,** and are refused over TLS with `-32600`, so a paired device can't reach through this runner to the runners it paired with.
- **Names match ignoring case.** An unknown name gets `notFound` with `data.kind` `runner`.
- **`runnerUnreachable` (1050)** answers `runners/pair` or `runners/relay` when the other runner doesn't answer at any of its addresses, answers with a key other than the one in the code or the pairing, or refuses to sign this runner in, such as after revoking it or turning `allowRunners` off, with `data.reason` `unreachable`, `wrongKey`, or `refused`.

## 13. The connection

- **`ping`** answers `{}`. A client on TLS sends one every 30 seconds, and the runner closes a TLS connection it hasn't heard from in 90.
- **`connection/closing`** comes just before the runner closes a connection itself, with `reason`: `revoked`, `tokenExpired`, `runnerStopping`, `tooSlow`, when a client fell so far behind that the runner stopped holding what it hadn't sent, or `runnersNotAllowed`, to a runner acting as a device when `allowRunners` was turned off (§6). The client reconnects, except after `revoked` and `runnersNotAllowed`, and opens its sessions again with `after` (§9).
- **A dropped connection** stops following every session it followed. Nothing else changes: sessions keep running, and a waiting permission request waits for another device or the reconnect.

## 14. Errors

An error is a JSON-RPC error, with `code`, `message`, a short sentence for a person, and sometimes `data`. Clients act on `code`, never on `message`, and treat a code they don't know as a general failure. No message or `data` holds a token, a key, a pairing code, a password, a prompt, or a login's input. The one exception is `data.acp` in `lineError`, which is the line's error passed through, so the runner never logs it.

| Code | Name | When |
| --- | --- | --- |
| -32700 | parseError | The message isn't JSON. The runner closes the connection instead (§2). |
| -32600 | invalidRequest | The message isn't a valid request. |
| -32601 | methodNotFound | The runner doesn't know the method. |
| -32602 | invalidParams | The parameters are missing, malformed, or name something the request can't use, such as a permission option that wasn't offered. |
| -32603 | internalError | The runner failed. |
| 1000 | unsupportedVersion | The runner speaks no version as old as the client's. `data.supported` is `[oldest, latest]`. |
| 1001 | unauthenticated | The connection hasn't signed in. |
| 1002 | signInFailed | A sign-in, token, or presence proof failed, for any reason. |
| 1003 | rateLimited | Too many failures from this address or device. `data.retryAfter` is in seconds. |
| 1004 | needsPerson | The request needs a person, and the client didn't say one chose it, or can't (§5). |
| 1005 | pairingRefused | No pairing window is open, or the token is wrong, used, or expired. |
| 1006 | restarting | The runner is restarting once the turns under way end, and starts no new turn until it's back (§6). |
| 1010 | notFound | A session, project, line, folder, permission request, form, login, attachment, file read, import, or device doesn't exist. `data.kind` says which. |
| 1011 | sessionBusy | The session is in a turn. |
| 1012 | heldByTerminal | A terminal has the session open. |
| 1013 | alreadyAnswered | Another device answered first. `data.answeredBy` names it. |
| 1020 | lineUnavailable | The line is starting, restarting, or crashed. |
| 1021 | harnessMissing | The line's harness isn't installed. |
| 1022 | harnessTooOld | The line's harness is older than its manifest allows. `data.minimum` and `data.found` are the versions. |
| 1023 | loginRequired | The line needs a login first, from ACP's `auth_required`. `data.lineId` names the line. |
| 1024 | loginFailed | Logging a line in failed. Only in `line/login/finished`. |
| 1025 | harnessUpdateFailed | The line's update command failed, ran too long, or left the version unchanged. `data.output` holds its last lines. |
| 1030 | attachmentRejected | `data.reason` is `tooLarge` or `mismatch`. |
| 1031 | fileUnreadable | The runner can't read the file (§7). `data.reason` is `missing`, `folder`, `notAFile`, `denied`, or `changed`. |
| 1040 | lineError | The line returned an ACP error. `data.acp` holds it. |
| 1050 | runnerUnreachable | The runner couldn't reach a runner it paired with, or was refused there (§12). `data.reason` is `unreachable`, `wrongKey`, or `refused`. |
| 1060 | pushFailed | A test notification didn't go out (§12). `data.reason` is `noKey`, `notRegistered`, `unreachable`, or `rejected`, with Apple's reason in `data.apple`. |

## 15. Message index

From is who sends it: client requests and runner notifications. Before sign-in marks what a TLS connection can send before signing in (§4). Person marks what needs a person (§5).

| Message | From | Before sign-in | Person | Section |
| --- | --- | --- | --- | --- |
| `hello` | client | yes | | §3 |
| `health` | client | yes | | §4 |
| `ping` | client | | | §13 |
| `auth/challenge` | client | yes | | §4 |
| `auth/signIn` | client | yes | | §4 |
| `auth/token` | client | yes | | §4 |
| `runner/status` | client | | | §6 |
| `runner/restart` | client | | | §6 |
| `lines/list` | client | | | §6 |
| `line/login/start` | client | | | §6 |
| `line/login/input` | client | | | §6 |
| `line/login/cancel` | client | | | §6 |
| `line/harness/update` | client | | always | §6 |
| `settings/get` | client | | | §6 |
| `settings/update` | client | | allowing runners | §6 |
| `projects/list` | client | | | §7 |
| `projects/add` | client | | | §7 |
| `projects/remove` | client | | | §7 |
| `projects/organize` | client | | | §7 |
| `projects/orderFavorites` | client | | | §7 |
| `files/browse` | client | | | §7 |
| `files/search` | client | | | §7 |
| `files/read` | client | | | §7 |
| `files/readChunk` | client | | | §7 |
| `sessions/list` | client | | | §8 |
| `sessions/search` | client | | | §8 |
| `imports/list` | client | | | §8 |
| `import/start` | client | | | §8 |
| `import/append` | client | | | §8 |
| `import/finish` | client | | | §8 |
| `sessionFolders/list` | client | | | §8 |
| `sessionFolders/save` | client | | | §8 |
| `sessionFolders/delete` | client | | | §8 |
| `session/organize` | client | | | §8 |
| `session/new` | client | | | §9 |
| `session/open` | client | | | §9 |
| `session/earlier` | client | | | §9 |
| `session/part` | client | | | §9 |
| `session/image` | client | | | §9 |
| `session/unfollow` | client | | | §9 |
| `session/setReading` | client | | | §9 |
| `session/prompt` | client | | settings commands | §9 |
| `session/cancel` | client | | | §9 |
| `session/setMode` | client | | lowering oversight | §9 |
| `session/setOption` | client | | lowering oversight | §9 |
| `session/setTitle` | client | | | §9 |
| `session/takeOver` | client | | | §9 |
| `session/delete` | client | | | §9 |
| `permission/answer` | client | | always | §10 |
| `form/answer` | client | | always | §10 |
| `lineForms/list` | client | | | §10 |
| `attachment/start` | client | | | §11 |
| `attachment/append` | client | | | §11 |
| `attachment/finish` | client | | | §11 |
| `attachments/usage` | client | | | §11 |
| `attachments/clear` | client | | | §11 |
| `devices/list` | client | | | §12 |
| `devices/revoke` | client | | | §12 |
| `notifications/get` | client | | | §12 |
| `notifications/update` | client | | | §12 |
| `notifications/register` | client | | | §12 |
| `notifications/setKey` | client | | | §12 |
| `notifications/removeKey` | client | | | §12 |
| `notifications/test` | client | | | §12 |
| `notifications/setAtComputer` | client | | | §12 |
| `notifications/shouldShow` | client | | | §12 |
| `pairing/open` | client | | always | §12 |
| `pairing/close` | client | | | §12 |
| `pairing/pair` | client | yes | | §12 |
| `runners/pair` | client | | | §12 |
| `runners/list` | client | | | §12 |
| `runners/forget` | client | | | §12 |
| `runners/relay` | client | | | §12 |
| `connection/closing` | runner | | | §13 |
| `runner/changed` | runner | | | §6 |
| `line/changed` | runner | | | §6 |
| `line/login/prompt` | runner | | | §6 |
| `line/login/finished` | runner | | | §6 |
| `settings/changed` | runner | | | §6 |
| `projects/changed` | runner | | | §7 |
| `sessions/changed` | runner | | | §8 |
| `session/event` | runner | | | §9 |
| `session/caughtUp` | runner | | | §9 |
| `session/reset` | runner | | | §9 |
| `session/state` | runner | | | §9 |
| `permission/requested` | runner | | | §10 |
| `permission/resolved` | runner | | | §10 |
| `form/requested` | runner | | | §10 |
| `form/resolved` | runner | | | §10 |
| `pairing/completed` | runner | | | §12 |

## 16. Fixtures

Each file in `fixtures/` is one exchange, as JSON:

```json
{
  "description": "What the exchange shows.",
  "connections": {"mac": {"transport": "local", "interactive": true}},
  "exchange": [
    {"connection": "mac", "from": "client", "message": {"jsonrpc": "2.0", "id": 1, "method": "hello", "params": {}}}
  ]
}
```

- **`connections`** names each connection in the exchange, with its `transport`, `local` for the Unix socket or `tls`, whether it's `interactive`, as its `hello` says, and `runner` when it's a runner acting as a device. A connection relayed to another runner counts as one once `runners/relay` answers (§12).
- **`exchange`** lists every message in the order it crosses its connection. Messages on different connections are listed in the order they happen.
- **Values are examples.** Keys, signatures, tokens, and codes are made up, and the runner's real ones never appear in a fixture.

The fixtures use the Claude line, with the modes `plan`, `default`, `acceptEdits`, and `bypassPermissions` in that order (§5).

Every client's tests read every fixture. The Go module's tests check each against this spec:

- every message frames and unframes unchanged, within 64 KiB on a TLS connection before it signs in (§2)
- each one's sender and method match §15, and a connection's first message is a `hello` whose `interactive` matches the fixture
- every request gets one answer, and the runner sends a TLS connection no notification before it signs in, and no `runner` in its answer to `hello`
- a TLS connection is refused everything outside §4's list before signing in
- a request needing a person without a person behind it is refused (§5), including a switch to `bypassPermissions`, while a switch to `plan` never is
- a runner acting as a device is refused what §5 refuses it, and a TLS connection is refused the requests §12 keeps to the Unix socket
- every error code, in a response or inside a notification, is in §14
- every message in §15 appears in some fixture

They don't check each message's fields yet. A JSON Schema for each message would, and is worth adding before a second client starts.

## 17. Session links

A session link opens a session in the apps, from the transcript, a terminal, or a note:

```
trestle://session/<key hash>/<session ID>
```

- **The key hash names the runner:** the SHA-256 of its public key (§3, §4) in unpadded base64url (RFC 4648 §5), 43 characters. A runner's name can be shared by two runners and changes with its computer's, while its key stays put and every client knows it.
- **The session ID** is the session's full ID, percent-encoded as one path segment.
- **A link only opens a session.** A client opens the session's tab, or brings it forward, and does nothing else: never sending a prompt, answering a request, or changing a mode, since agent output can carry any link. It ignores a query and a fragment, and refuses a link with any other host, a missing or extra path segment, a user or port, or a key hash that isn't 32 bytes.
- **A link for a runner the client hasn't paired with** opens nothing, and the client says so.
- **`trestle new` and `trestle self`** print the link, and carry it as `link` with `--json`.

`session-links.json` holds examples that every client's tests read: links with the key hash and session ID each names, links whose query and fragment are ignored, and links that open nothing.
