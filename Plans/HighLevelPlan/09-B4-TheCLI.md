# B4. The CLI

**Phase B: The runner** · Engine, 1 session

References like §13 point to [00-Info.md](00-Info.md).

- **Commands** (§13): `status`, `projects`, `sessions`, `new`, `send`, `follow`, `answer` for permission requests and forms, `mode`, `cancel`, `login` for a line, and `delete`, each with `--json` where it makes sense.
- **A person answers** (§8): `answer`, and `mode` to a more permissive mode, work only in an interactive terminal, after a confirmation at a prompt. Without a terminal, or with `--json`, they refuse with the protocol's error.
- **`follow`** streams a session's output to the terminal as plain text with Markdown left as it is, so it works in scripts and in an agent's shell. The TUI renders it properly (H1).
- **Continuing in a terminal:** `new` and `sessions` show the command that continues a Claude session in a terminal, `claude --resume <id>` in its folder, since Claude's own picker hides sessions Trestle starts (§6).
- **Exit codes and errors** a script can act on, including distinct ones for a login problem and for a request that needs a person.
- **The local runner** over its socket. `--runner` arrives in C2.
- **Shell completions** for bash, zsh, and fish.

**Done when:** from a terminal on Ivy you can start a Claude session in a scratch project, send it a prompt, follow its reply, answer a permission request, and see it in the session list; and tests show `answer` refusing without a terminal.
