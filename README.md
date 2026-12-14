# Trestle

Trestle is a native front-end for the coding agents you already use. It doesn't run an agent of its own. It drives an existing harness, such as Claude Code, with that harness's own login, settings, and tools, and gives it a fast, polished place to work.

- **The Trestle runner** stays on in the background on a Mac or a Linux computer and runs many sessions at once.
- **The Trestle app** runs natively on macOS, Linux, iPad, and iPhone. It connects to the runner on its own computer, and pairs with runners on other computers over the local network or a VPN such as Tailscale.
- **The `trestle` command** and its terminal interface control runners from a shell, including runners on other computers.
- **Lines** connect Trestle to a harness. Trestle starts with a line for Claude Code, and anyone can write a line for another one.

Trestle is in planning. Nothing here runs yet.

## For agents: sessions on another runner

A session can start, follow, and hear back from a session on another of your computers, through its own computer's runner, without SSH or a key of its own. Every `trestle` command takes `--runner <name>` to act on another runner.

1. **Learn where you are.** `trestle self` prints this session's runner and ID, such as `Clu` and `claude:4f9d2c1e-…`.
2. **Start the session, and say how to report back.** It prints the new session's ID:

   ```sh
   trestle --runner ivy new --cwd ~/git/project "Build the arm64 release. When you're done, send your result back with: trestle --runner clu send claude:4f9d2c1e-… '<your result>'"
   ```

3. **Follow it** until its turn ends with `trestle --runner ivy follow <id>`, or read it later with `trestle --runner ivy show <id>`.
4. **The report arrives as a prompt.** When it comes while this session is in a turn, it waits, and starts a new turn once this one ends.

`trestle search --all <words>` searches every runner at once.

A session acting on another runner can start, prompt, follow, and cancel sessions there. It can't answer a permission request, switch a session to a more permissive mode, delete a session, or change that runner's settings or devices. Those need you.

### Pairing two runners

On the computer whose sessions will be driven, such as Ivy, at its terminal:

```sh
trestle runners allow
trestle pair --for-runner
```

Then, on the other computer, such as Clu, pair its runner with the code that prints:

```sh
trestle pair --as-runner <code>
```

For reports to come back, pair the other way round too. `trestle runners` lists what's paired, and `trestle runners disallow` stops other runners driving this one. [SECURITY.md](SECURITY.md) says what pairing runners allows.
