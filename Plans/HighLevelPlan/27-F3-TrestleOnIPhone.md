# F3. Trestle on iPhone

**Phase F: iPad and iPhone** · UI, 1–2 sessions, TestFlight

References like §11 point to [00-Info.md](00-Info.md).

Read how Locus Git Gui's iOS version does its quick switcher on iPhone first (`LocusGitGuiIOS/`), and reuse what fits.

- **The dashboard** sized for a phone, with what needs you first.
- **The quick switcher** in the title toolbar, between open sessions (§11).
- **The transcript and the composer** sized for a phone.
- **Files from sessions** (E8), as on iPad.
- **Reading a session,** as on iPad: only while it's the session on screen with the app in the foreground and active, so one left behind the quick switcher or in the background stays unread.
- **Answering a permission request** quickly, from the dashboard without opening the session.
- **Logging in to a harness** on another computer from the phone (§5).
- **Runners and pairing** on iPhone: the runners, their settings, and Add a Runner, in place of F1's No Runners stopgap on the dashboard. F2 shows the runners window as a sheet on iPad, and gave the pairing sheets a navigation bar; check both fit a phone.

**Done when:** on your iPhone you can switch between three open sessions with only the one on screen counted as read, answer a permission request from the dashboard, send a prompt, and complete a relayed Claude login with a separate `CLAUDE_CONFIG_DIR`; and the iPhone items in `TestFlightChecks.md` pass.
- **The iPhone shows the iPad's tab bar for now.** F2 gave each window its tabs (`Tabs/TabbedWindow.swift`); F3 replaces the bar with the quick switcher on a compact width.
