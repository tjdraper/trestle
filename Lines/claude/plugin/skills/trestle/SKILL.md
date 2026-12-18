---
name: trestle
description: Use when the person refers to work from another session ("what did we decide about", "the session where we"), when work should run on another computer or alongside this one in another project, or when a session should report back to this one. This session runs under a Trestle runner, whose trestle command searches and reads past sessions, starts sessions on this computer or another, and sends messages between them.
---

# Trestle

This session runs under a Trestle runner, which keeps sessions going on this computer and reaches runners on other computers. `trestle --help` and `trestle <command> --help` list the flags. This says when to reach for each command.

## Finding past work

`trestle search <words>` finds sessions by what was said in them, on this runner, or with `--all` on every runner. `trestle show <session>` then prints one without starting it. Look there before asking the person to repeat what they said in another session.

## Starting another session

`trestle runners` lists the other computers this one can reach. `trestle --runner <name> new --cwd <folder> <prompt>` starts a session on one of them, in a folder on that computer. Leave out `--runner` for this computer. Use it for work that has to happen on another computer, such as building for its platform, or for a separate task in another project.

`new` prints a `trestle://session/…` link. Give it to the person, so they can open that session in the Trestle app. `trestle self` prints this session's own link.

## Having it report back

`trestle self` prints this session's runner and ID, and the `trestle --runner <name> send <session> <message>` command that reaches it from another computer. Put that command in the prompt that starts the other session, and ask it to send its result that way when it's done. The message arrives here as a new prompt, so end your turn rather than waiting for it.

To wait for a session instead, `trestle follow <session>` shows it until its turn ends.

## What needs the person

A person answers permission requests and questions, switches a session to a more permissive mode, and deletes sessions, in the Trestle app. A command that would need one exits with code 4. Tell the person which session is waiting, with its link.
