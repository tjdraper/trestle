# Scratch lines

Lines for checking something by hand that the shipped lines can't make happen on demand. None of them ship.

## Echo

`echo/` is a small ACP agent to copy when writing a line, and [docs/writing-a-line.md](../../docs/writing-a-line.md) walks through it. It repeats each prompt back a word at a time, then asks permission for a tool that only pretends to run. A prompt containing "unknown" also sends an update no app knows. It keeps its sessions in `sessions/` in the line's folder. Install it as below, then start one with `trestle new --line echo hello`.

## Form Asker

`form-asker/` is an ACP agent that only asks forms outside any session (`Protocol/spec.md` §10), as an MCP server's login would. The Claude line can't stand in for it: its adapter sends every form it asks, an MCP server's login included, with the session that asked.

A few seconds after the line starts, it asks for a page to be opened. Each time a form is answered or cancelled, it waits 20 seconds and asks the next, turn about a page to open and a question with three choices. Accepting a page also completes it 2 seconds later, as a finished login would. It needs only `python3` on the login shell's PATH.

To use it, copy the folder into `lines/` in the runner's data directory (`Lines/README.md`), restart the runner, and start a session in Form Asker from any app or with `trestle new --line form-asker`. Starting one fails, since the line starts no sessions, but it starts the line, which then begins asking. Remove the folder and restart the runner to stop it.

Try it on a runner that isn't running real sessions, since adding a line means restarting the runner. On Linux, a runner of its own works: `XDG_STATE_HOME=/tmp/scratch-state trestle runner`, with the folder in `/tmp/scratch-state/trestle/lines/`, speaks only on `/tmp/scratch-state/trestle/runner.sock`. On the Mac, the runner keeps its key in the Keychain under a fixed name, so a second runner would share it; use the installed one.
