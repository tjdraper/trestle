# E3. Tabs and windows

**Phase E: The Mac app** · UI, 1–2 sessions

References like §11 point to [00-Info.md](00-Info.md).

Read how Locus Git Gui does its windows and tabs first, and reuse what fits.

- **Sessions open in tabs** (§11), with the dashboard reachable from every window.
- **Dragging a tab out** to a new window, and between windows.
- **Restoring** windows and tabs at launch.
- **Each tab shows its session's state:** working, waiting on you, finished, or a problem.
- **Keyboard shortcuts** for moving between tabs and windows, and a command palette.

**Done when:** sessions open in tabs, a tab dragged out becomes its own window, and windows and tabs come back after quitting.

## The design

**Tabs are macOS's own window tabs,** as in Locus Git Gui. The dashboard and each session are windows that share one tabbing identifier, so macOS handles dragging a tab out to a new window and between windows, merging all windows, and the tab bar. Trestle adds none of that itself.

- The dashboard is the main window's first tab, and sessions open as tabs beside it. A session gets a window of its own only when its tab is dragged out, or moved with Move Tab to New Window.
- Opening a session adds it after the last tab of the window in front. A session that's already open brings its tab forward instead of opening a second copy.
- Window › Show Dashboard (⌘0) and a toolbar button in every session tab bring the dashboard forward. Once its tab is closed, ⌘0 opens it again as the first tab of the window in front.
- The tab bar's + button opens New Session in a tab of its own, which the session replaces once it starts, until E5 makes it a draft tab. ⌘N still opens it as a sheet on the dashboard.
- Settings and sheets are never tabs.
- On the Mac, the dashboard's sidebar is a pane under the tab bar, drawn with the system's sidebar material, so the tab bar keeps the same width on every tab. A split view's sidebar would run the window's full height and push the tab bar to its right. The pane resizes from its divider, hides with View › Hide Sidebar (⌃⌘S) or the toolbar button, and remembers its width and whether it's shown.

**Restoring** follows "Close windows when quitting an application" in System Settings, as Locus Git Gui does. Each session window records only its runner and session ID, and macOS keeps its frame, screen, and tab group. SwiftUI restores the dashboard's window apart from that group, so the app remembers which group the dashboard was in at quit and puts it back as that group's first tab. A session that's gone since the last launch stays closed. A runner that can't be reached yet opens its tabs anyway, and they wait for it.

**Each tab shows its session's status** next to its title, as the dashboard names it: Working, Needs You, Unread, In Terminal, or a problem.

**A background tab doesn't read its session.** The runner counts a session read while an app following it says a person is at it, so today a tab behind another would read a session nobody looked at. A client gets a way to follow a session without reading it, and the app reads a session only while its tab is the selected one in a window that's on screen. This changes the protocol and the runner, and installing the new runner restarts it on Ivy and Clu.

**Shortcuts:**

| Command | Shortcut |
| --- | --- |
| Show Next Tab, Show Previous Tab | ⌃Tab, ⌃⇧Tab (macOS's own) |
| Select tab 1 to 8, the dashboard first | ⌘1 to ⌘8 |
| Select the last tab | ⌘9 |
| Show Dashboard | ⌘0 |
| Close Tab | ⌘W |
| Cycle through windows | ⌘\` (macOS's own) |
| Command Palette | ⌘P |

**The command palette** works as Locus Git Gui's: every menu command enabled for the window in front, read from the menu bar so there's no second list to keep, plus going to any open tab or any session by its title.

**The order of the work:**

1. Following without reading: the spec, fixtures, runner, TrestleKit, and the CLI.
2. Installing the new runner on Ivy and Clu, only with your go-ahead.
3. Session windows as tabs, opening into the front window, and the dashboard command.
4. Restoring windows and tabs.
5. The tab status, the shortcuts, and the palette.
