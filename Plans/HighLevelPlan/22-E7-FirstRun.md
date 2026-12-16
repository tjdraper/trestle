# E7. First run

**Phase E: The Mac app** · UI, 1 session, installed build

References like §4 point to [00-Info.md](00-Info.md).

Until now, a new copy of Trestle opens to a dashboard with nothing in it, and the runner on this Mac starts only once someone finds Turn On in Settings › This Mac. This slice walks a new person from opening the app to their first session, before E8 ships builds to anyone else.

- **A first-run window of its own,** over the dashboard, opening in the middle of the active display and as tall as its steps, up to the screen's height. It opens on the first launch, and again on any launch where the app has no runner at all: this Mac's isn't registered and none is paired. Otherwise it stays away once it's finished or skipped, and Window › Welcome to Trestle brings it back. Settings › This Mac stays where these settings live, and E8's notices catch any that break later.
- **Each step shows its live state,** checked off when it's already done, so a Mac where the runner already runs, such as Ivy, goes straight to the end:
  1. **What Trestle is,** in a sentence or two: it runs your Claude Code sessions in the background on this Mac and your other computers, and you follow them from here or your phone.
  2. **Run the runner at login,** with the same registration as Settings (`LocalRunnerRegistration`). When macOS needs approval in Login Items, the step says so and opens System Settings there, then moves on once the runner is enabled and the app has connected to it.
  3. **Claude Code,** from the Claude line's state on this runner (§5): installed, new enough, and logged in. A missing harness links to Claude Code's install page and checks again, one that's too old names the version needed, and a logged-out one logs in with E1's login flow. A runner waiting on a macOS prompt for iCloud Drive or Files and Folders says to look for that prompt, since that's what makes it report the harness missing. A harness the runner can't find says it wasn't found on the login shell's PATH, naming the shell, rather than that it isn't installed.
  4. **Optional extras,** each skippable: putting the `trestle` command on the PATH, and pairing a runner on another computer.
  5. **Start a session,** which opens a draft tab (E5) on this Mac's runner.
- **Finding Claude Code past the login shell.** The runner finds a harness on the PATH its user's login shell sets up without a terminal (B2), and that misses Claude Code whenever the login shell isn't the one the terminal runs, such as zsh as the login shell with a terminal that starts fish, or when `~/.local/bin` is added only for interactive shells. When `claude` isn't on that PATH, the runner also looks in `~/.local/bin`, where Claude Code's installer puts it, and logs which way it found it. A harness's manifest names such fallback folders, so the Claude line's is the only one that knows about `~/.local/bin`. The line's missing state carries the login shell it asked, for the message above.
- **Using only other computers' runners.** A Skip choice on the runner step leads to pairing instead, for a Mac that only follows sessions elsewhere, such as a laptop following Ivy. Its dashboard then shows the paired runners, and This Mac's runner stays off until it's turned on in Settings.
- **iPad and iPhone** have no runner of their own. Their first run, pairing a runner, comes with F2.

**Done when:** on a Mac where Trestle's runner was never registered, an installed build opens to the first run, which turns the runner on, shows Claude Code's state, and ends in a draft tab whose first prompt starts a session; skipping the runner step leads to pairing; and on Ivy, where everything is set up already, the app opens to the dashboard. A Mac whose login shell is zsh, with `claude` only in `~/.local/bin` and only fish's config adding it, finds Claude Code without any change to the shell. The logged-out case is checked with a separate `CLAUDE_CONFIG_DIR`, never the real login.

## Checking a Mac whose runner was never registered

Ivy can't be that Mac: its runner is registered, and it runs the sessions that build Trestle. A Debug build there has its own bundle ID, so it opens to the first run and shows the steps, but its Turn On would register a second runner, so it isn't pressed.

The check uses a new macOS user account on the laptop. A LaunchAgent, the app's defaults, the Keychain, and Claude Code's login all belong to the account, so a new one has none of them, and nothing in your own account changes:

1. On Ivy, build a Developer ID copy (`Scripts/install-test-build.sh --mac-installed`, run by you, since a session the runner started can't restart it) and copy `Trestle.app` to the laptop's `/Applications`, which every account shares.
2. On the laptop, add a standard user in System Settings › Users & Groups. Its login shell is zsh. Log in to it.
3. **Skip path first:** open Trestle, choose Skip on the runner step, and pair with Ivy from a pairing window your own account's Trestle opens. The dashboard shows Ivy, and This Mac's runner stays off. Pair with a code whose addresses include Ivy's local one, and take your time with macOS's Local Network prompt before allowing it: the first Pair should still succeed. Before the fix in `MessageTransport.swift`, it failed while the prompt was up.
4. **Runner path:** in Settings, forget Ivy and quit. With no runner at all, the next launch opens to the first run again. Turn On, approve in Login Items, and the step checks off once the app connects.
5. **Claude Code missing:** the step says Claude Code wasn't found on zsh's login PATH. Install it with Claude Code's native installer, which puts it in `~/.local/bin`. Make sure `~/.zprofile` and `~/.zshenv` don't add that folder, and add it only in fish's config (`~/.config/fish/config.fish`), so only the fallback can find it. The step checks itself off within a few seconds. `log show --info --last 10m --predicate 'subsystem == "trestle.runner"'` shows `harnessFoundIn=fallbackFolder`.
6. **Logged out:** the new account's Claude Code has never logged in, so the step offers Log In, which runs E1's login flow. This is a separate login from your own, as the plan's rules ask, and `claude auth logout` ends it after.
7. **Start a session:** the draft tab opens on this Mac's runner, and its first prompt starts a session in a scratch folder.
8. Delete the account afterwards, which removes its runner registration and login.

On Ivy, once the installed build is updated, it opens to the dashboard, since its runner is registered.
