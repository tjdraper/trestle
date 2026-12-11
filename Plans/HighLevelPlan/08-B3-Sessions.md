# B3. Sessions

**Phase B: The runner** · Engine, 2 sessions

References like §6 point to [00-Info.md](00-Info.md).

- **Projects** (§6): adding one, listing them, and adding one the first time a session runs in a folder.
- **Listing sessions** through each line's `session/list`, across every project, with Trestle's own data added: folders and pins.
- **Titles** with `session/set_title` when the line offers it, and Trestle's own only when it doesn't (§6).
- **Starting, opening, and continuing** sessions through `session/new`, `session/load`, and `session/resume`, and sending prompts, cancelling, and closing.
- **Many sessions at once,** each streaming on its own, with nothing shared between them.
- **Several clients on one session** (§6): every update goes to every client following it. A permission request or form goes to all of them, the first answer wins, and the others are told it was answered.
- **Positions and reconnecting** (§7): a client that reconnects gets what it missed.
- **Closing idle sessions** (§6): a session idle for a while with no client following it is closed with `session/close`, so a terminal can resume it safely.
- **The runner's settings,** kept in its store, starting with how long a session stays idle before it's closed, and the protocol messages to read and change them, added to `Protocol/spec.md` and its fixtures first. C1, C2, and B6 add their own settings to these.
- **Sessions open in a terminal** (§6): find out how to tell that a terminal has a session open, starting from the adapter's session index and session status. Follow it by polling `_session/read` from its last cursor, without sending, and offer "take over" once the terminal is done. Record the answer in §17.
- **Session options:** the modes, models, and other options the line offers, and changing them. Switching to a more permissive mode needs a person (§8).
- **Deleting a session,** in the harness, through `session/delete`.

**Done when:** tests against the fake agent cover two sessions streaming at once, two clients on one session with the first answer winning, a reconnect, an idle session being closed, and a session open in a terminal; and by hand, a session started through the runner continues with `claude --resume <id>` once idle, a session started in Terminal is listed and followed while it runs, and a title set through the runner is stored as Claude's own (§6).

**Follow-ups:**

- The runner sends `sessions/changed` for sessions it has open or follows. A session a terminal starts or changes shows on the next `sessions/list`. The adapter's `_session/list/subscribe` could push those too.
- A changed `closeIdleSessionsAfter` applies from the next time a session goes idle.
- Closing a client that falls too far behind with `connection/closing` and `tooSlow` (`Protocol/spec.md` §13) matters once clients connect over TLS, so it comes with C1.
