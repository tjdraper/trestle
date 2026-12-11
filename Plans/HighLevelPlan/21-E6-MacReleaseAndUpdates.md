# E6. Mac release and updates

**Phase E: The Mac app** · Engine, 1–2 sessions, installed build, needs you

References like §2 point to [00-Info.md](00-Info.md).

Adapted from Locus Git Gui's and Hive's release scripts (`Scripts/release.sh`, `Scripts/sparkle-tools.sh`).

- **`Scripts/release.sh`** for the Mac: a Developer ID build with `trestle` and the Claude adapter inside, notarized, zipped with `ditto -c -k --norsrc --noextattr --noacl --keepParent`, and published to a GitHub release with its appcast (§2). The zip is checked the way `~/.claude/rules/mac/` describes before it's published.
- **Sparkle updates,** with the feed and key from gitignored config. Updating the app updates the runner, which restarts as §4 describes.
- **The app and the runner say when they're different versions,** and the protocol's versioning (A5) decides what still works.
- **Moving to Applications** when opened from somewhere Sparkle can't update.

**Done when:** a release build installs on Ivy and your laptop, updates itself to a newer one, and the runner restarts into the new version.
