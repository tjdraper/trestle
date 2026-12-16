# E9. Mac release and updates

**Phase E: The Mac app** · Engine, 1–2 sessions, installed build, needs you

References like §2 point to [00-Info.md](00-Info.md).

Adapted from Locus Git Gui's and Hive's release scripts (`Scripts/release.sh`, `Scripts/sparkle-tools.sh`).

- **`Scripts/release.sh`** for the Mac: a Developer ID build with `trestle` and the Claude adapter inside, notarized, zipped with `ditto -c -k --norsrc --noextattr --noacl --keepParent`, and published to a GitHub release with its appcast (§2). The zip is checked the way `~/.claude/rules/mac/` describes before it's published.
- **Sparkle updates,** with the feed and key from gitignored config. Updating the app updates the runner, which restarts as §4 describes.
- **The app and the runner say when they're different versions,** and the protocol's versioning (A5) decides what still works.
- **Moving to Applications** when opened from somewhere Sparkle can't update.
- **A runner left behind by an update by hand.** Replacing `Trestle.app` without Sparkle, such as dragging in a downloaded copy, leaves launchd running the old runner until something restarts it. On launch, and when it reconnects, the app compares the version and build of this Mac's runner with the one it carries, and asks when the runner is older, or was registered from a copy of the app somewhere else: a dialog naming both versions, saying that a turn under way finishes first, with Update Now and Later. Updating restarts the runner from this copy as a Sparkle update does, and registers it again when it pointed at another copy, walking through Login Items approval if macOS asks for it. Restarting the user's own LaunchAgent needs no password. Later leaves it among the notices.
- **Knowing when a harness is out of date.** Claude Code says so only in its terminal interface, which Trestle doesn't run. About once a day, each runner compares the version of each line's harness with the latest release the harness publishes, from where the harness's own updater looks, and reports a newer one with the line's info. Settings shows "Update available" beside that runner's harness, with an Update button that runs the harness's own updater on that runner (`claude update`) and checks the version again after. Nothing updates without a person choosing to.
- **A notices area in the toolbar,** as Locus Git Gui has, for the dashboard and session windows: what needs attention across every runner, the latest first, each with its buttons, in a panel that opens from the toolbar and shows a count while it holds any. It holds what's wrong with a runner or the app, which would otherwise go unseen, and leaves a single session's news, such as a permission request or a finished reply, to the dashboard's Needs You and the tab badges. Its notices:
  - A Trestle update, from Sparkle, in place of Sparkle's own window.
  - A harness update, as above.
  - A runner waiting on a macOS prompt nobody sees, such as access to iCloud Drive or Files and Folders, until which it reports its harness missing.
  - A folder sessions can't use until someone allows it.
  - A runner that isn't set to run at login, or that Login Items turned off.
  - A harness that's missing, older than its line's minimum, or logged out, with a button to log in.
  - A runner that can't be reached.
  - The app and a runner on versions that no longer work together.
  - A runner whose key changed, which Trestle won't connect to until it's paired again.
  - Failed pairing attempts on a runner.
  - A line that keeps crashing and restarting.
  - A harness at its usage limit, with when it resets.
  - On iPad and iPhone, a TestFlight build about to expire (F5).

**Done when:** a release build installs on Ivy and your laptop, updates itself to a newer one, and the runner restarts into the new version; a copy replaced by hand asks to update its runner, and does; and a runner with an older Claude Code shows a notice in the toolbar whose Update button brings it to the latest version.

## Progress

The first session did the engine part:

- `Scripts/release.sh`, with `--rehearsal` for trying an update on one Mac, `Scripts/sparkle-tools.sh`, and `Scripts/README.md`. The feed is `docs/appcast.xml` on GitHub Pages, and the release notes are in `docs/release-notes/`.
- Sparkle in the app (`Apple/Trestle/Updates/`), with Check for Updates… in the app menu, and Move to Applications at launch.
- `runner/status` gives the runner's `build`, and its `app` to clients on the Unix socket. `runner/restart` lets the turns under way finish, for up to 10 minutes, refuses new ones with `restarting` (1006), then exits for launchd or systemd to start the new build.
- After a Sparkle update, the relaunched app restarts the runner without asking. A copy replaced by hand asks, with Update Now and Later (`Runners/ThisMac/RunnerLeftBehind.swift`).
- Each runner checks the harness's latest release once a day, from the manifest's `harness.update.latest`, and `line/harness/update` runs its updater, needing a person. Settings shows "Update available" with an Update button.

A rehearsal update on Ivy found that a runner built before this slice reports no build or app, and doesn't know `runner/restart`. The app now treats such a runner as older, and restarts it with `launchctl kickstart -k`. It also found that a runner left behind loses the folder access macOS gave Trestle.app once the app is replaced, so sessions under it can't read a removable volume until it restarts.

The second session built the notices area (`Apple/Trestle/Notices/`), a bell with a count in the dashboard's and session windows' toolbars, opening a panel:

- Sparkle's scheduled update waits there through gentle reminders, in place of its window. The runner's restart progress, a failed restart, and "Later" on the runner dialog are there too.
- The runner now sends what the rest of the list needs: each line's `quota`, ACP's own, passed through from the Claude adapter's `quota/status`; `pairingFailures` in `runner/status`, with `runner/changed`; and each project's `access`, `denied` or `waiting` on a macOS prompt, checked every 5 minutes (spec §6 and §7, fixture 21).
- A runner on a protocol version the app doesn't speak is now its own status, `incompatible`, rather than unreachable.
- The dashboard's Needs You no longer lists line problems, which are notices now. Updating a harness from Settings or a notice shares `HarnessUpdates`.
- Checked in a Debug build on Ivy: the bell, its count, and a real "Claude 2.1.348 is available on Ivy" notice.

2026.1 was released on 2026-12-16, and the done-when checks passed on Ivy and the laptop: it updated itself, the runner restarted into the new version, a copy replaced by hand asked to update its runner, and the Claude Code notice's Update button brought it to the latest version. Clu's runner was updated to the same build.

On Clu, mise installs Claude Code, and `claude update` declines a copy a package manager installed while still exiting with success. The runner now treats an update that leaves the version unchanged while a newer release is out as failed, so the notice shows the harness's own explanation.

Follow-ups:

- A harness installed by a package manager can't be updated from Trestle, since Trestle runs only the harness's own updater. On Clu that's mise, whose `minimum_release_age` also holds back releases the runner already reports as out, so the update notice stays until mise allows the newest release.

- The runner checks every project's folder at start, so a Mac whose projects include a folder Trestle.app was never allowed to open sees macOS's prompt then, naming Trestle. That's when someone can answer it, but it may come as a surprise.
- `runner/changed` isn't sent when failed pairings age out of the day the runner counts, so the app drops ones over a day old itself.
- `socket/network.go` logs the address of a refused pairing attempt, which predates this slice.

- The Claude line compares with the `latest` channel. A Mac set to Claude's `stable` channel (`autoUpdatesChannel`) would be offered a release `claude update` doesn't install.
- `Scripts/build-runner-linux.sh` doesn't set the runner's build yet (G5).
