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

**Follow-ups:**

- `trestle` on its own still prints the version until H1 makes it open the TUI.
- Shell completions cover commands and flags. Completing session IDs would need the runner, so a session is named by the start of its ID instead.
- `follow` and `send --follow` wait while a session is waiting on a person, so an agent following a turn waits until someone runs `trestle answer` or answers in an app.
- `Line.Ready` calls `Use()` on every pass of its wait loop, so a line whose harness is missing is relaunched repeatedly until `Ready` happens to see `harnessMissing`, and `status` can show it as `starting`. Calling `Use()` once before the loop fixes it (B2's code).
- `Scripts/install-test-build.sh --runner` signs `trestle` ad hoc, as `a.out`, so a privacy grant such as Full Disk Access is lost on every reinstall. Signing it with the Apple Development identity and a stable identifier would keep it.
- The runner reads the login shell's environment, and a shell config in iCloud Drive (a symlinked `~/.config/fish`) blocks that read until the runner has access to iCloud Drive. Its approval prompt was charged to `trestle` itself, not Trestle.app, so E1 has to check that `AssociatedBundleIdentifiers` takes effect.
