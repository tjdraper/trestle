---
name: trestle
description: Use whenever the person asks to start, open, spin up, or hand work to another session, on this computer or another, in any words, and for any session they can open in the Trestle app. A session here means a Trestle session started with trestle new, never a subagent from the Agent tool. Also use when they refer to work from another session ("what did we decide about", "the session where we"), or want a session to report back to this one. This session runs under a Trestle runner, whose trestle command searches and reads past sessions, starts sessions, and sends messages between them.
---

# Trestle

This session runs under a Trestle runner, which keeps sessions going on this computer and reaches runners on other computers. `trestle <command> --help` describes each command's flags. This says when to reach for each command.

## Finding past work

`trestle search <words>` finds sessions by what was said in them, on this runner, or with `--all` on every runner. `trestle show <session>` then prints one without starting it. Look there before asking the person to repeat what they said in another session.

## Starting another session

When the person asks for a new session, start one with `trestle new`, never a subagent with the Agent tool: a Trestle session is one they can open, watch, and talk to in the app. Use a subagent only when they ask for one.

Run `trestle self` first. It prints this session's model, effort, and mode, and the `trestle new` command that starts a session like this one. Use it unless the person asked for something else.

`trestle runners` lists the other computers this one can reach. `trestle --runner <name> new --cwd <folder> <prompt>` starts a session on one of them, in a folder on that computer. Leave out `--runner` for this computer.

`new` prints the session's `trestle://session/…` link. Give it to the person on a line of its own, as it is, never in backticks or a code block, so the Trestle app shows it as a card they can click. `trestle self` prints this session's own link.

## Having it report back

For anything that takes more than a few seconds, don't wait on the other session. Put the `trestle --runner <name> send <session> <message>` command from `trestle self` in the prompt that starts it, exactly as printed, since it works from this computer and any other, ask it to send its result that way when it's done, then end your turn. The result arrives here as a new prompt.

To watch a session instead, such as for a quick check or when the person asks you to follow it, start it without `--follow`, give the person its link, then run `trestle follow <session>`, which shows it until its turn ends. `new --follow` would hold the link back until the session is done.

## What needs the person

A person answers permission requests and questions, switches a session to a mode with less oversight, and deletes sessions, in the Trestle app. A command that would need one exits with code 4. Tell the person which session is waiting, with its link.
