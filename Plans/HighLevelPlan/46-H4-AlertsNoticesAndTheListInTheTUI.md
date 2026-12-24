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
