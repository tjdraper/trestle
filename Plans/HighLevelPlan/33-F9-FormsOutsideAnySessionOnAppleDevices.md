# F9. Forms outside any session on Apple devices

**Interlude: Fixes from use** · Mixed, 1–2 sessions, TestFlight

References like §12 point to [00-Info.md](00-Info.md). It comes after G5, which did the same for the Linux app, and follows it.

A harness can ask a person something that belongs to no session, such as an MCP server's login. The runner sends it as `form/requested` with `lineId` in place of `sessionId`, to every signed-in connection that said `"interactive": true` (`Protocol/spec.md` §10). TrestleKit decodes it (`FormRequest`), but the Mac, iPad, and iPhone apps show it nowhere, so the harness waits on an answer nobody can give. E4 left it for later, and G5 built it for Linux.

- **Where it shows:** on its runner's page in Settings, above the runner's agents, as a line's login does and as the Linux app shows it (`Linux/src/Runners/LineForms/`). The app keeps each one across a reconnect, since the runner sends it only to the connections open as it's asked, and drops it once it's answered, here or on another device, or once the runner says it's gone (`notFound` or `alreadyAnswered`).
- **Answering it:** only in the app's native interface, with `"byPerson": true` (§8). Questions use the same cards as the session bar's forms. A URL form shows its whole address and opens it in the browser only when the person chooses to.
- **Notifying:** on the Mac, `SessionAlerts` notifies as it does for a session that needs you, unless this device turned "When a session needs you" off for that runner. Choosing the notification opens Settings at that runner's page. It's taken away once the form is answered.
- **On iPhone and iPad:** shown while the app is open, and the runner pushes it as it pushes a session that needs you, after the same 30-second wait, to each device that wants `needsYou`. The push carries `lineId` and `formId` in place of `sessionId`, and opening it opens Settings at that runner. That changes the runner, the spec's §12, and the notifications fixture.
- **A way to make one by hand,** such as an MCP server in a scratch project that needs an OAuth login, written down where the next slice to need it will find it. G5 couldn't try one by hand for want of it.

## Settled

- **The Claude line never asks one today.** The pinned `claude-agent-acp` (0.117.1) sends every form with the session that asked, an MCP server's login included, so on Ivy only a scratch line makes one. `Scripts/scratch-lines/form-asker/` is that line, and `Scripts/scratch-lines/README.md` says how to add it.
- **`lineForms/list`** (spec §10) answers with the forms still waiting. The runner sends `form/requested` only to the connections open as it's asked, and an iPhone opened from the push has no connection until then, so without the list it would open an empty page. The apps call it on connecting, which also drops a form answered while they were away, in place of keeping each one across a reconnect. A runner older than the list refuses it, and the app then keeps the forms it was sent. The Linux app doesn't call it yet.
- **The push** goes after the same 30 seconds, while the form waits, with the line's name as its title and `lineId` and `formId` in `trestle`, collapsed per form. The runner tells the notifier through the same `News`, with `LineID` and `FormID` in place of `SessionID`.
- **Where it shows:** first on the runner's page, a section per form with the session bar's `FormRequestView`, and a notice, "Claude on Ivy needs you", whose Answer opens that page. On the Mac, the Dock badge counts it, and a runner that connects again takes away notifications of forms answered while it was away.
- **Tapping a push** on iPhone and iPad opens Settings at the runner. Delivered form pushes are taken away once the runner's list no longer has them.
- `RunnerLink.swift` was at SwiftLint's length limits, so its foreground connection check moved to `Runners/ConnectionCheck.swift`.

## Checked

`Scripts/build-and-test.sh` passes on Ivy. On Clu, a runner of its own (`XDG_STATE_HOME` in `/tmp`) with the Form Asker line sent its URL form to the interactive connection and not to the other, listed it to an interactive connection that connected later and to no other, refused an answer without `byPerson`, took the first answer, sent `form/resolved` with the response and then `"completed": true`, and refused a second answer with `alreadyAnswered`.

In the installed Mac app on Ivy (2026-12-21), with Form Asker added: each form showed first on Ivy's page, a URL form with its whole address and a question with its choices. Skip and Submit took each away. A new form showed a "Form Asker · Ivy · Needs you" banner and counted in the Dock badge, and clicking the banner opened Settings at Ivy. The runner pushed each form to the iPhone and the iPad 30 seconds after it was asked.

**Done when:** a form outside any session from a line on Ivy shows on Ivy's page in the Mac app and on the iPhone, a notification on each opens it, answering it on one device takes it away on the others, and turning "When a session needs you" off for a device stops its notifications.
