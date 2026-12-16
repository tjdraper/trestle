# E7. Mac release and updates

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
