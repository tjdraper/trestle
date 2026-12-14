# C2. Runners driving each other

**Phase C: Reaching runners over the network** · Engine, 1 session

References like §13 point to [00-Info.md](00-Info.md).

- **`--runner <name>`** on every CLI command, using the paired runners from C1 (§13).
- **A runner as a device:** pairing Clu's runner with Ivy's, so a session on Clu can run `trestle --runner ivy …` through Clu's local runner, without its own device key and without SSH.
- **Off until you turn it on** for each runner (§8). A runner acting for an agent can start, prompt, follow, and cancel sessions, but never answer permission requests, change to a more permissive mode, or open a pairing window.
- **Reporting back:** a session started on another runner can send its result to the session that started it, as Amp's threads reply to each other. That needs three things:
  - **A session knows its own runner and ID,** so it can pass them to the session it starts. One line process carries every session on a runner (§5), so a per-session environment variable isn't available. Find another way and record it in §17.
  - **`send` to a busy session queues** the prompt until the current turn ends, in the protocol and the CLI, as the composer's queuing does (E5).
  - **Both directions turned on:** the reply needs Ivy's runner allowed to drive Clu's, as well as Clu's to drive Ivy's, each its own setting.
- **Search across runners** in the CLI: `trestle search --all` merges results from every paired runner (B5).
- **A note for agents** in a README section, saying how a session can start and follow a session on another runner, and have it report back.

**Built:** `allowRunners` and the runner-device refusals (`Protocol/spec.md` §5, §12), `runners/pair`, `runners/list`, `runners/forget`, and `runners/relay` on the local socket, prompt queuing (§9), `trestle self`, `trestle runners`, `trestle pair --for-runner` and `--as-runner`, and `trestle search --all`. The tests run Ivy and Clu in one process, with a fake agent. On the real Ivy and Clu, a Claude session on Clu did all three things below. Ivy's runner refused a permission answer sent straight through Clu's relay with `needsPerson`, even with an interactive `hello` and `byPerson`, and the CLI refuses earlier, without a terminal. Sessions Trestle starts open in Claude's `auto` mode, so a check that needs a permission request switches the session to `default` first.

**Done when:** a Claude session on Clu starts a session on Ivy with `trestle --runner ivy new`, follows it to the end, and reads its result; a session on Ivy started by one on Clu sends its result back while the Clu session is mid-turn, and the Clu session receives it once the turn ends; and the same session's attempt to answer a permission request on Ivy is refused.
