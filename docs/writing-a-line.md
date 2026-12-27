# Writing a line

A line connects Trestle to one harness. It’s a folder holding a manifest, which says how to start an agent that speaks the [Agent Client Protocol](https://agentclientprotocol.com) (ACP), version 1. The runner starts the agent, sends it prompts, and passes what it says to every app.

- **If the harness already speaks ACP,** a line is only the manifest.
- **If it doesn’t,** you also write an adapter: a program that speaks ACP on one side and drives the harness on the other.

Trestle has no agent loop or tools of its own, and a line shouldn’t add any. The harness keeps its login, settings, permissions, and sessions, and the line passes them through.

**A line’s agent runs as you, with everything you can do.** Only add one you’d run yourself.

## Start from the example

[`Scripts/scratch-lines/echo/`](../Scripts/scratch-lines/echo/) is a whole line in one short Python file. It repeats your prompt back, then asks permission for a tool that only pretends to run.

1. Copy the folder into `lines/` in the runner’s data directory:
   - **Mac:** `~/Library/Application Support/Trestle/lines/echo/`
   - **Linux:** `~/.local/state/trestle/lines/echo/`, or under `$XDG_STATE_HOME` if you set it
2. Restart the runner, since it reads manifests only when it starts. That ends any turn under way:
   - **Mac:** `launchctl kickstart -k gui/$(id -u)/<bundle ID>.runner`, where `launchctl list | grep -i trestle` shows the name
   - **Linux:** `systemctl --user restart trestle-runner`
3. Check that `trestle status` lists Echo, then start a session in it from an app, or with:

   ```sh
   trestle new --line echo --follow hello
   ```

To work on a line without touching the runner your sessions use, run a second one on Linux with a state folder of its own. In one terminal, with the line in `/tmp/line-test/trestle/lines/`:

```sh
env XDG_STATE_HOME=/tmp/line-test trestle runner
```

In another, put the same `env XDG_STATE_HOME=/tmp/line-test` before each `trestle` command. Don’t do this on a Mac, where a second runner would share the first one’s key in the Keychain.

## The manifest

The smallest one that works:

```json
{
  "id": "echo",
  "name": "Echo",
  "agent": {"command": "python3", "args": ["${lineDir}/agent.py"]},
  "oversight": {"modes": ["ask", "trust"]}
}
```

- **`id`** names the line and starts the ID of each of its sessions, so don’t change it later.
- **`agent`** is the command to start. `${lineDir}` is the line’s own folder.
- **`oversight`** lists the agent’s modes, from the one that asks a person the most to the one that asks the least. It’s required, with at least one mode.

For a real harness, add these:

- **`harness`** names the program the agent drives and the oldest version that works. The runner finds it and tells the person when it’s missing or too old, and `${harness}` then stands for its path in the manifest’s commands.
- **`login`** is the harness’s own login command. The runner runs it in a terminal of its own and passes the link and the code between it and the person’s device, so they can log in from anywhere.
- **`icon`**, **`sessionEnv`**, **`settingsCommands`**, and the rest are in [Lines/README.md](../Lines/README.md#the-manifest), which describes every field.

### Get `oversight` right

A person has to confirm any change that lowers oversight, and the runner knows which changes those are only from the manifest:

- **A mode you leave out** counts as the least oversight, so switching to it needs a person.
- **A config option you leave out** counts as harmless, so an agent can change it. If any option other than the mode affects permissions, name it under `configOptions`, with its values in the same order.
- **A slash command** that changes permissions, plugins, or MCP servers belongs in `settingsCommands`, so only a person can send it.

## What the agent has to do

The runner starts one agent process for each line, in your home folder, and it carries all of that line’s sessions at once. Messages are JSON-RPC 2.0, one to a line, on standard input and output. Never print anything else to standard output.

| ACP method | What Trestle uses it for |
| --- | --- |
| `initialize` | Required, with `protocolVersion` 1. The answer’s capabilities decide what the apps offer. |
| `session/new` | Required. Starts a session in the folder `cwd`. |
| `session/prompt` | Required. Runs one turn, sending `session/update` as it goes, and answers with a `stopReason` when it ends. |
| `session/cancel` | Required. A notification that ends the turn, which then answers with the stop reason `cancelled`. |
| `session/list` | Required for sessions to show in the dashboard. Each needs `sessionId`, `cwd`, `title`, and `updatedAt`. |
| `session/load` | Required to open a session again. Sends the whole session as `session/update` before it answers. |

These are worth adding:

- **`session/close`.** Without it, a session stays open in the agent until the runner stops, so nothing else can safely use it.
- **`session/set_mode` and `session/set_config_option`,** for modes, models, and other options. Answer `session/new` and `session/load` with what there is to choose.
- **`session/set_title` and `session/delete`.** Without the first, Trestle keeps titles of its own. Without the second, it can’t delete a session.
- **`auth/status`,** so the apps know about a missing login before a prompt fails. Either way, answer a request that needs a login with ACP’s `auth_required` error, `-32000`.

List the optional ones in the answer to `initialize`, or the runner won’t use them. The example does this for `list` and `close`:

```json
{
  "protocolVersion": 1,
  "agentCapabilities": {"loadSession": true, "sessionCapabilities": {"list": {}, "close": {}}}
}
```

Three more things to know:

- **Ask before acting.** Send `session/request_permission` and wait. Every device shows it, and the first person to answer decides. If the turn is cancelled, the answer’s outcome is `cancelled`. For questions, send `elicitation/create`.
- **Keep reading while a turn runs.** The cancel and the answers arrive on the same input, and other sessions’ requests with them.
- **Don’t repeat the prompt back.** The runner shows it already. Do include it in what `session/load` sends.

The runner doesn’t offer the agent files or a terminal of its own, so the harness uses its own tools. It restarts an agent that exits, waiting longer each time, and gives up after several quick crashes until someone uses the line again. [Protocol/spec.md §9](../Protocol/spec.md#9-a-session) has everything the runner tells the agent it supports.

## What the apps show

The apps draw ACP’s own elements: messages, thinking, tool calls with their diffs and output, plans, usage, modes and options, slash commands, permission requests, and forms. A line needs no code in any app.

**Anything an app doesn’t know is shown, never dropped.** A `session/update` of a kind it doesn’t know, or a content block of a type it doesn’t know, appears as a plain box titled “Unknown content” with its kind and its JSON. To see one, send the example a prompt with the word “unknown” in it. `trestle follow` shows only the kind, in brackets.

A field an app doesn’t know inside an element it does, such as anything in `_meta`, is ignored without a word. So:

- **Use ACP’s elements wherever one fits.** A result sent as a tool call with Markdown in its content looks right everywhere, today.
- **Put extras in `_meta`,** where they can’t get in the way.
- **If you do send a kind of your own,** start its name with an underscore, so it never clashes with one ACP adds, and say anything that matters in a message too.

Lines can’t ship code that draws their own elements.

## Testing it

### By hand

Use a scratch folder as the project, never a real repository, and try each of these:

- A long reply, and cancelling it partway
- A permission request, allowed and then refused, and cancelling the turn while one waits
- Two sessions at once, with a turn running in each
- Closing the session, restarting the runner, and opening it again. It should look the same.
- Switching to a mode with less oversight from a script, which should be refused: `trestle mode <session> <mode> --json`
- Logging out of the harness, then logging in from the app

`trestle status` says whether the runner found the harness and started the agent. When it didn’t, the runner’s log says why, without any session’s content:

- **Mac:** `log show --info --last 10m --predicate 'subsystem == "trestle.runner"'`
- **Linux:** `journalctl --user -u trestle-runner --since -10m`

A broken manifest only shows there, since the runner skips it and goes on with the other lines.

### Seeing the messages

To see what the runner and the agent say to each other, have the manifest start the agent through `tee`:

```json
"agent": {
  "command": "sh",
  "args": ["-c", "tee \"$0/client.log\" | python3 \"$0/agent.py\" | tee \"$0/agent.log\"", "${lineDir}"]
}
```

`client.log` then holds what the runner sent, and `agent.log` what the agent answered. Each start replaces them. They hold everything said in the session, so delete them afterward, and take the `tee` out again.

### Against the fake agent

Trestle’s own tests never start a real harness. They play an exchange recorded from one through a fake agent, [`acptest`](../Runner/internal/acp/acptest/fakeagent.go), which checks that the runner sends each request in turn and gives back what the real agent answered. If your line needs something from the runner that it doesn’t do yet, a recording like this is how to test the change.

A recording is a JSON file of steps, made from the two logs above by putting their messages in the order they were sent:

```json
{
  "description": "What this shows.",
  "runs": [[
    {"from": "client", "message": {"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {}}},
    {"from": "agent", "message": {"jsonrpc": "2.0", "id": 1, "result": {"protocolVersion": 1, "agentCapabilities": {}}}},
    {"exit": 1}
  ]]
}
```

- **A step from the client** is matched by its method, and by its `_meta` if the step has one.
- **`exit`** ends the agent, to test a crash. Each start of the agent plays the next list in `runs`, and the last one again after that.
- **`hold`** waits until the test says to go on.

Take out anything private first: prompts, paths, and account names.

Recordings of a line starting, logging in, and crashing are in `Runner/internal/lines/testdata/`, and `startLine` in `line_test.go` plays them. Recordings of sessions are in `Runner/internal/sessions/testdata/`, and `startCoordinator` in `coordinator_test.go` plays those. Run them all with:

```sh
cd Runner
go test -race ./internal/lines ./internal/sessions
```

## Sharing it

A line is a folder, so anyone can copy it into their own `lines/`. If it includes an adapter, say what it needs installed, and don’t have it download anything when it runs.
