# B2. Lines and ACP

**Phase B: The runner** · Engine, 1–2 sessions

References like §5 point to [00-Info.md](00-Info.md).

- **An ACP v1 client** in the runner: starting a line's agent as a child process, JSON-RPC over its standard input and output, `initialize` with the capabilities Trestle supports, and requests and notifications both ways (§5).
- **Line manifests** (§5): the format, the Claude line's manifest in `Lines/claude/`, and adding a line in the runner's settings.
- **The Claude adapter:** a script that fetches the pinned standalone build of `claude-agent-acp` for each platform, checks it against the published checksum, and keeps only `claude-agent-acp`, never the bundled `claude`. The build places it where the runner finds it. Signing it comes with E1 and E6.
- **The Claude line** runs it with `CLAUDE_CODE_EXECUTABLE` set to your installed `claude`. The runner checks that `claude` is 2.1.328 or later, the manifest's minimum, and reports it when it isn't.
- **One process per line,** started on first use, restarted after a crash, with its sessions loaded again (§5).
- **Login status:** the line's login state, kept by the runner and reported to clients, from `auth_required` errors and status updates.
- **Logging in through the runner** (§5): it runs the manifest's login command in a pseudo-terminal, passes the link and the code prompt to the client, and passes the code back.
- **The client side of ACP that Trestle doesn't offer,** such as `fs/*` and `terminal/*`, is left out of the capabilities, so the harness uses its own tools (§1).
- **A fake ACP agent** for tests, which plays back recorded exchanges. Record them from the real Claude line by hand, in a scratch project.

**Done when:** tests against the fake agent cover starting, a crash and restart, and a login problem; and by hand, the runner starts the real Claude line on Ivy, reports its login state, and a login relayed through a test client completes with a separate `CLAUDE_CONFIG_DIR`.

**Follow-ups:**

- `Line.Ready` spins while a line's harness is missing: it calls `Use` on every pass, which sets the line back to `starting` before it reads the state, so it never sees `harnessMissing` and starts the line again on each change. With background search reads calling it, the runner ran at over 100% CPU and logged a million lines in 30 seconds (found in B6). Calling `Use` once before the loop fixes it.
