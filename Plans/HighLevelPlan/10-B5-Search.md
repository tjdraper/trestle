# B5. Search

**Phase B: The runner** · Engine, 1 session

References like §11 point to [00-Info.md](00-Info.md).

- **A full-text index** in the runner's store (SQLite FTS5) of every session's messages.
- **Built with the adapter's `_session/read`,** which reads a stored session without starting Claude Code or its MCP servers. `session/load` would start both for every session. The runner keeps each session's last cursor and reads only what's new. A line without such an extension is indexed when its sessions are opened anyway.
- **Kept up to date** as sessions change, and built for existing sessions in the background the first time, without slowing anything else.
- **Search requests** in the protocol: text, with filters for project, folder, day or range of days, line, and status (§11). Results name the session and the matching message, so the app can open the session at that message.
- **`trestle search`** in the CLI.
- **`trestle show <session>`** in the CLI prints a stored session as plain text, with Markdown left as it is, read through `_session/read` without starting the harness. A session that finds another with `trestle search` reads it this way, as Amp's threads read each other.
- **Across runners:** each runner searches its own sessions, and the clients merge results from every runner. That's the apps' and the CLI's work, in later slices.

**Done when:** searching finds a phrase in a session started in Terminal and one started through Trestle, filters narrow it, `trestle show` prints a found session without starting a `claude` process, building the index starts no `claude` process, and the index survives a runner restart without rebuilding.

**Follow-ups:**

- The index holds user and agent messages only, not tool calls, thoughts, or subagents' messages. It reads with the adapter's status-only subagent filter, so indexing never renders a subagent's transcript.
- A change made in a terminal reaches the index on the next pass, every 30 seconds. The adapter's `_session/list/subscribe` could tell the runner sooner, as it could for `sessions/changed` (B3's follow-ups).
- A session the runner has open is indexed at the end of each turn from the events it holds. One whose oldest events it dropped past 64 MiB is indexed once it's closed and read again.
- Each session read for the index stays in the coordinator's map of sessions, a small struct each, until the runner restarts.
- `trestle show` prints what `follow` does: messages in full, and tool calls by their titles. The TUI shows the rest (H1).
- Checked on Ivy. The Linux builds and lint pass, but the tests haven't run on Clu, which B7 covers.
