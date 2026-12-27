# Lines

A line connects Trestle to one harness: an ACP agent the runner starts, plus the manifest in this folder that says how (§5 of the plan). Each line has a folder named for its ID, holding `manifest.json` and, when it has one, its icon. [docs/writing-a-line.md](../docs/writing-a-line.md) is a guide to writing one, and this file is the reference.

## Where the runner finds lines

- **Lines Trestle ships with** are in `lines/` next to the `trestle` binary, one folder per line. `Scripts/fetch-claude-adapter.sh` puts the Claude line there, and `Scripts/install-test-build.sh --runner` runs it.
- **Lines you add** go in `lines/` in the runner's data directory: `~/Library/Application Support/Trestle/lines/` on the Mac, and `$XDG_STATE_HOME/trestle/lines/` on Linux. Restart the runner after adding one.

A shipped line wins over an added one with the same ID. A broken manifest is skipped and logged, and the other lines still run. `Scripts/scratch-lines/` holds lines for checking by hand, such as one that asks forms outside any session.

## The manifest

```json
{
  "id": "claude",
  "name": "Claude",
  "icon": "icon.svg",
  "agent": {"command": "${lineDir}/claude-agent-acp", "args": [], "env": {"CLAUDE_CODE_EXECUTABLE": "${harness}"}},
  "harness": {"command": "claude", "versionArgs": ["--version"], "minimum": "2.1.328", "fallbackDirs": ["~/.local/bin"], "update": {"latest": "https://downloads.claude.ai/claude-code-releases/latest", "args": ["update"]}},
  "login": {"command": "${harness}", "args": ["auth", "login"], "env": {"BROWSER": "/usr/bin/false"}},
  "oversight": {
    "modes": ["plan", "default", "acceptEdits", "auto", "bypassPermissions"],
    "configOptions": {"mode": ["plan", "default", "acceptEdits", "auto", "bypassPermissions"]}
  },
  "settingsCommands": ["plugin", "mcp", "permissions"],
  "sessionEnv": "CLAUDE_CODE_SESSION_ID",
  "sessionMeta": {"claudeCode": {"options": {"plugins": [{"type": "local", "path": "${lineDir}/plugin"}]}}}
}
```

- **`id`** is lowercase letters, digits, and `-`, and doesn't start with `imported-`, which names imported sessions. It names the line's sessions (`Protocol/spec.md` §1).
- **`icon`** is an SVG or PNG file in the line's folder, at most 256 KiB.
- **`agent`** starts the ACP agent. It runs in your home folder, with the environment your login shell sets up, plus `env`.
- **`harness`** is the program the agent drives. The runner finds `command` on your login shell's PATH and checks that `versionArgs` prints a version at least `minimum`. Leave it out for an agent that needs nothing else.
- **`update`** says how the harness updates itself, for a harness that can. `latest` is an https URL that answers the version of the harness's newest release as text, from where the harness's own updater looks, which the runner reads about once a day to tell you when a newer one is out. `args` are the arguments that run the harness's own updater, such as `["update"]` for `claude update`, which runs when a person chooses Update.
- **`fallbackDirs`** are folders the runner also looks in for the harness when the login shell's PATH doesn't have it, each absolute or starting with `~/`. The runner asks the login shell without a terminal, so it misses a folder that only an interactive shell, or a shell other than the login shell, adds to the PATH. Name the folder the harness's installer uses. A harness found there has that folder added to the end of the agent's PATH.
- **`login`** logs the harness in, in a pseudo-terminal the runner relays to a client. Leave it out for a line with no login.
- **`${lineDir}`** is the line's folder, and **`${harness}`** is the harness's path. They work in `command`, `args`, and `env`.
- **`oversight`** lists the line's modes, and the values of each config option that changes how much the harness asks before acting, from most oversight to least. Lowering oversight needs a person, and a mode or value it doesn't list counts as the least (`Protocol/spec.md` §5). Name every option that changes permissions.
- **`settingsCommands`** are slash commands, without the `/`, that change settings, plugins, MCP servers, or permissions. A prompt starting with one needs a person.
- **`sessionEnv`** names the environment variable the harness sets, in every command its agent runs, to the session's own ID. The runner starts the agent with `TRESTLE_LINE` set to the line's ID and `TRESTLE_SESSION_ENV` set to this name, so `trestle self` can name the session it runs in, and a session can tell one it starts on another runner where to send its result. Leave it out for a harness that doesn't set one.
- **`sessionMeta`** is added to the `_meta` of every `session/new` and `session/load` the runner sends, in the form the line's agent reads, with `${lineDir}` filled in. A line uses it to give its sessions Trestle's skill.

Every line's agent runs with the folder holding the runner's `trestle` binary at the end of its PATH, so its sessions can run `trestle` without it being installed on the PATH.

## The Claude line

`claude/adapter.env` pins the standalone build of `claude-agent-acp`, with each archive's SHA-256. To move to a new release, change `VERSION` and the checksums, which GitHub lists for each asset on the release page, then run `Scripts/write-third-party-notices.py adapter`, which rewrites `claude/ThirdPartyNotices.txt`, the licenses that go with the adapter in every copy. The archive also holds a `claude` binary, which Trestle never ships: the line runs your installed `claude` through `CLAUDE_CODE_EXECUTABLE`.

`BROWSER=/usr/bin/false` stops `claude auth login` opening a browser on the runner's computer, which may be on the other side of the room from you. The link goes to the client that started the login instead.

Claude Code sets `CLAUDE_CODE_SESSION_ID` in its Bash tool's environment, so the Claude line names it in `sessionEnv`. The adapter runs every session in one process and chooses a new session's ID itself, so the runner can't set a per-session variable of its own.

`claude/plugin/` is a Claude Code plugin holding Trestle's skill, which tells a session how to find past sessions, start sessions on other runners, and have them report back. `sessionMeta` passes it to the adapter in `plugins`, which the Agent SDK hands Claude Code as `--plugin-dir`, so every session Trestle starts has it and the user's own Claude setup is untouched. Claude Code names it `trestle@inline`, and `"enabledPlugins": {"trestle@inline": false}` in any of Claude Code's settings files turns it off. Keep the skill to when to reach for each command, since `trestle --help` already says how.

The skill loads only for its own requests, so what every session needs to know goes in the plugin's `SessionStart` hook (`claude/plugin/hooks/hooks.json`), whose output Claude Code adds to the session's context: how the apps show the paths an agent names. Keep it to a sentence, since every session pays for it.

Claude Code's installer puts `claude` in `~/.local/bin` and adds that folder to the PATH only in the shell config it chooses, so the Claude line names it in `fallbackDirs`. Without it, a Mac whose login shell is zsh and whose terminal runs fish, with only fish's config adding the folder, would report Claude Code missing.

The settings commands cover Claude Code's `/plugin`, its aliases `/plugins` and `/marketplace`, and `/mcp`, which the adapter runs without a permission request, as well as `/permissions`, `/hooks`, `/config`, and `/add-dir`.
