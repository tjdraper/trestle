# C2. Runners driving each other

**Phase C: Reaching runners over the network** · Engine, 1 session

References like §13 point to [00-Info.md](00-Info.md).

- **`--runner <name>`** on every CLI command, using the paired runners from C1 (§13).
- **A runner as a device:** pairing Clu's runner with Ivy's, so a session on Clu can run `trestle --runner ivy …` through Clu's local runner, without its own device key and without SSH.
- **Off until you turn it on** for each runner (§8). A runner acting for an agent can start, prompt, follow, and cancel sessions, but never answer permission requests, change to a more permissive mode, or open a pairing window.
- **Search across runners** in the CLI: `trestle search --all` merges results from every paired runner (B5).
- **A note for agents** in a README section, saying how a session can start and follow a session on another runner.

**Done when:** a Claude session on Clu starts a session on Ivy with `trestle --runner ivy new`, follows it to the end, and reads its result; and the same session's attempt to answer a permission request on Ivy is refused.
