# H4. Alerts, notices, and the list in the TUI

**Phase H: The TUI** · UI, 1 session

References like §9 point to [00-Info.md](00-Info.md). Follows H1’s style.

- **Alerts** when a session needs you, finishes, or fails, while the TUI isn’t the window in use or that session isn’t the one showing. They go through the terminal, so they reach you over SSH: its own notification sequence where it has one (foot and iTerm do), and the bell otherwise. They follow this device’s choice of what to be told (§12), which the app shares.
- **Never twice.** The app and the TUI are one device to a runner, so with both open on one computer only one alerts. Work out which, and how each knows about the other.
- **What an alert says** follows §12. Its text comes from a runner, so it’s cleaned of control characters before it goes in a sequence.
- **While locked,** an alert says only that a session needs you, with no title, if the TUI still hears of it at all. It closes its connections when it locks, so probably it doesn’t. Decide, and say so in the help.
- **Notices,** the apps’ list of what’s wrong or waiting: a runner that can’t be reached, refused this device, or is older or newer; a harness that’s missing, too old, or has an update; and a line that crashed or needs a login. A count shows on the dashboard, and a key opens them, each with what to do about it.
- **Filtering by day:** Today, Yesterday, the last 7 days, or a range, along with a runner or project and the places across the top. The filters in use show above the list, each with a way to clear it.
- **Tabs come back.** The open tabs, their order, and the one showing are kept on this device and opened again after the password. Prompts not sent yet come back too, if they can be kept where only this user can read them. Only IDs and those prompts are kept, never titles or messages. A session that’s gone, or whose runner is, is left out.

**Done when:** with the TUI in the background, on Clu and over SSH from a Mac, a session that needs you alerts once, and not again from the app; a stopped runner and an outdated Claude Code show as notices; the list shows only one chosen day; and quitting and opening the TUI brings back the same tabs.

**Session 1 (2026-12-26):** built all of the above, in `Runner/internal/tui`, with a change to the protocol, the runner, and both apps for “never twice”. The tests cover it. By hand, the list, the notices, and the days were looked at on a fake runner in light and dark, and an alert sent from the TUI showed once in real foot on Clu, in a headless desktop.

**Decisions in session 1:**

- **The runner decides who alerts,** since it already hears whether someone is at each app’s computer. Just before showing an alert, the TUI and the apps ask it (`notifications/shouldShow`, `Protocol/spec.md` §12), and of an app and a terminal, the one you used last shows it. That also covers the Mac app and a TUI over SSH on the same screen, which are different devices. An app stays quiet about a session you’re reading in a terminal. Apps on several computers each alert, as before.
- **The TUI counts as being at a computer** for 2 minutes after you use it, so it holds pushes to your phone back as the apps do.
- **Notifications go through Bubble Tea,** which knows each terminal’s own sequence. A terminal without one gets the bell, and tmux and screen get the bell too, since they can drop a notification. Clicking one opens its session, in terminals that say so.
- **While locked, nothing alerts,** since it isn’t connected. The help says so. Your phone still gets its pushes.
- **Notices** (`w`, or the count at the top right) also include usage limits, folders macOS won’t open, and failed pairings, as in the apps. They replace the yellow lines that were over the list. Logging in and updating Claude Code from a notice wait for H5, so those say how to do it.
- **Days** (`t`) can be picked or typed, such as “Dec 1 to Dec 20”. A search looks only in the chosen days too. Esc clears the last filter first.
- **Tabs** are kept in `terminal-tabs.json`, which only this user can read, saved within a second of a change. A session that hasn’t started comes back only if it has a prompt, and with its folder only when that’s one of the runner’s projects, since a folder’s path isn’t kept. Attachments and changed options aren’t kept.
- **With two TUIs open on one computer,** only the first keeps its tabs. The second starts with none, so a prompt is never in both.

**Checked off (2026-12-26)** after TJ said everything looks good. Alerts in each terminal and over SSH, the notices for a stopped runner and an outdated Claude Code, and tabs coming back weren’t each reported on.
