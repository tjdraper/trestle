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

### Decisions

- **The line brings the skill, and the runner hands it to the sessions it starts.** A manifest's `sessionMeta` is added to the `_meta` of every `session/new` and `session/load`, with `${lineDir}` filled in, so each line passes it in its harness's own form. The Claude line's names `Lines/claude/plugin/`, a Claude Code plugin holding the skill, in `_meta.claudeCode.options.plugins`. The Claude adapter spreads those options into the Agent SDK's, which starts Claude with `--plugin-dir`, so Claude loads it as `trestle@inline` and the skill is `trestle:trestle`. Nothing is written to the user's Claude setup.
- **Only Trestle's sessions have it.** A session started in a terminal doesn't, since giving it one means installing into the user's Claude setup. A plugin Trestle publishes for those is later work (§16).
- **It ships beside the manifest,** in `Trestle.app`'s resources and next to the Linux binary, so it's always the installed `trestle`'s.
- **A user turns it off with Claude's own setting,** `"enabledPlugins": {"trestle@inline": false}` in any of Claude's settings files, checked with `claude --plugin-dir` against the plugin. There's no Trestle setting for it.
- **Every line's sessions can run `trestle`.** The runner adds the folder its own binary is in to the end of each line's `PATH`, since putting `trestle` on the PATH is an optional step in the Mac app, and the skill has to work without it.

## Then

- **Write the skill,** short, saying when to reach for each command and never repeating what `trestle --help` already says.
- **Deliver it** the way the decision above settles, on the Mac and on Linux.

**Done when:** a new Trestle session, with nothing installed by hand, can find a past session with `trestle search`, start a session on another runner, and receive that session's report back.

## Progress

- **Session 1 (2026-12-17):** the skill, in `Lines/claude/plugin/`, and the manifest's `sessionMeta`, built with F6's session links. Checked with `claude --plugin-dir` that Claude loads it as `trestle:trestle` and that `enabledPlugins` turns it off. Next: in the installed build, a new session finds a past one, starts a session on Clu, and gets its report back, which needs Clu's runner updated too, so its sessions can run `trestle`.
- **Session 2 (2026-12-18):** done when met, with the runner from e767e21 installed on Ivy and Clu. A new session on Ivy, with nothing installed by hand, loaded the skill, found an earlier session with `trestle search`, started a session on Clu, and got Clu's `uname -sm` back as a new prompt, which it answered.
- **Session 3 (2026-12-18):** from TJ's test on his laptop, where an agent explored the CLI's help before starting a session, couldn't match its own model and effort, put the new session's link in backticks, and waited on it: `trestle new` takes `--model`, `--effort`, and `--mode`, with a mode of less oversight needing a person as switching to one does. `trestle self` prints the session's own and the `new` command that starts one like it. Each command's `--help` describes its flags. The skill says to give a link bare, start like this session, and hand off anything long with a report back rather than waiting.
- **Session 4 (2026-12-18):** from TJ's second laptop test, where a Haiku session asked to "start a new session" used a subagent, and a Trestle session asked to report back failed sending with `--runner ivy` on Ivy itself. The skill's description now covers starting a session in any words and says a session means a Trestle session, not a subagent; checked with Haiku, which chose the skill for TJ's wording. `--runner` naming this computer's own runner reaches it directly, since it never pairs with itself.
- **Session 5 (2026-12-18):** TJ's third laptop test passed: asked in his own words, a session started a Trestle session at the model and effort he named, gave its card, and followed one to report back. The link came only after the followed session finished, since `new --follow` returns then, so the skill now starts the session, gives the link, then follows it.
