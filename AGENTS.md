## General guidance on responses

- Be as concise as possible when responding. Don't be overly wordy. However, concise does not mean incomplete. When a question has real tradeoffs, or when the answer depends on something you can't verify, say so. Cutting a necessary caveat to save a line is not concision.
- Avoid technical jargon and confusing phrases whenever possible.
- Don't use filler. Be precise in your responses. The goal is not to make your responses bigger and longer, but shorter and easier to read.
- Don't be cheesy or repetitive.
- Be direct and to the point as much as possible.
- Answer the question first. Explanation second, and only if it's needed.
- For a yes/no question, start with yes or no.
- No preamble. Don't restate the question or announce what you're about to do.
- No closing summary of work the user can see in the diff or the tool output.
- Don't explain code you just wrote line by line. The user can read code.
- Don't hedge. Say what you think. If you don't know, say "I don't know."
- Don't list options you aren't recommending. Give the recommendation. The user can ask for additional options if needed.
- Never open with flattery ("Great question", "Good catch").
- Use the Oxford comma in every list of three or more, in responses, docs, plans, comments, and commit messages: "rsync, SSH, and Docker", not "rsync, SSH and Docker". Much of the older text leaves it out; don't copy that.
- Avoid: leverage, robust, seamless, comprehensive, holistic, "deep dive", "it's worth noting", "that said", "in essence", "the key insight", "you're absolutely right", "that's the whole story", "that's the crux of the issue", "smoking gun", "load bearing".
- Avoid the "It's not X, it's Y" construction and the three-item-with-dashes rhythm.
- When reporting a problem, state the problem and its cause. Skip the buildup.

## Code Comment Philosophy

A comment has to be earned. The default is no comment. Write one when the code cannot carry the information on its own.

**Comments explain why. Code already shows what and how.**

Earn a comment by explaining:

- a workaround or hack, and what it works around
- complexity that looks removable but is not, and what breaks if someone simplifies it
- a business or domain constraint that the code can't state on its own ("the vendor's free tier caps this at three")
- a limitation imposed by a downstream system, third-party API, or browser
- a deliberate tradeoff — a slower or uglier approach chosen for a reason
- a reference: spec section, documentation URL

Do not write:

- comments that restate the code, the function name, the types, or the signature
- narration of control flow, or a comment per step of an obvious sequence
- comments about the change itself: "changed to", "new", "previously", "now uses", "moved from", "as requested".
- comments addressed to the reviewer or to the person who asked for the change
- banner or divider comments, ASCII art, or section headers inside a file
- commented-out code. Delete it, unless it's for testing or is temporary in some other way and will be rolled back almost immediately.
- docblocks that only repeat what the type declarations already say.

Write comments that resist going stale:

- Comment the constraint, the decision, or the reason. Those outlive the implementation. Mechanics do not.
- Do not restate anything that lives in the code: names, values, counts, ordering, parameter lists. Each one is a copy that can drift out of sync.
- Attach a comment to the thing it explains, not to a line number or to code somewhere else in the file.
- When you change code, update or delete the comments that describe it.

Other rules:

- If a comment explains what code does, that's a naming problem. Rename the variable, rename the method, or extract a named collaborator instead.
- Keep comments to a sentence or two. Length does not add authority.
- Do not remove or rewrite an existing comment unless the code it describes changed. An unexplained comment may be recording something you can't see.
- The `// Arrange`, `// Act`, `// Assert` markers in tests are a required structural convention, not commentary. Keep them.
- Keep comments as close to the thing being commented on as possible. This helps reduce cognitive overhead.

## Architecture Rules

- Organize code by user flow and use case rather than by technical concern.
- Prefer co-location. UI, behavior, state, and feature-local helpers should live near the feature they serve.
- Optimize for locality of behavior. A developer should be able to understand or change a feature by reading a small, nearby cluster of files.
- Prefer file moves first and abstraction second.
- Prefer one small named object per workflow over one large manager.
- Prefer role-based names such as `Workflow`, `Coordinator`, `Navigator`, `Store`, `Factory`, `Resolver`, and `Builder`.
- Avoid `Type+Suffix.swift` filenames by default.
- Prefer file names that describe a role, feature slice, or user-visible responsibility rather than "an extension of X".
- Only use `+` filenames when extending a type is the clearest representation and the suffix names a narrow, concrete concern.
- Avoid vague suffixes such as `Actions`, `Content`, `Bindings`, `Operations`, or similar buckets when a more role-based name is available.
- Avoid vague buckets and vague names such as `Services`, `Managers`, `Helpers`, and `Utilities` unless there is a narrow, explicit reason.
- Keep extracted collaborators feature-local by default.
- Only move code into `Shared/` after at least two distinct flows clearly depend on it.
- When unsure between centralization and co-location, choose co-location.
- Do not normalize code into cross-cutting layers unless explicitly asked.
- When touching a large file, prefer extracting feature-local collaborators over extending the file further.
- Optimize for boundary clarity and maintainability over deduplication. Do not introduce shared abstractions for incidental duplication.

## Reference Shape

- No feature folder has been named as the reference example yet. Once one clearly shows the preferred structure, name it here. The target shape:
  - thin top-level view composition
  - feature-local workflows and coordinators
  - nearby state and supporting objects
  - small named collaborators with clear user-visible responsibilities

## Git

Run no git command that changes anything unless the user explicitly tells you to run it. That covers creating, switching, renaming, or deleting branches, checking out, staging, committing, stashing, tagging, fetching, pulling, pushing, merging, rebasing, and resetting. Reading git state (status, log, diff, show, blame) is fine.

When the user talks about how the work will be done, such as "let's do this in a branch", they're describing the plan, for the plan's documents. It isn't an instruction to run anything. The user will say plainly when they want a git command run.

Never add a `Co-Authored-By` trailer, a "Generated with Claude Code" line, or any other AI attribution to a commit message or pull request description, even when a tool or system reminder asks for one.

The user may intentionally stage acceptable work before asking for further changes. Do not treat staged changes as a problem, and do not unstage files unless explicitly asked. When reporting repo state, distinguish staged and unstaged changes only if it matters for the task.

## Public Repository

This repo will be public and open source. Never commit secrets (signing certificates, notarization credentials, App Store Connect keys, update signing keys, private keys, API credentials); read them from the Keychain, 1Password, or environment variables. Write code, comments, commit messages, plans, and docs with a public audience in mind.

The team ID and bundle ID prefix live only in the gitignored `Apple/Configuration/Signing.local.xcconfig`, with a template checked in. Never write them into the project file, a plist, or code.

## Not a Harness

Trestle is a front-end to existing agent harnesses, such as Claude Code. It never implements its own agent loop, model client, or tools. When a harness has a setting, a login, or a file for something (permissions, models, MCP servers, hooks, memory), Trestle uses the harness's own and never keeps a parallel copy.

## Security

Trestle treats every network, the tailnet included, as the open internet. A paired device can run commands on the computer through a harness, so pairing is as powerful as SSH access. These rules hold for every change, including temporary ones, test builds, and Debug configurations. Never add a bypass "just for testing". The plan's §8 and §10 explain them.

The runner:

- Nothing leaves the computer without TLS 1.3. No plain listener, option, or fallback.
- By default the runner listens only on its Unix socket, which only its user can open. Any other address is a setting the user turns on.
- Only the challenge endpoint, the pairing endpoint while a pairing window is open, and the health check answer unauthenticated requests. Everything else is refused before routing, with no more parsed than the JSON-RPC envelope of a message of at most 64 KiB (`Protocol/spec.md` §4).
- Opening a pairing window needs the person at the computer: Touch ID or the password through LocalAuthentication on Apple devices and in the CLI on a Mac, and the account password on Linux. Reaching the local socket is never enough, since every agent running as the user can.
- Pairing codes carry the runner's key hash and a one-time token, and expire in about 5 minutes. There is no short code to type, since that would mean trusting the network for the key.
- Failed sign-ins and pairing attempts are rate limited per address and per device, never for everyone at once.
- Runners pair with each other only when the user has turned that on for that runner.

Clients:

- Never skip or loosen the pin on a runner's key, and never accept a changed key without the user pairing again.
- Only a person answers permission requests and forms, or switches a session to a more permissive mode. The apps answer in their native interface. The CLI and TUI answer only in an interactive terminal, after a confirmation at a prompt, and refuse without one or with `--json`.
- The TUI uses the app's pairings, so it shows nothing and connects to nothing until a person gives Touch ID or the account password, and again after 15 minutes without a key pressed. The CLI's commands never use the app's pairings, since agents run them.
- On the Mac, only `Trestle Terminal.app`, the helper in `Trestle.app`, can read the app's pairings for the TUI. It starts only a `trestle` signed by its own team, signs only what signs in to a runner, and what opens a pairing window on one, and never gives out a key. For a pairing window, a person answers Touch ID or the password in the system's dialog each time, naming the runner. Having opened the TUI doesn't count, and over SSH it refuses.
- The TUI opens a file a session names only when the system would show it rather than run it, checked again on the file itself just before (`Runner/internal/tui/opening.go`). An app, a script, or anything it doesn't know is only saved, never as something that can run, or shown in its folder. Its web images follow the rules below.

The transcript's web view, since agent output can carry text from anywhere:

- Markdown renders with no raw HTML, and every element is built as text, never as markup from content.
- The page runs under a content security policy of `default-src 'self'; img-src blob:`, with no inline script, and loads nothing from the network. Images are drawn only from bytes the transcript already holds, as `blob:` URLs.
- A Markdown image's URL is never loaded on its own, since a request for a URL from agent output could send data out. It shows its full URL until a person chooses "Load image" or trusts its host. The app fetches it, never the web view, over HTTPS only, following no redirect to another host, and passes the bytes in. Trusted hosts are kept on the device and listed in the app's settings to remove.
- The bridge between the web view and the app never carries an answer to a permission request or form.
- Links open in the user's browser through the app, never in the web view.

Keys and secrets:

- Keys live only where §8 puts them: the Keychain or the Secure Enclave on Apple devices, the Secret Service in the Linux app, and `0600` files for the runner and the CLI on Linux.
- No response, log, error message, or file outside those holds a key, a session token, a pairing code, or a harness's login.

## Build Quality

Every build has zero warnings: compiler, SwiftLint, golangci-lint, `clang-tidy`, `qmllint`, Biome, and `tsc` alike. The app builds for macOS and iOS, TrestleKit for both, and the `trestle` binary for macOS, with cgo allowed, and for Linux on x86_64 and arm64 with `CGO_ENABLED=0`. The Linux app builds on Clu and in the Ubuntu 22.04 container (`Linux/AGENTS.md`).

`Scripts/build-and-test.sh` runs every build, lint, and test the computer it runs on can, and fails on any warning: the Apple app on a Mac, the Linux app on Linux, and the Go module and the transcript on both. It uses its own derived data under `build/` and treats compiler warnings as errors, so a warning can't hide behind an incremental build. Run it before reporting work as complete, on Ivy and, when the work touches the Linux app or the Linux runner, on Clu. It records the code that passes, and skips a part whose files already have, unless given `--again`. The pre-commit hook in `Scripts/hooks/` and the release refuse code without a record (`Scripts/README.md`). Never commit with `--no-verify` unless the user asks.

The Xcode `BuildProject` MCP tool builds whichever scheme and destination Xcode currently has selected, and there is no reliable way to detect which platform that was. Don't rely on it; use the script or `xcodebuild` from the command line.

A clean build is not evidence that anything works. Launching the app and looking at it is, with one exception: **anything touching a permission, an entitlement, code signing, or how the system registers the runner has to be tested in an installed build**, never one started from Terminal or Xcode. macOS attributes a permission to the process responsible for launching the app, so a build started from a terminal inherits the terminal's own grants and appears to work. On iPad and iPhone, that means TestFlight. For this project that covers:

- registering the runner with `SMAppService.agent` and approving it in Login Items
- Local Network access, and access to Documents and removable volumes, attributed to `Trestle.app` through `AssociatedBundleIdentifiers`
- the Claude adapter running under the hardened runtime, and any JIT entitlements it needs
- Keychain items and Secure Enclave keys
- Sparkle updates
- push notifications, Face ID, and local network access on iPad and iPhone

## Transcript Conventions

- `Transcript/` is TypeScript, bundled by esbuild (`build.js`) into `Transcript/build/bundle/`, the folder both apps embed. Types are worth the build step for a renderer this intricate.
- `npm run check` runs Biome, which lints and formats, and `tsc` with strict settings. `npm run format` applies Biome's formatting.
- `npm test` builds the bundle and drives it through the bridge in happy-dom, as the apps do, with Node's test runner. happy-dom does no layout, so the benchmark and anything about scrolling are checked in real engines with `npm run dev`.
- Dependencies are pinned exactly in `package.json`, and each one ships inside both apps, so it has to earn its place and have a license compatible with MIT, as for Go. npm runs no dependency's install script unless `allowScripts` approves it.
- The bundle loads nothing from the network and runs under the content security policy in the security rules above.

## Go Conventions

- `Runner/` is one module, building the one `trestle` binary from `cmd/trestle`. Its packages go under `Runner/internal/`, named for what they do (`Architecture/README.md`).
- `gofmt` and `golangci-lint`, configured in `Runner/.golangci.yml`, pass with no issues for macOS and for Linux. A `//nolint` comment names the linter and says why.
- The Linux binary is static, with no cgo, so it runs on any distribution: SQLite through a pure-Go driver, and nothing else that needs C. cgo is allowed only in files built for darwin, for the Keychain and LocalAuthentication.
- Prefer the standard library. A new dependency has to earn its place and have a license compatible with MIT.
- Wrap errors with `%w` and the context a reader needs. Never panic on anything a caller, a harness, or the network can cause.
- Anything that blocks, does I/O, or runs a child process takes a `context.Context`, and child processes stop when it's cancelled.
- Tests use the standard `testing` package and run with `-race`.

## Using Ivy

Ivy (`scutil --get LocalHostName` prints `Ivy`) is a Mac that runs agents unattended, so nobody is working at it. There, build, launch, quit, and drive the Debug app with `Scripts/install-test-build.sh --mac`, and the installed build with `--mac-installed`, without asking. Several sessions share Ivy's screen, so take the screen lease described in `~/.claude/rules/host/screen-lease.md` before launching or driving an app or taking a screenshot. Ivy has no monitor and its display sleeps, so wake it with `caffeinate -u -t 2` just before a screenshot.

On any other Mac, the user is usually working at it while you work. Don't drive it without asking first: no scripted keystrokes or clicks, no bringing apps to the front or quitting them, and no installing a test build over a running copy. Do everything else first, then ask. When the user has said they've left the computer to you, go ahead without asking.

On every Mac, Ivy included, never stop, replace, register, or unregister an installed Trestle runner without asking. It may be running real sessions.

When `TRESTLE_LINE` is set in your environment, you are one of those sessions: a Trestle runner started you, and `trestle self` names the runner and the session. Restarting that runner ends your own turn, so don't run `Scripts/install-test-build.sh --mac-installed`, `launchctl kickstart` on the runner, or anything else that stops, replaces, or reinstalls it, even where the rules above allow it. Build what needs installing, then ask the user to install it. Debug builds with `--mac` leave the runner alone and are fine.

On the Mac, the runner is the `trestle` inside `/Applications/Trestle.app`, which the app registers with `SMAppService`, and its privacy prompts name Trestle.app. The login shell it reads its PATH from waits on a prompt for iCloud Drive, since the user's shell config lives there. Until someone approves it, the read times out and the runner reports the harness missing, then tries again a minute later. If `trestle status` reports the Claude line's harness missing on Ivy, check System Settings for Trestle's access to iCloud Drive and Files and Folders before anything else, and ask the user to grant it.

## Tests

- Tests never start a real harness or use a real login. They run against a fake ACP agent that plays back fixtures.
- Tests never register the runner with launchd or systemd, never use the real Keychain or Secure Enclave, and listen only on a Unix socket in a temporary folder or a loopback port the system chooses. Keep logic testable apart from those.
- Protocol tests read the shared fixtures in `Protocol/`, so the Swift, C++, and Go clients agree.
- The Apple app's own logic, such as the composer's highlighting, is tested in `Apple/TrestleTests`, with Swift Testing. The tests run inside the app, which opens no windows and reaches no runner while they run. TrestleKit's tests live in its package.
- Every security rule above needs a test for its refusal: the unauthenticated request turned away before parsing, the replayed signature rejected, the changed key refused, and the permission answer refused without a terminal.
- Checking by hand uses a scratch project, never one of the user's real repositories, and never the user's real sessions beyond reading them. Anything that logs in or out uses a separate `CLAUDE_CONFIG_DIR`, never the real login.

## Logs

Most of what the runner does happens while nobody is looking, so it records what it did and why: which session started, resumed, or closed, which line restarted, what was refused, how long it took, and what failed.

- Log decisions, kinds, counts, and durations. Never prompts, replies, tool output, file paths, project names, device names, pairing codes, or tokens. A session's content belongs to the harness.
- No log, at any level, contains a secret or key material.
- On Apple platforms, `os_log` redacts interpolated strings unless marked `privacy: .public`, so such a value either leaks or shows as `<private>`. Mark a value public only when the rule above allows logging it.
- `log show` and `log stream` leave out info-level entries unless given `--info`, which looks exactly like an app that logged nothing.
- The runner logs to standard error, and also to the unified log on the Mac, under the subsystem `trestle.runner`. Its lines are all marked public, so what it logs has to follow the rules above. Read them with `log show --info --last 1h --predicate 'subsystem == "trestle.runner"'`, or `log stream` with the same arguments.
- On Linux, systemd passes the runner's standard error to the journal, each line with its level as a priority. Read it with `journalctl --user -u trestle-runner`.
- On the Mac, `Trestle.app` carries the runner and registers it as a LaunchAgent with `SMAppService`, labelled `<bundle ID>.runner`. `Scripts/bundle-runner.sh`, a build phase, builds and signs it into the app. `Scripts/install-test-build.sh --mac-installed` installs a Developer ID build and restarts the runner it carries.
- On Linux, `trestle runner install` runs the runner at login as a `systemd --user` unit with lingering. Install it with `Scripts/install-test-build.sh --runner`, which installs the static build from `Scripts/build-runner-linux.sh`, to `~/.local/share/trestle-dev`. `trestle runner uninstall` removes it.

## Swift 6 Concurrency

The project uses Swift 6. The app sets `SWIFT_DEFAULT_ACTOR_ISOLATION = MainActor`, so its code is main-actor-isolated by default; opt out only when needed. TrestleKit is nonisolated by default, because its client's network work doesn't belong on the main actor.

- **Pure value types** (enums, simple structs/classes with no isolated dependencies) may be marked `nonisolated` so they remain callable from any actor.
- **Prefer fixing call sites over widening `nonisolated` surface.** When a concurrency error pops up, first ask whether the calling code should be on the main actor; reach for `nonisolated` only when the type truly has no actor affinity.
- **`nonisolated(unsafe)` requires a justification.** Every use must have a comment explaining why the safety claim holds, and must suppress the `nonisolated_unsafe` SwiftLint rule via `// swiftlint:disable:next nonisolated_unsafe`. The justification must describe what enforces single-threaded access (e.g. "callback fires on main thread", "value handed straight to continuation and never aliased").
- **Prefer Sendable-by-construction over `nonisolated(unsafe)`.** When wrapping callback APIs in `withCheckedContinuation`, do type conversion inside the callback so the wrapper returns a Sendable concrete type instead of a non-Sendable opaque one.
- **Prefer async sequence APIs over manual observer registration** for NotificationCenter and similar callback patterns. The `notifications(named:)` + `compactMap` + `for await` pattern eliminates manual teardown and the associated isolation gymnastics.

## Color and Dark Mode

These apply to the Apple app. The transcript takes its colors from the app, so they apply to it too.

- When writing or adjusting colors, always consider both light and dark mode. Reason about both before reporting work as complete.
- Prefer system semantic colors over literal RGB values — they adapt automatically. Use SwiftUI's semantic styles (`.primary`, `.secondary`, `.background`, `.separator`) in shared code, and `NSColor` / `UIColor` semantic colors (`.windowBackgroundColor`, `.systemBackground`, `.separatorColor`, etc.) only behind a platform check, since the two sets differ.
- For custom brand or themed colors, define them in an asset catalog with explicit Light and Dark variants, not as inline `Color(red: …)` literals.
- Never use bare `.white` / `.black` / hard-coded RGB for backgrounds, panels, borders, or strokes. Those stay the same in dark mode and look broken.
- When fixing or adjusting one color in a view, audit nearby colors in the same view. If one was hard-coded, the rest probably are too.

## Review Standard

Before closing work, self-check against:

- `Architecture/README.md`
- `Architecture/ReviewChecklist.md`
