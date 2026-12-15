# E4. The session view

**Phase E: The Mac app** · UI, 1–2 sessions

References like §10 point to [00-Info.md](00-Info.md).

- **The transcript in a `WKWebView`** (§10), through the bridge from D1, with the Mac's fonts, colors, and selection.
- **A native bar for what needs you** (§10): permission requests and forms, answered there, with what happens when another device answers first (B3).
- **Following a session open in a terminal,** with "take over" (§6).
- **Login problems** in the session, with logging in from the app (§5).
- **Copying** everything §11 lists.
- **A plain text field** for prompts until E5 builds the composer.
- **Performance** checked inside the app with a long real session, against §10's targets.

**Done when:** a real Claude session on Ivy opens in a tab, a reply streams into it, a permission request is answered from the bar, a session open in Terminal is followed and taken over, and a 5,000-message session meets §10's targets in the app.

## The design

The protocol already carries everything E4 needs: permission requests and forms (spec §10), taking over and `canTakeOver` (§9), login relay (§6), and `loginRequired` errors (§14). So E4 changes TrestleKit and the app, and neither the runner nor the spec.

**The tab, top to bottom:** the transcript, the bar when something needs you, and the prompt field. The bar sits just above the field, where your eyes already are when the agent stops to ask.

**The transcript** is D1's bundle in a `WKWebView`.

- A build phase, `Scripts/bundle-transcript.sh`, builds `Transcript/` and copies `build/bundle/` into the app, as `bundle-runner.sh` does for the runner, so a fresh checkout builds in Xcode.
- The page loads through a `WKURLSchemeHandler` serving only the bundle's files under its own scheme, so `default-src 'self'` means the bundle and nothing else. A content rule list blocks every other load as a second guard, and the navigation delegate refuses any navigation away from the page.
- The follower passes the runner's session notifications to the page unchanged, as the bridge's `events` message expects, batched once per frame, so a long replay crosses the bridge in a few calls instead of thousands. TrestleKit keeps each notification's raw parameters for this. The follower holds what arrives before the page says `ready`, then only what's waiting for the next frame.
- `appearance` carries the Mac's fonts and colors from `NSFont` and `NSColor` semantic colors, sent again when light or dark mode or the accent color changes.
- ⌘↑, ⌘↓, Page Up, and Page Down scroll through the bridge's `scroll` message. A button to jump to the end shows while `scrolled` says the end is out of view.
- A search result opens the tab at its message with `scrollTo`, as the plain text view does now.
- **The conversation's width** is Narrow, Medium, Wide, or Full Width, through the page's `--content-width`. The device keeps a default, Narrow until changed in Settings › Sessions. Each window can choose its own with pill buttons in its toolbar or View › Conversation Width (⌥⌘1 to ⌥⌘4), which it keeps when restored, and go back to the default there (⌥⌘0). The bar and the prompt field keep to the same column.
- **The text size** is one setting for the device, through the page's `--font-size`, which every other size in the transcript is relative to. It starts at the system's 13 points, from 9 to 32, and changes in every window at once with View › Bigger (⌘=), Smaller (⌘−), and Actual Size (⇧⌘0, since ⌘0 shows the dashboard), or with a control in each window's toolbar and in Settings › Sessions: − and + beside the size, which can be typed in and is kept in range. The prompt field's text follows it.
- `openLink` opens `http`, `https`, and `mailto` links with `NSWorkspace`, and nothing else.
- `loadImage` is fetched by the app over HTTPS only, refusing a redirect to another host, and answered with `imageLoaded` or `imageFailed`. `trustImageHost` adds the host to a list kept on the device, which Settings shows with a button to remove each host.
- Debug builds make the web view inspectable in Safari's Web Inspector, for measuring. Release builds don't.

**The bar** shows the oldest waiting request, and "1 of 3" with arrows when more wait.

- A permission request shows the tool call's title as the agent's words, its kind, and its command and paths in full, with one button per option. The first allow option is the default button (Return), and the first reject option answers to Escape. Answers carry `"byPerson": true`.
- A form shows its fields natively: text, number, a switch for a boolean, and a menu for a choice, with Submit, Decline, and Cancel, as ACP's three actions. A URL form shows the whole URL, and opens it in the browser only when you choose Open.
- **When another device answers first,** the request leaves the bar and a note stays in its place for a few seconds: "Answered on iPhone: Allow". The same note shows when your answer arrives second and the runner refuses it with `alreadyAnswered`. A request cancelled when the turn was cancelled or the line crashed just leaves.
- Forms outside any session, such as an MCP server's login, arrive at every connection but belong to no tab. They're left to F4, which brings what needs you to every device, and noted there.

**Sending.** The prompt field is a rounded box in the conversation's column, as in Claude Code or Amp. A tab follows its session read-only, as now, so a terminal can still resume it. The first prompt sent opens it in its line (`session/open` without `readOnly`), then sends. A prompt sent during a turn is queued by the runner, and the field says how many wait. Stopping a turn stays with E5.

**A session open in a terminal** shows a line in the bar's place: "Open in Terminal on Ivy. Following without sending." The field is disabled. Once `canTakeOver` comes, the line gains a Take Over button, which sends `session/takeOver`. A refusal with `heldByTerminal` says to quit Claude in the terminal first, since the adapter can't always tell (§17).

**Login problems.** When the session's line reports it isn't logged in, or a prompt or turn fails with `loginRequired`, the bar shows "Claude on Ivy needs you to log in" with Log In. The login runs right there in the bar, using the dashboard's `LineLogin`: the command's text, Open in Browser for its link, and a field for the code. No sheet, following §11's few modal windows. On success the bar clears, and the failed prompt stays in the field to send again.

**Copying,** as §11 lists: the transcript's own buttons for code blocks, messages, tool output, and diffs, through `copy`, and Edit › Copy and the context menu for a selection, which `WKWebView` gives natively.

**Performance** is measured in the app, against a long real session read from `~/.claude/projects` on Ivy without changing it, or a copy of one in a scratch project:

- Opening: from the tab appearing to the first paint at the end, with signposts in the app and the page.
- Scrolling and streaming: Safari's Web Inspector timeline on the Debug build, at 120 Hz.

**Measured on Ivy** with a 5,000-message copy of a scratch session (3,751 events, 4 MB), in `/private/tmp/trestle-perf`: opening takes 230 to 250 ms, in the Debug build and an optimized one. Before the work below it took about 500 ms.

- Each message is parsed once, with `JSONSerialization`, and an event passes to the page as the runner sent it. Decoding it as types and encoding it again took about 300 ms of the replay.
- Messages that arrive together reach the main thread as one batch.
- A transcript page waits, loaded, for the next tab, and the content rules compile once per launch.
- The tab draws the session's last turn once the replay has arrived, and swaps in the whole session behind it in the same frame (`clear` with `deferred`, and `events` with `hold`). A search result still draws the whole session at once, to open at its message.
- What's left is about 165 ms before the first event arrives, while the window is built, and 60 ms of reading the replay.

Scrolling and streaming at 120 Hz weren't measured, since Ivy's display runs at 60 Hz. They're left to check on a 120 Hz Mac in everyday use, and E4 is done without them.

**The order of the work:**

1. TrestleKit: raw notification parameters, permission and form decoding, `permission/answer`, `form/answer`, and `session/takeOver`, with fixture tests.
2. The bundle build phase, the web view, and the bridge, replacing the plain text view.
3. The prompt field and sending.
4. The bar: permission requests and forms.
5. Following a terminal's session, and taking over.
6. Login in the bar.
7. Images, links, and the trusted hosts in Settings.
8. Checking against a real Claude session on Ivy, and measuring performance.
