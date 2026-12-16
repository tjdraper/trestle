# E6. Steering a running turn

**Phase E: The Mac app** · Mixed, 1–2 sessions

References like §9 point to [00-Info.md](00-Info.md).

Today a prompt sent while a turn runs waits in the runner until the turn ends (`Protocol/spec.md` §9), and nothing can take it back. In Claude Code's terminal, a message typed mid-turn is folded into the running turn at its next step, and people rely on that to steer an agent that's heading the wrong way. This slice lets a person's prompt do the same through Trestle.

The pinned adapter, 0.117.1, already supports it, which a hand check in a scratch project showed on 2026-12-15. Its `initialize` answer carries `_meta.claudeCode.promptQueueing: true`, and it accepts a `session/prompt` while another is running. A first prompt ran `sleep 15` with orders to reply with a secret word if one had arrived by then, or NONE. A second `session/prompt` six seconds in gave the word. When the sleep ended, the adapter answered the first prompt with `end_turn` and no usage, and Claude went on under the second, replying with the word. So Claude saw the second prompt at its next step, and the rest of the work belonged to the second prompt.

- **A person's prompt goes in at once.** When the line's `initialize` answer advertises `promptQueueing`, the runner sends a prompt from a person's connection to the line right away, even mid-turn, and echoes it then, so the transcript shows it where it went in. A line that doesn't advertise it queues as today.
- **An agent's prompt still waits for the turn to end,** such as a report one session sends another (C2), so it never lands in the middle of another session's work. C2's done-when depends on it. A person can change this before the slice starts.
- **One turn across the handoff.** When the adapter answers an earlier prompt because it folded in a later one, the runner keeps the session `running` until the last prompt it sent is answered. Nothing in between counts as a turn's end: no `turn ended` log line or duration, no unread mark, no resolving a waiting permission request, and no `session/state` saying `idle`. The turn's stop reason, error, and usage are the last prompt's.
- **Stopping** with `session/cancel` ends the whole running turn. Check what the adapter does with a prompt it holds but hasn't folded in yet when the turn is cancelled, and make the spec say the same.
- **The spec and fixtures first:** §9's sending rules, with a fixture where a person's prompt mid-turn goes in at once and the session stays `running` through the handoff, and one where an agent's prompt mid-turn queues. The fake agent gains prompt queueing that answers the earlier prompt as the adapter does, so the runner's tests cover the handoff.
- **The composer.** Return during a turn sends at once, and the send button's help says Claude reads it at its next step. Option-Return still stops the turn and sends. "N prompts wait for the turn to end" stays, for agents' prompts and for lines that can't steer.
- **The CLI.** `trestle send` from a person's terminal steers too. From an agent, it waits as now.
- **Not in this slice:** taking back a prompt that's waiting, with its text and attachments put back in the composer. Once a person's prompts no longer wait, only agents' prompts do, so it comes with the first line that can't steer, and the composer then lists what waits, each with a way to take it back.

**Done when:** in a scratch project on Ivy, a prompt sent while a turn is running `sleep 30` changes what Claude does before the turn ends, the session shows running throughout with one turn end and no unread mark in between, and stopping a turn with a prompt folded in ends it cleanly; a prompt sent mid-turn from another session's agent waits and goes in after the turn; and the runner is installed on Ivy and Clu.
