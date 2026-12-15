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

- The dashboard is a sidebar of favorite projects, Needs You, Pinned, Archived, and each runner with its projects, beside a list grouped by day. Renaming a session edits its title in place in the list. It's the app's main window, and E1's runners moved to Settings.
- Choosing a folder on a runner works as Locus Git Gui's Open over SSH does: a path field with `~` for the runner's home folder, the folders in the typed part listed below and filtered by what follows its last `/`, and Return choosing the path as typed.
- Folders for grouping sessions were built, then dropped from the app, since "folder" already means a project's directory (§16).
- Read state, archive, and favorite projects with their order live on the runner, so every device sees the same. The runner works out `unread` and `archived` for each session itself. A session is read while a connection that said a person is at it follows it, so an agent or another runner following it never reads it. Opening a session clears Mark as Unread, while a window following it again after a reconnect sends `after` and leaves the mark. A session's `updatedAt` can move a moment after its turn ends, so unread and archive allow 10 seconds.
- A problem names itself in the list: Failed, Needs Login, Token Limit, or Turn Limit. A session's last failed turn comes in its summary's `error`, as `session/state` carries it.
- Session shortcuts are off while the search field or a rename has the cursor, since ⌘⌫ there deletes text, not the session.
- The CLI marks sessions with `trestle mark` and favorites projects with `trestle projects favorite`, and `trestle sessions` leaves archived sessions out unless given `--archived`.
- The apps call a line an agent, and show a choice of agent only once a runner has more than one. "Line" stays the word in the code, the protocol, and the CLI.
- Search runs on every runner at once, and runners' ranks don't compare, so results interleave each runner's best, then each one's second best.
- After a new signed build, the CLI's first `--runner` call waits on a keychain prompt for the runner's device key, and hangs with nobody at the screen until someone answers it.

**Follow-ups:**

- Sessions open in a plain window of their messages' text. E3 makes them tabs, and E4 draws them in the transcript.
- New Session is a sheet with a plain text box for the prompt. E5 replaces it with a draft tab.
- A runner lists projects with no sessions, and two projects can share a folder name, such as Ivy's two `scratch` projects, which the sidebar shows alike apart from the path in their help tag.
- Favorites, their order, Mark as Read and Unread, Archive, Open, the Session menu, and the status filter's choices were checked by hand between the Mac app and Clu's CLI acting on Ivy. Pin, Rename, Copy Resume Command, Delete, and the problem labels weren't clicked through, since no turn failed while checking.
- The iPad and iPhone show the same read state once F2 and F3 build their dashboards.

## Session 2

Feedback on the first session's dashboard: favorite projects, a menu command for every action, statuses that say what they mean, and archiving. Favorites, read state, and archive are Trestle's own data, so they live on the runner and sync between devices, which changes the protocol.

**Favorite projects:**

- A Favorites section sits at the top of the sidebar, above the runners, with the favorites grouped by runner.
- Each runner's favorites keep the order you drag them into, and the order syncs, since the runner keeps it.
- A runner's own project list still shows every project, favorite or not.

**A menu command for every action:**

- Every action the app can take has a menu command, and a shortcut where one fits.
- A Session menu holds every session action, for the sessions selected in the list: Open, Rename, Pin, Mark as Unread or Read, Archive or Unarchive, Copy Resume Command, and Delete. The list's context menu offers the same commands.
- Shortcuts all use ⌘, and work from anywhere in the window, so typing in the search field or a name never triggers one. No single-key shortcuts.
- Proposed shortcuts, to settle before building:

  | Command | Shortcut |
  | --- | --- |
  | New Session | ⌘N |
  | Open | ⌘O |
  | Rename | ⌘⇧R |
  | Pin or Unpin | ⌘⇧P |
  | Mark as Unread or Read | ⌘⇧U |
  | Archive or Unarchive | ⌘⇧A |
  | Copy Resume Command | ⌘⇧C |
  | Delete | ⌘⌫ |
  | Add Project to Favorites | ⌘D |
  | Search | ⌘F |

**Statuses that say what they mean:**

- A session shows at most one status: **Working** while a turn runs, **Needs You** for a permission request or a form, **Unread** when its last turn ended after you last read it, **In Terminal** while a terminal has it open, or a **problem**.
- A problem is a failed turn, a login problem, or a turn stopped by the token or turn limit. A turn you cancelled isn't one.
- Open and Closed stop showing. They say whether the runner holds the harness's process, which is the runner's business, not yours.
- Finished becomes **Unread**. Opening a session reads it.
- **Mark as Unread** sets a session unread until you open it again, on any device, so you come back to one you've read but haven't dealt with. Leaving its window open doesn't clear the mark. **Mark as Read** clears it without opening the session.
- Read state lives on the runner and syncs between devices, replacing the record each device kept for itself (`SeenSessions`).
- Needs You, in the sidebar, gathers every session with a request, a form, a problem, or unread messages. The status filter's "Waiting on You" becomes "Needs You".

**Archiving:**

- Archive takes a session out of the list without deleting it. The flag is Trestle's own, kept on the runner. Claude's desktop app has an archive too, but it keeps it where Claude Code's transcripts don't, so the two can't share it.
- Any new activity unarchives a session, a turn run in a terminal included.
- Archived sessions show under an Archived place in the sidebar, and in search.

**Left as they are:** Claude's `--resume` picker doesn't list sessions Trestle started, since Claude tags their transcripts as the SDK's, and Trestle never rewrites a harness's files (§6). Forking stays later work (§16).

**The order of the work:**

1. The spec and fixtures: a favorite flag and order on projects, read state, and archive.
2. The runner's store and handlers, with a migration, and unarchiving on new activity.
3. TrestleKit and the CLI.
4. Installing the new runner on Ivy and Clu, which restarts them, so only with your go-ahead.
5. The app: the Favorites section, the Session menu and shortcuts, the statuses, Mark as Unread, and Archived.

**Done when:** favorites with their order, read state, and archive sync between the Mac and another device on the same runner, every session and project action is in a menu with a shortcut, and the list shows only the statuses above.
