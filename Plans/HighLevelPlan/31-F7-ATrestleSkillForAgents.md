# F7. A Trestle skill for agents

**Interlude: Fixes from use** · Mixed, 1–2 sessions

References like §5 point to [00-Info.md](00-Info.md).

A skill that tells agents about Trestle: how to search and read past sessions with `trestle search` and `trestle show`, how to start a session on the same or another runner, and how to have it report back to the session that started it, using `trestle self` (C2).

## To discover and settle first

The plan had you installing the skill in Claude yourself. Since the skill belongs to Trestle, find a way for it to come with Trestle instead, without keeping a parallel copy of anything the harness owns (AGENTS.md, Not a Harness). Look at, at least:

- **The runner giving it to the sessions it starts,** such as through the Claude Agent SDK's `plugins` option, if the Claude adapter passes it through when a session starts, so Trestle's sessions have it and the user's Claude setup is untouched.
- **A Claude Code plugin Trestle publishes,** which the app or `trestle` offers to install through Claude's own plugin commands, so sessions started in a terminal have it too.
- **A line's manifest naming its skill,** so each line (§5) brings the skill in its harness's own form, and a future Codex or Gemini line can do the same.

Settle which sessions should have it (only Trestle's, or every Claude session on the computer), how it stays in step with the installed `trestle` version, and how a user turns it off. Write the decision here before building.

## Then

- **Write the skill,** short, saying when to reach for each command and never repeating what `trestle --help` already says.
- **Deliver it** the way the decision above settles, on the Mac and on Linux.

**Done when:** a new Trestle session, with nothing installed by hand, can find a past session with `trestle search`, start a session on another runner, and receive that session's report back.
