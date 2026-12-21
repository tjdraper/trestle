# F9. Forms outside any session on Apple devices

**Interlude: Fixes from use** · Mixed, 1–2 sessions, TestFlight

References like §12 point to [00-Info.md](00-Info.md). It comes after G5, which did the same for the Linux app, and follows it.

A harness can ask a person something that belongs to no session, such as an MCP server's login. The runner sends it as `form/requested` with `lineId` in place of `sessionId`, to every signed-in connection that said `"interactive": true` (`Protocol/spec.md` §10). TrestleKit decodes it (`FormRequest`), but the Mac, iPad, and iPhone apps show it nowhere, so the harness waits on an answer nobody can give. E4 left it for later, and G5 built it for Linux.

- **Where it shows:** on its runner's page in Settings, above the runner's agents, as a line's login does and as the Linux app shows it (`Linux/src/Runners/LineForms/`). The app keeps each one across a reconnect, since the runner sends it only to the connections open as it's asked, and drops it once it's answered, here or on another device, or once the runner says it's gone (`notFound` or `alreadyAnswered`).
- **Answering it:** only in the app's native interface, with `"byPerson": true` (§8). Questions use the same cards as the session bar's forms. A URL form shows its whole address and opens it in the browser only when the person chooses to.
- **Notifying:** on the Mac, `SessionAlerts` notifies as it does for a session that needs you, unless this device turned "When a session needs you" off for that runner. Choosing the notification opens Settings at that runner's page. It's taken away once the form is answered.
- **On iPhone and iPad:** shown while the app is open, and the runner pushes it as it pushes a session that needs you, after the same 30-second wait, to each device that wants `needsYou`. The push carries `lineId` and `formId` in place of `sessionId`, and opening it opens Settings at that runner. That changes the runner, the spec's §12, and the notifications fixture.
- **A way to make one by hand,** such as an MCP server in a scratch project that needs an OAuth login, written down where the next slice to need it will find it. G5 couldn't try one by hand for want of it.

**Done when:** a form outside any session from a line on Ivy shows on Ivy's page in the Mac app and on the iPhone, a notification on each opens it, answering it on one device takes it away on the others, and turning "When a session needs you" off for a device stops its notifications.
