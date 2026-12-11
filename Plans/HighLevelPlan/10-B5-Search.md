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
