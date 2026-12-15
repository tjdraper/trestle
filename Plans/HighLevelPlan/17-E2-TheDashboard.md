# E2. The dashboard

**Phase E: The Mac app** · UI, 1–2 sessions

References like §11 point to [00-Info.md](00-Info.md).

- **Every runner's projects and sessions** in one place (§11), worked out with you, with Locus Git Gui's dashboard as a starting point.
- **What needs you first:** permission requests, forms, finished sessions, and login problems.
- **Organizing:** pins, and renaming (through the harness's title, §6).
- **Narrowing:** by runner, project, line, status, and day or range of days.
- **Search** across every runner at once, merging results, and opening a session at the matching message (B5).
- **Starting a session:** choosing a runner, a project or a new folder (browsing the runner's folders, B6), and a line.

**Done when:** the dashboard shows your real sessions on Ivy and Clu, search finds them, and starting a session opens it.

**What E2 found:**

- The dashboard is a sidebar of Needs You, Pinned, and each runner with its projects, beside a list grouped by day. Renaming a session edits its title in place in the list. It's the app's main window, and E1's runners moved to Settings.
- Choosing a folder on a runner works as Locus Git Gui's Open over SSH does: a path field with `~` for the runner's home folder, the folders in the typed part listed below and filtered by what follows its last `/`, and Return choosing the path as typed.
- Folders for grouping sessions were built, then dropped from the app, since "folder" already means a project's directory (§16).
- Which finished sessions you've seen is kept on each device, since the runner keeps only pins. A session's `updatedAt` can move a fraction of a second after its turn ends, so the record allows 10 seconds.
- The apps call a line an agent, and show a choice of agent only once a runner has more than one. "Line" stays the word in the code, the protocol, and the CLI.
- Search runs on every runner at once, and runners' ranks don't compare, so results interleave each runner's best, then each one's second best.
- After a new signed build, the CLI's first `--runner` call waits on a keychain prompt for the runner's device key, and hangs with nobody at the screen until someone answers it.

**Follow-ups:**

- Sessions open in a plain window of their messages' text. E3 makes them tabs, and E4 draws them in the transcript.
- New Session is a sheet with a plain text box for the prompt. E5 replaces it with a draft tab.
- A runner lists projects with no sessions, and two projects can share a folder name, such as Ivy's two `scratch` projects, which the sidebar shows alike apart from the path in their help tag.
- Pinning and the filters were built and tested against the fixtures, but not yet clicked through by hand.
