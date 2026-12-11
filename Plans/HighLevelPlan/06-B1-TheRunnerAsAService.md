# B1. The runner as a service

**Phase B: The runner** · Engine, 1 session

References like §4 point to [00-Info.md](00-Info.md).

- **`trestle runner`** runs in the foreground, logging to standard error, and stops cleanly on a signal.
- **`trestle runner install` and `uninstall`** for development: a LaunchAgent plist on the Mac and a `systemd --user` unit on Linux, with lingering (§4). The Mac plist names the Debug app's bundle ID in `AssociatedBundleIdentifiers`, so privacy prompts go to the app. E1 replaces it with `SMAppService.agent` and removes the development plist.
- **The data directory** (§4), created with permissions only you can read.
- **The store:** SQLite through a pure-Go driver (§3), with explicit migrations, for Trestle's own data.
- **The Unix socket** that local clients use, with the framing from A5. For now it answers the version handshake and a status request.
- **One instance only:** a second runner started for the same user refuses to start and says why.
- **Logs:** decisions, kinds, counts, and durations, never prompts, replies, paths, or project names. On the Mac to the unified log, on Linux to the journal. AGENTS.md says how to read each.

**Done when:** the runner starts at login on Ivy, survives being killed (launchd restarts it), and a test client gets a status answer over the socket.
