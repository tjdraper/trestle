---
name: trestle
description: Use when the person refers to work from another session ("what did we decide about", "the session where we"), when work should run on another computer or alongside this one in another project, or when a session should report back to this one. This session runs under a Trestle runner, whose trestle command searches and reads past sessions, starts sessions on this computer or another, and sends messages between them.
---

# Trestle

This session runs under a Trestle runner, which keeps sessions going on this computer and reaches runners on other computers. `trestle <command> --help` describes each command's flags. This says when to reach for each command.

## Finding past work

`trestle search <words>` finds sessions by what was said in them, on this runner, or with `--all` on every runner. `trestle show <session>` then prints one without starting it. Look there before asking the person to repeat what they said in another session.

## Starting another session

Run `trestle self` first. It prints this session's model, effort, and mode, and the `trestle new` command that starts a session like this one. Use it unless the person asked for something else.

`trestle runners` lists the other computers this one can reach. `trestle --runner <name> new --cwd <folder> <prompt>` starts a session on one of them, in a folder on that computer. Leave out `--runner` for this computer.

`new` prints the session's `trestle://session/…` link. Give it to the person on a line of its own, as it is, never in backticks or a code block, so the Trestle app shows it as a card they can click. `trestle self` prints this session's own link.

## Having it report back

For anything that takes more than a few seconds, don't wait on the other session. Put the `trestle --runner <name> send <session> <message>` command from `trestle self` in the prompt that starts it, ask it to send its result that way when it's done, then end your turn. The result arrives here as a new prompt.

For a quick check, `trestle new --follow` shows the session until its turn ends, and `trestle follow <session>` does the same for one already running.

## What needs the person

A person answers permission requests and questions, switches a session to a mode with less oversight, and deletes sessions, in the Trestle app. A command that would need one exits with code 4. Tell the person which session is waiting, with its link.
