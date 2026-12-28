# Trestle: High-Level Plan

This folder is the plan for Trestle's first version: a runner on each of your computers that runs many Claude Code sessions at once, and native apps for Mac, iPad, iPhone, and Linux, plus a CLI and a TUI, that start, follow, and organize those sessions. This file holds what's being built and how the work is done. Each slice of work has its own file, numbered in order. Start every session by reading this file and the slice's file.

---

## Checklist

Check off a slice here when its "done when" is true.

### Phase A: Foundations

- [x] [A1. App icon](01-A1-AppIcon.md): UI, 1 session, needs you
- [x] [A2. The Apple and Go projects](02-A2-TheAppleAndGoProjects.md): Engine, 1 session
- [x] [A3. The Linux and transcript projects](03-A3-TheLinuxAndTranscriptProjects.md): Engine, 1 session
- [x] [A4. Qt WebEngine on Linux](04-A4-QtWebEngineOnLinux.md): Engine, 1 session
- [x] [A5. The Trestle protocol](05-A5-TheTrestleProtocol.md): Engine, 1–2 sessions, needs you

### Phase B: The runner

- [x] [B1. The runner as a service](06-B1-TheRunnerAsAService.md): Engine, 1 session
- [x] [B2. Lines and ACP](07-B2-LinesAndACP.md): Engine, 1–2 sessions
- [x] [B3. Sessions](08-B3-Sessions.md): Engine, 2 sessions
- [x] [B4. The CLI](09-B4-TheCLI.md): Engine, 1 session
- [x] [B5. Search](10-B5-Search.md): Engine, 1 session
- [x] [B6. Attachments](11-B6-Attachments.md): Engine, 1 session
- [x] [B7. The runner on Linux](12-B7-TheRunnerOnLinux.md): Engine, 1 session

### Phase C: Reaching runners over the network

- [x] [C1. TLS and pairing](13-C1-TLSAndPairing.md): Engine, 2 sessions, needs you
- [x] [C2. Runners driving each other](14-C2-RunnersDrivingEachOther.md): Engine, 1 session

### Phase D: The transcript

- [x] [D1. The transcript renderer](15-D1-TheTranscriptRenderer.md): UI, 2 sessions

### Phase E: The Mac app

- [x] [E1. The app and its runners](16-E1-TheAppAndItsRunners.md): Mixed, 1–2 sessions, installed build
- [x] [E2. The dashboard](17-E2-TheDashboard.md): UI, 1–2 sessions
- [x] [E3. Tabs and windows](18-E3-TabsAndWindows.md): UI, 1–2 sessions
- [x] [E4. The session view](19-E4-TheSessionView.md): UI, 1–2 sessions
- [x] [E5. The composer](20-E5-TheComposer.md): UI, 1–2 sessions
- [x] [E6. Steering a running turn](21-E6-SteeringARunningTurn.md): Mixed, 1–2 sessions
- [x] [E7. First run](22-E7-FirstRun.md): UI, 1 session, installed build
- [x] [E8. Files from sessions](23-E8-FilesFromSessions.md): Mixed, 1–2 sessions
- [x] [E9. Mac release and updates](24-E9-MacReleaseAndUpdates.md): Engine, 1–2 sessions, installed build, needs you

### Phase F: iPad and iPhone

- [x] [F1. iOS release script and first TestFlight build](25-F1-IOSReleaseScriptAndFirstTestFlightBuild.md): Engine, 1 session, needs you
- [x] [F2. Trestle on iPad](26-F2-TrestleOnIPad.md): UI, 1–2 sessions, TestFlight
- [x] [F3. Trestle on iPhone](27-F3-TrestleOnIPhone.md): UI, 1–2 sessions, TestFlight
- [x] [F4. Push notifications](28-F4-PushNotifications.md): Mixed, 1–2 sessions, TestFlight, needs you
- [x] [F5. Build expiry warnings](29-F5-BuildExpiryWarnings.md): Engine, 1 session, TestFlight

### Interlude: Fixes from use

- [x] [F6. Fixes from use](30-F6-FixesFromUse.md): UI, 2 sessions, TestFlight
- [x] [F7. A Trestle skill for agents](31-F7-ATrestleSkillForAgents.md): Mixed, 1–2 sessions
- [x] [F8. Opening sessions in pieces](32-F8-OpeningSessionsInPieces.md): Mixed, 2–3 sessions, TestFlight
- [x] [F9. Forms outside any session on Apple devices](33-F9-FormsOutsideAnySessionOnAppleDevices.md): Mixed, 1–2 sessions, TestFlight

### Phase G: The Linux app

- [x] [G1. The Linux app and its runners](34-G1-TheLinuxAppAndItsRunners.md): Mixed, 1–2 sessions
- [x] [G2. The Linux dashboard, tabs, and windows](35-G2-TheLinuxDashboardTabsAndWindows.md): UI, 2 sessions
- [x] [G3. The Linux session view and composer](36-G3-TheLinuxSessionViewAndComposer.md): UI, 2 sessions
- [x] [G4. Quick Look on Linux](37-G4-QuickLookOnLinux.md): UI, 1 session
- [x] [G5. Linux notifications](38-G5-LinuxNotifications.md): Mixed, 1 session
- [x] [G6. Linux packages and updates](39-G6-LinuxPackagesAndUpdates.md): Engine, 1–2 sessions, needs you
- [x] [G7. Follow-up work found while working](40-G7-FollowUpWorkFoundWhileWorking.md): Mixed, 1 session
- [x] [G8. One release for every platform](41-G8-OneReleaseForEveryPlatform.md): Engine, 1–2 sessions, needs you
- [x] [G9. The New Session tab on Linux](42-G9-TheNewSessionTabOnLinux.md): UI, 1 session

### Phase H: The TUI

- [x] [H1. The TUI](43-H1-TheTUI.md): UI, 3 sessions, needs you
- [x] [H2. Writing prompts in the TUI](44-H2-WritingPromptsInTheTUI.md): UI, 1–2 sessions
- [x] [H3. Images, files, and links in the TUI](45-H3-ImagesFilesAndLinksInTheTUI.md): UI, 1–2 sessions
- [x] [H4. Alerts, notices, and the list in the TUI](46-H4-AlertsNoticesAndTheListInTheTUI.md): UI, 1 session
- [x] [H5. Setup and settings in the TUI](47-H5-SetupAndSettingsInTheTUI.md): Mixed, 1–2 sessions, needs you

### Phase I: Imports and open source

- [x] [I1. Importing Amp and OpenClaw sessions](48-I1-ImportingAmpAndOpenClawSessions.md): Engine, 1 session, needs you
- [x] [I2. README, writing a line, and public release](49-I2-READMEWritingALineAndPublicRelease.md): Mixed, 1 session, needs you

---

## Milestones

| Milestone | What you can do | Slices |
| --- | --- | --- |
| M1. Claude runs under Trestle | Run the runner on Ivy and Clu, start and continue Claude Code sessions with the `trestle` command, several at once, and search them | A1–A5, B1–B7 |
| M2. From anywhere on your network | Pair a computer with a runner and drive its sessions with `trestle`, from Clu, Ivy, or your laptop, over the LAN or Tailscale | C1–C2 |
| M3. The Mac app | Use Trestle on the Mac against Ivy and Clu, with the dashboard, tabs, windows, and the chat view, from a signed build that updates itself | D1, E1–E9 |
| M4. iPad and iPhone | Use Trestle from TestFlight on iPad and iPhone, with a notification when a session needs you | F1–F5 |
| Interlude | The Mac, iPad, and iPhone apps with what daily use turned up, agents that know how to use Trestle, long sessions that open quickly on a slow connection, and forms outside any session | F6–F9 |
| M5. The Linux app | Use the Linux app on Clu | G1–G9 |
| M6. The TUI | Use Trestle from a terminal, with what the app has | H1–H5 |
| M7. Open source | Your Amp and OpenClaw history in Trestle, a README, a guide to writing a line, and published builds | I1–I2 |

Phase G can start once E5 is done, in parallel with Phase F.

---

# Part 1: What we're building

## §1. The pieces

- **The runner** stays on in the background on a Mac or a Linux computer. It runs many sessions at once, each in its own harness, and keeps them going while no app is connected. It has no interface of its own.
- **The app** runs natively on macOS, iPadOS, iOS, and Linux. It always reaches the runner on its own computer, and pairs with runners on other computers over the LAN or a VPN such as Tailscale. One app can use several runners, such as Ivy and Clu, at once.
- **The `trestle` command** is one program with three roles: `trestle runner` is the runner itself, `trestle <command>` is the CLI, and `trestle` on its own opens the TUI.
- **A line** connects Trestle to one harness. A line is an ACP agent (§5) plus a small manifest. Trestle starts with the Claude line. Anyone can add a line for another harness.
- **Words used in this plan:**
  - A **runner** is one computer's runner. It's named after its computer, such as Ivy or Clu.
  - A **project** is a folder on a runner's computer, where sessions run.
  - A **session** is one conversation with one harness, in one project. The harness owns it (§6).
  - A **device** is an app or CLI paired with a runner. Another runner can be a device (C2).
- **Trestle isn't a harness** (AGENTS.md). It never has an agent loop, a model client, or tools of its own. When a harness has its own setting, login, or file for something, Trestle uses that one and never keeps a copy.
- **A person answers permission requests** (§8). Agents can start, prompt, and follow sessions through the CLI, but only a person approves what a harness asks to do.

## §2. Platforms and distribution

- **Runner and CLI:** macOS 26 and later, and any Linux distribution on x86_64 or arm64 with systemd. Omarchy (Arch) on Clu is the one we use day to day.
- **The app:** macOS 26, iPadOS 26, and iOS 26, and Linux wherever Qt 6 and Qt WebEngine run (A4).
- **On the Mac,** the `trestle` binary and the Claude adapter (§5) ship inside `Trestle.app`, which installs the runner (§4) and puts `trestle` on the PATH. The app ships with Developer ID and notarization, and updates through Sparkle, as Hive and Locus Git Gui do. It isn't on the App Store and doesn't use the App Sandbox, since the runner starts harnesses as you.
- **On Linux,** an AppImage for x86_64 and arm64, and an Arch package, as Locus Git Gui ships (G6). The runner and CLI are also published as a tarball holding `trestle` and the Claude adapter, for computers that only run sessions, such as a server. It updates itself with `trestle update` (G6).
- **iPad and iPhone** builds go on your devices through internal TestFlight builds. Nobody else gets them from you: other people build their own.
- **Update feeds** are appcasts served from GitHub Pages, with downloads attached to GitHub releases. The feed URL and update key come from gitignored config, so a copy someone else builds never updates to one you signed.
- **Open source** (§15).

## §3. Architecture

- **The repository:**
  - `Runner/`: one Go module, holding the runner, the CLI, and the TUI, which build to the one `trestle` binary.
  - `Apple/`: `Trestle.xcodeproj`, with one multiplatform app target for Mac, iPad, and iPhone, and `TrestleKit`, a Swift package with the protocol's types and client.
  - `Linux/`: the Linux app, in C++20 and Qt 6 Quick, laid out as Locus Git Gui's `Linux/` is.
  - `Transcript/`: the transcript renderer (§10), built into a bundle that both apps embed.
  - `Protocol/`: the Trestle protocol's spec, and the JSON fixtures every client tests against (§7).
  - `Lines/`: the manifests of the lines Trestle ships with (§5).
  - `Scripts/`, `Plans/`, `Architecture/`, and `docs/`, as in Hive.
- **Go for the runner, CLI, and TUI.** The runner has no interface, so its language matters only for the TUI, and Go has the best terminal UI tools: Bubble Tea for the interface, and Goldmark to read Markdown. Its performance is far beyond what a runner needs: the time a session takes is the harness's and the model's.
- **The Linux binary is static,** with a pure-Go SQLite driver and no cgo. **The Mac binary uses cgo** for the Keychain and LocalAuthentication, which is fine, since it ships inside `Trestle.app`.
- **Three clients implement the protocol:** TrestleKit in Swift, the Linux app in C++, and the CLI and TUI in Go. They stay in step through the spec and its shared fixtures, which every client's tests run against.
- **The runner's store is SQLite,** holding Trestle's own data: projects and favorites, folders, pins, read state, archive, devices, the search index, and imported sessions. It never holds a copy of a harness's transcripts or anything else the harness keeps (§6).
- **Each app's store is a small file on each device,** never synced: the runners it knows and their addresses. Device keys live in secure storage (§8).
- **Lint and formatting:** `gofmt` and `golangci-lint` for Go, SwiftLint for Swift, `clang-format`, `clang-tidy`, and `qmllint` for the Linux app, as in Locus Git Gui, and a linter and formatter for the transcript's code. Every build has zero warnings.

## §4. How the runner runs

- **As you, inside your login session.** Claude Code keeps its login in your macOS Keychain, which only a process in your login session can read. So the runner is a LaunchAgent on the Mac, registered by `Trestle.app` with `SMAppService.agent`, and a `systemd --user` service on Linux, with lingering turned on so it starts at boot.
- **Claude's `~/.claude/.credentials.json` changes nothing.** Claude writes it only when the Keychain refuses, such as after logging in over SSH. The runner uses the Keychain login, as anything in your login session does.
- **The Mac needs auto-login,** as Ivy already has for Hive. Without it, the runner doesn't run until someone logs in.
- **macOS privacy rules apply to the runner and the sessions it starts.** A LaunchAgent doesn't get the exception launchd daemons get (Apple's TN3179). LAN access needs Trestle.app's Local Network approval, and folders such as Documents and removable volumes like `/Volumes/ivy-ext-02` need their own approvals. Both are attributed to `Trestle.app` through `AssociatedBundleIdentifiers` and approved once (E1). Tailscale addresses aren't affected. Linux has nothing like this.
- **Data directory:** `~/Library/Application Support/Trestle/` on the Mac, and `$XDG_STATE_HOME/trestle/` on Linux.
- **Clients on the same computer** reach the runner through a Unix socket in the data directory, readable only by you. Being the same user on the same computer is the check, so the local app and CLI need no pairing. That means every program running as you, including every agent session, can use the socket. §8 says what it can't do.
- **Updating the runner** restarts it. A session in the middle of a turn finishes that turn first, or after a time limit is cancelled. Sessions continue after the restart, since the harness keeps them (§6).

## §5. Lines and ACP

- **Lines speak the Agent Client Protocol (ACP), version 1.** The runner is the ACP client, and each line is an ACP agent it starts as a child process, talking JSON-RPC over the child's standard input and output. ACP v2 is in preview. We'll look at it once it's stable (§16).
- **ACP's content is the fixed set of elements the apps draw:** user, agent, and thinking messages, tool calls with their diffs and terminal output, plans, modes and other session options, slash commands, usage, permission requests, and forms. A line can add its own data in ACP's `_meta` fields. The apps draw what they know and show anything else with a plain fallback, rendered as Markdown, so a new line never breaks an older app. Lines shipping renderers for their own elements are later work (§16).
- **A line's manifest** gives its name, its icon, the command that starts it with arguments and environment, the minimum version of the harness it needs, and its login command. Manifests for the shipped lines live in `Lines/`. Others are added in the runner's settings.
- **One process per line per runner,** carrying all of that line's sessions, since ACP agents carry several sessions. A line that crashes is restarted, its sessions are loaded again, and the apps say what happened. A crash never takes the runner down.
- **The Claude line** runs the standalone build of `@agentclientprotocol/claude-agent-acp`, which the ACP project maintains, at a version Trestle pins. Trestle ships only `claude-agent-acp` from that build, never the `claude` binary it also contains. It's bundled and signed at build time, never downloaded at runtime. It's a Bun binary, signed with `com.apple.security.cs.allow-jit`, since under the hardened runtime without it JavaScriptCore leaves out `SharedArrayBuffer` and the adapter fails at startup (E1).
- **The Claude line uses your installed `claude`** through `CLAUDE_CODE_EXECUTABLE`, which needs Claude Code 2.1.328 or later. The runner checks the version and says so when it's older. It loads your user, project, and local Claude settings: CLAUDE.md, skills, hooks, permissions, and MCP servers.
- **Login belongs to the harness.** When a harness's login expires or is missing, the line answers with ACP's `auth_required` error or a login status update, and the apps say which runner and which harness need attention.
- **Logging in from any device.** The runner runs the manifest's login command, `claude auth login` for Claude, in a pseudo-terminal. It passes the link and the code prompt to the app, and passes the code you paste back to the command. So you can log in to Claude on Ivy from your phone.
- **Permission modes, models, and slash commands are the harness's.** The apps show the ones the line offers, and the default mode is whatever your harness's settings say.

## §6. Sessions and projects

- **The harness owns the session.** For Claude, sessions are Claude Code's own transcripts under `~/.claude/projects`. Sessions started in a terminal show in Trestle, and sessions started in Trestle continue with `claude --resume <id>` in their folder. Claude's `--resume` picker lists only sessions an interactive `claude` started, so it never shows Trestle's, and the CLI prints the command instead (B4). Trestle reads them through ACP and the adapter's extensions, and never parses a harness's files itself.
- **Titles are the harness's,** set with ACP's `session/set_title` when the line offers it, so a title you set is Claude's own and stays with the transcript. Trestle keeps a title of its own only for a line without it.
- **Trestle adds only its own data:** pins, read state, archive, favorite projects and their order, and which project a session belongs to. It's kept on the runner, so every device sees the same. The runner also keeps folders for grouping sessions, which the apps don't show for now (§16).
- **Projects** are folders on a runner, added from the app, the CLI, or the first time a session starts in one. A session's project is the folder it runs in.
- **One session open in two programs corrupts its transcript,** whichever way round:
  - **Trestle closes sessions it isn't using.** After a session has been idle for a while with no client following it, the runner closes it with `session/close`, so `claude --resume` in a terminal is safe. Opening it in Trestle again resumes it.
  - **When a terminal has a session open,** Trestle follows it without sending, by polling the adapter's extension for reading a stored session, and offers "take over" once the terminal is done with it.
  - **Telling that a terminal has it open:** the Claude adapter refuses to load a session another Claude Code process holds, and its session index reports whether a terminal is in a turn (`Protocol/spec.md` §9).
- **Several devices on one session** all see it live. A permission request goes to all of them, and the first answer wins.
- **Many sessions at once** is the normal case. Each one runs on its own, and the runner has no limit of its own beyond what the computer and the harness's plan allow.
- **Deleting a session** deletes it in the harness, after a confirmation, and its attachments (§9).

## §7. The Trestle protocol

- **Between a client and a runner,** on top of what ACP carries. It covers runners, lines, projects, the session list and search, opening and following a session, sending prompts, cancelling, answering permission requests and forms, uploading attachments, login status and logging in, devices, and pairing.
- **A session's content is ACP's,** passed through from the line largely unchanged, so a new ACP feature reaches the apps without changing the protocol.
- **Framing:** length-prefixed JSON messages, the same over the Unix socket on the same computer and inside TLS to other computers. No WebSocket: Qt's `QWebSocket` only speaks TCP, and `URLSessionWebSocketTask` only takes `ws:` and `wss:` URLs, so neither reaches the Unix socket.
- **Reconnecting** picks up where the client left off, from a position in the session, instead of replaying the whole session.
- **Messages that need a person** (§8) are marked in the spec, so every client handles them the same way.
- **The spec and fixtures live in `Protocol/`.** Every client's tests read the same fixtures.

## §8. The network, pairing, and security

Hive's security design is the model, from `../hive/Plans/HighLevelPlan/00-Info.md` §5 and §6 and `../hive/Plans/initial-brainstorm.md`. A paired device can run commands on your computer through a harness, so pairing is as powerful as SSH access, and is treated that way.

- **No trust in the network.** The tailnet is treated like the open internet.
- **Always TLS 1.3, with no plain mode** for anything that leaves the computer. The runner's certificate is self-signed for its identity key, and clients pin the key's hash.
- **Listen addresses:** none by default, beyond the Unix socket. A setting adds the Tailscale address, a LAN address, or all of them.
- **Unauthenticated requests reach only** the challenge endpoint, the pairing endpoint while a pairing window is open, and a minimal health check. Everything else is refused before routing, with no more parsed than the JSON-RPC envelope of a small message (`Protocol/spec.md` §4).
- **Pairing:** a paired client opens a pairing window, which shows a QR code and a long code to paste. Both carry the runner's addresses, its key hash, and a one-time token, and expire in about 5 minutes. A short code to type would mean trusting the network for the key, so there isn't one. The new device makes its own key and the runner records it. Every paired device has full access.
- **Opening a pairing window needs you there:** Touch ID or your password on Apple devices and in the CLI on a Mac, through LocalAuthentication, and your account password on Linux (C1). An agent running as you can't open one. The password that opened the TUI doesn’t count: it asks again each time (H5).
- **A person answers permission requests and forms,** and only a person switches a session to a more permissive mode. Apps answer from their own native interface, never from the transcript's web view (§10). The CLI and TUI answer only in an interactive terminal, after a confirmation at a prompt. Without a terminal, or with `--json`, they refuse. An agent can still start, prompt, follow, and cancel sessions, which is a deliberate choice: it's how runners drive each other (§13).
- **The TUI has the app’s access, so it opens only for you.** Any program running as you can start a terminal program and type into it, so the TUI asks for Touch ID or your account password when it opens, and again after 15 minutes without a key pressed. Until then it shows no sessions and connects to nothing.
- **Signing in:** the runner sends a challenge, the device signs it, and the runner returns a short-lived session token.
- **Keys:**
  - The runner's identity key: the Keychain on the Mac, and a `0600` file in the data directory on Linux, since a lingering service or a headless server has no unlocked keyring at boot.
  - Device keys: the Secure Enclave in the apps on Apple devices, the Keychain for the CLI on a Mac, the Secret Service in the Linux app, with the key that proves you're there encrypted with your account password (G1), and a `0600` file for the CLI on Linux. The TUI uses the app’s own (§13).
  - The runner's APNs key (§12): the Keychain on the Mac, and a `0600` file in the data directory on Linux. A file gets the same trust as Claude's own `~/.claude/.credentials.json`.
- **Devices:** every client can list the runner's paired devices, with when each was last seen, and revoke any of them at once.
- **Rate limiting and lockout** for failed sign-ins and pairing attempts, per address and per device, never for everyone at once.
- **Runners pair with each other only when you turn it on** for that runner, and SECURITY.md says what that allows (C2).
- **AGENTS.md carries these rules** from A2 on, as Hive's does, with a test for each refusal.

## §9. Attachments

- **Always uploaded,** even when the app and the runner are on the same computer, so a session never depends on a file you might move or delete.
- **Images and small text files go straight into the prompt,** as ACP's image and embedded-resource content: images up to 5 MiB, and text up to 256 KiB. Claude keeps them in its transcript, so Trestle deletes its copy once the line has the prompt.
- **Other files, which the agent opens with its own tools,** such as a CSV, a PDF, or a zip, are saved to the session's folder under the runner's data directory, and the prompt carries a link to that path. CSV and tab-separated files count as these however small they are, since the agent analyzes data with its own tools.
- **Those folders are kept as long as their session exists,** and deleted with it. Settings show how much space they use, with an action to clear files older than a date you choose.
- **Choosing a project folder** from another computer browses that runner's folders through the protocol.

## §10. The transcript

- **A web view, on every platform:** `WKWebView` on Apple devices and Qt WebEngine on Linux. A long, streaming chat with Markdown and highlighted code is where native text views get slow. One renderer, in HTML, CSS, and JavaScript, also draws every element the same way on every platform, written once. This is a deliberate exception to "fully native", which you approved.
- **It draws:** Markdown, code with highlighting and a copy button, a copy action on every message and element, tool calls, diffs, plans, a record of each permission request and form and how it was answered, and the fallback for unknown elements (§5).
- **It can't act for you.** Agent output can carry text from anywhere, such as a web page the agent fetched, so:
  - Markdown is rendered with no raw HTML, and every element is built as text, never as markup from content.
  - The page runs under a content security policy of `default-src 'self'; img-src blob:`, with no inline script. Images, such as a screenshot a tool read, are drawn from the bytes the session already holds.
  - A Markdown image in a reply isn't loaded until you choose to, since a request for a URL from agent output could send data out. It shows its full URL with "Load image" and "Always load images from <host>". The app fetches it over HTTPS, never the web view, and remembers the hosts you trust on that device, listed in its settings to remove.
  - Permission requests and forms are answered in the app's native interface, never in the web view, so the bridge carries no answers (§8).
  - Links open in your browser through the app, never in the web view.
- **Fast at any length.** Only what's on screen is drawn, streaming text is appended without redrawing what's already there, and a long session opens at its end. The targets, for a session of 5,000 messages:
  - It opens in under 300 ms.
  - It scrolls at the display's refresh rate, 120 fps on a 120 Hz display, with no dropped frames.
  - While a reply streams, no frame takes over 16 ms.
- **It looks native,** not like a web page: the platform's fonts, its colors in light and dark mode, its text selection and context menus, and keyboard handling that matches the app. The app passes these to the renderer.
- **Everything else is native:** windows, tabs, the dashboard, the composer, the bar where permission requests are answered, and menus.
- **It's all local.** The bundle ships inside each app and never loads anything from the network.

## §11. The apps

- **A dashboard** of every runner's projects and sessions, which can be organized and searched: by runner or project, by day, by status (working, needs you, unread, in a terminal, or a problem), and by text across every runner at once (B5).
- **Few modal windows.** Choices happen in place, in the tab or the sidebar, rather than in sheets and dialogs. A sheet is for a confirmation, such as deleting a session, or for something that blocks everything else, such as pairing.
- **Sessions open in tabs** to the chat view. Tabs can be dragged out to new windows, as in Locus Git Gui on the Mac.
- **On iPad, tabs; on iPhone, a quick switcher** in the title toolbar, as the iOS version of Locus Git Gui does.
- **The composer** is a Markdown editor with syntax highlighting. It handles slash commands, @-mentions of files, attachments, and the session's model and mode pickers.
- **A clear place for what needs you:** permission requests, forms, unread sessions, and problems such as a failed turn or a login.
- **Copy affordances everywhere:** code blocks, messages, tool output, and diffs.
- **On the Mac,** a proper Mac app: a menu command for every action, ⌘ shortcuts for everything, and windows that remember where they were.
- **On Linux,** the same app in Qt 6 Quick, following the Omarchy theme live as Locus Git Gui does.

## §12. Notifications

- **When a session needs you or finishes,** every device that wants to know is told.
- **On iPhone and iPad,** through Apple's push service, sent by the runner itself with an APNs key from your Apple Developer account, which you give each runner in its settings in the app. Someone who builds Trestle with their own account uses their own key. No server sits in between. Each device token carries its environment, since TestFlight builds use production APNs and Debug builds use the sandbox.
- **On the Mac and Linux,** the app's local notifications, while it runs (F4, G5).
- **While someone is at a computer** with the app open, they see its notification there, so the runner holds the pushes back. A session that finished is pushed only once they've left, and only if it's still unread. One that needs them is pushed after 30 seconds without an answer. With nobody at a computer, one that needs them is pushed at once, and one that finished after 30 seconds. A setting on each computer turns this off there, for one that agents drive and nobody works at. Pushes held back for sessions that finished outlast a restart of the runner.
- **In the TUI,** through the terminal, so they arrive over SSH too. Of an app and a terminal, only the one you used last shows an alert, which the runner decides (H4).
- **Per-device settings** for which notifications to get, so the Mac and the iPhone aren't both buzzing about the same session.
- **Build expiry warnings** before an iPhone or iPad build expires, as Hive's H4 does (F5).

## §13. The CLI and the TUI

- **The CLI** does what the app does, for scripts and for agents: list runners, projects, and sessions; start a session, send a prompt, follow a session's output, search, and pair. Answering permission requests needs a person (§8). Every command takes `--runner <name>` to act on another runner, and `--json` for machine-readable output.
- **Agents can use it too,** so a Claude session on Clu can start a session on Ivy with `trestle --runner ivy new …`, as Clu reaches to Ivy for ARM builds today, without SSH.
- **The TUI is the app with a different interface:** the dashboard and the chat view in a terminal, built with Bubble Tea, with the same keyboard-first feel. It uses the pairings of the app on the same computer, so both have the same runners, sessions, and permissions, and pairing in either one pairs both. To a runner they’re one device.
- **The CLI’s commands don’t use the app’s pairings,** since agents run them. An agent still reaches another computer only through its runner, which the other one refuses what needs a person (§8).

## §14. Imports

- **Amp and OpenClaw sessions are imported once, read only.** You plan to stop using both, and Claude can't continue an Amp or OpenClaw conversation, so there's nothing to keep in sync.
- **Amp** threads come from `amp threads export`, and their images from `amp files get`, both through Amp's own login. They belong to your Amp account, but each says which computer it ran on, so `trestle import amp --from <computer>` on each runner imports its own.
- **OpenClaw** sessions are listed with `openclaw sessions --json --limit all --all-agents` and read from its databases, read only (§17), since its only export, `export-trajectory`, is redacted and size-limited. Its images come from its media folder.
- **Imported sessions** are stored by the runner, shown and searched with the rest, and marked as imported. They can be pinned, archived, and deleted, and nothing can be sent to them (`Protocol/spec.md` §8). One you delete isn't imported again.

## §15. Open source

- **MIT,** in `LICENSE`. The Claude adapter and other bundled tools keep their own licenses.
- **Nothing team-specific in the repository:** the team ID, bundle ID prefix, update keys, and APNs key come from gitignored config, with templates checked in, as in Hive.
- **`SECURITY.md`** describes the trust model: what the local socket allows (§4), that a person answers permission requests, and what pairing runners with each other allows (§8).
- **A guide to writing a line,** so adding a harness is a manifest and, if the harness has no ACP agent yet, an adapter (I2).

## §16. Later phases

Each gets its own plan once this one is done. Until then, features not in Part 1 go here.

- **More lines:** Codex, OpenCode, Gemini, Cursor, and others that already speak ACP.
- **Renderers from lines:** a line's manifest ships a local module that draws its own elements in the transcript, under the same content security policy, with the Markdown fallback kept for older apps.
- **ACP v2,** once it's stable.
- **Forking a session** at a chosen message, which ACP and the Claude adapter already support.
- **Git worktrees per session,** if the harness's own support isn't enough.
- **Finding runners on the LAN** with Bonjour, if typing or scanning their addresses gets tedious.
- **Links between commits and sessions,** as Amp's thread ID in a commit message: a session link, and a trailer naming the session that made a commit, so a session reading `git log` can open the session behind a change.
- **The Trestle skill for sessions started in a terminal,** as a Claude Code plugin Trestle publishes and offers to install through Claude's own plugin commands. Trestle's own sessions get it from the runner (F7).
- **Folders for grouping sessions in the apps.** The runner keeps them (`sessionFolders/*` in the spec) and TrestleKit calls them, but E2 dropped them from the app: the word collided with a project's folder, and projects, pins, and search may cover how sessions are found. Bring them back under another name if they turn out to be missed.
- **Scanning a pairing code with the camera** on iPad and iPhone, and reading one from a picture in Photos. Add a Runner reads a QR code only from a picture in Files today (F2).
- **Moving an iPad tab into a window of its own,** as Locus Git Gui's tab menu does (F2).
- **Dropping files from Files onto an iPad session** to attach them. The tab takes dropped file URLs, as on the Mac, but a drop from Files on iPad was never tried (F2).

## §17. Open questions

- [x] How the Linux app and CLI ask for your account password before opening a pairing window: they ask for it themselves, at the terminal or in the app's dialog, and send it over the Unix socket. The runner checks it with PAM's `unix_chkpwd`, which keeps the binary static and needs no polkit policy or agent, so it works on a headless server too (C1)
- [x] How a session learns its own runner and ID, so a session it starts on another runner can report back to it: from the harness. Claude Code sets `CLAUDE_CODE_SESSION_ID` in its tools' environment, a line's manifest names that variable in `sessionEnv`, and the runner starts the line with `TRESTLE_LINE` and `TRESTLE_SESSION_ENV`, so `trestle self` prints the runner and the session. The Claude adapter runs every session in one process and picks each session's ID itself, so the runner can't set a variable per session (C2, `Lines/README.md`)
- [x] The transcript renderer's Markdown and highlighting libraries: markdown-it for Markdown, highlight.js for code, and diff for diffs. Shiki was 5× slower to highlight and 1.4 MB against highlight.js's 51 KB. highlight.js's output is built as elements, never as its HTML string (D1, `Transcript/README.md`)
- [x] Where OpenClaw keeps its full transcripts: in a SQLite database for each agent, `~/.openclaw/agents/<agent>/agent/openclaw-agent.sqlite`, whose path `openclaw sessions --json --all-agents` gives. `transcript_events` has every message whole and unredacted, some compressed with zstd. It holds messages only: when OpenClaw runs Claude Code, the tool calls are in Claude’s own transcripts, which Trestle shows as Claude sessions (I1)
- [x] Whether Claude's transcript keeps an image sent in a prompt: yes, as base64 in the user message, and the Claude adapter replays it as an image in `user_message_chunk`, so a reloaded session still shows it (B6)
- [x] Whether `claude --resume`'s picker shows sessions Trestle starts: no, it lists only sessions an interactive `claude` started, hiding every one an SDK started. `claude --resume <id>` continues them (B3)
- [x] How the runner tells that a terminal has a session open: the Claude adapter's writer guard refuses `session/load` of a session another Claude Code process holds, and its session index says whether that process is in a turn. Between turns the index can't tell a held session from a free one, so taking over can still be refused until the terminal quits Claude (B3, `Protocol/spec.md` §9)
- [x] Whether Qt WebEngine works for the Linux app on arm64 and inside an AppImage, with its sandbox on: yes, on Clu and in the ARM virtual machine, under the §10 content security policy, adding about 110 MB to the AppImage. Ubuntu 23.10 and later keep it to part of its sandbox, its system call filter without namespaces, unless an AppArmor profile is installed, and the app says so (A4, G6, `Linux/AGENTS.md`)
- [x] Which system the arm64 AppImage is built on: Ubuntu 24.04 with Qt's own binaries, since Qt's arm64 WebEngine needs glibc 2.38. arm64 needs Ubuntu 24.04, Debian 13, or newer; x86_64 stays on Ubuntu 22.04 (G6, `Linux/AGENTS.md`)
- [x] Whether the runner can run outside your login session on the Mac when Claude keeps its login in `~/.claude/.credentials.json`: no. Claude writes that file only when the Keychain refuses, and the runner uses the Keychain login (§4)
- [x] How the runner gets the Claude adapter: the standalone build of `claude-agent-acp` alone, bundled and signed at build time (§5)
- [x] Where keys live on Linux: `0600` files for the runner and the CLI, and the Secret Service for the app (§8)
- [x] The protocol's transport: length-prefixed JSON over the Unix socket and TLS, with no WebSocket (§7)
- [x] Whether a web view for the transcript fits "fully native": yes, as a deliberate exception (§10)
- [x] Whether agents can answer permission requests through the CLI: no, a person answers them (§8)
- [x] Whether lines can ship their own element renderers now: no, later (§16)

---

# Part 2: How the work is done

## Slices

- **Files are numbered in the order the work happens.** A slice added later is numbered into its place, and the files after it move along, links included.
- **One slice per session.** Each slice is sized so a session has plenty of room after reading this file, the slice's file, and the code it touches, including for going back and forth. A few slices say "2 sessions" or "1–2 sessions". Split those wherever a natural break shows up.
- **Each slice has a kind:**
  - **Engine:** mostly code and tests, little back-and-forth needed.
  - **UI:** built with you. Expect to spend time adjusting the look and behavior together.
  - **Mixed:** an engine part first, then a UI part.
- **Each slice has a "done when".** A slice isn't finished until that's true.
- **"Installed build"** means the slice touches registration with macOS, a permission, an entitlement, or code signing, and is checked in an installed copy, never a build run from Xcode or Terminal (AGENTS.md). **"TestFlight"** means it has to be checked on a real iPhone or iPad. **"Needs you"** means steps only you can take, such as working in your Apple Developer account or approving something in System Settings.
- **Order is flexible where dependencies allow.**

## Where the work happens

- **Apple work on Ivy,** where Xcode is, following the screen lease in `~/.claude/rules/host/`.
- **Linux work on Clu,** following `../locus-git-gui/Linux/AGENTS.md`'s rules for using Clu, and Ivy over SSH for arm64 builds and the ARM virtual machine.
- **Runner and CLI work** happens on either, and is checked on both.

## Reusing the other projects

Code is copied and adapted, not shared through a package. Each slice names what to look at. The main sources:

- **Hive** (`../hive`): the security and pairing design (§8), this plan's format, build expiry warnings, `SECURITY.md`, and the README's structure
- **Locus Git Gui** (`../locus-git-gui`): windows and tabs on the Mac, tabs on iPad and the quick switcher on iPhone (`LocusGitGuiIOS/`), the Linux app's layout, build, packaging, and theme (`Linux/`), and Developer ID releases with notarization and Sparkle (`Scripts/`)
- **Locus Write** and **Locus Calendar** (`../locus-write`, `../locus-calendar`): `Scripts/build-and-test.sh`, `Scripts/install-test-build.sh`, `.swiftlint.yml`, the iOS release script and first TestFlight build, and `TestFlightChecks.md`

## Every slice ends with

- The build and test scripts passing for every part the slice touched, with zero warnings and every test passing
- The installed-build checks done, when the slice has them
- A self-check against `Architecture/README.md` and `Architecture/ReviewChecklist.md`, once A2 has written them
- The slice checked off in the checklist above, with any follow-ups added to the slice files or sections they belong in
- From Phase F on, anything that needs a real iPhone or iPad added to `TestFlightChecks.md`

## Rules for every slice

- **AGENTS.md's rules hold in every slice,** Debug builds and temporary code included. No security bypass "just for testing".
- **Tests never start a real harness or use a real login.** They run against a fake ACP agent that plays back fixtures. Real Claude sessions are for checking a slice by hand.
- **Checking by hand uses a scratch project,** never one of your real repositories, and never your real sessions beyond reading them. Anything that logs in or out uses a separate `CLAUDE_CONFIG_DIR`, never your real login.
- **Features not in Part 1 go in §16** until you decide otherwise.
