# G2. The Linux dashboard, tabs, and windows

**Phase G: The Linux app** · UI, 2 sessions

References like §11 point to [00-Info.md](00-Info.md). Done on Clu.

- **The dashboard,** as E2 has it (§11).
- **Tabs and windows,** as E3 has them, as far as Qt and Hyprland allow, with restoring at launch.
- **Keyboard shortcuts and the command palette,** matching the Mac app's where Linux conventions allow.
- **The runners' window becomes Settings,** opened from the dashboard, with Welcome to Trestle moving from its sidebar to a menu (G1).
- **One running copy of the app,** as Locus Git Gui's `RunningCopy`, so a second launch brings the first forward.

**Done when:** the Linux app on Clu shows sessions on Clu and Ivy, searches them, opens them in tabs, moves a tab to its own window, and restores its windows after quitting.

**Session 1 (2026-12-19):** built and tested on Clu, against Clu's and Ivy's runners. Checked by hand: the dashboard with both runners' sessions, search across both, opening a session in a tab, moving a tab to its own window from the palette and by dragging it, dragging it back, restoring two windows after quitting, a second launch bringing the first forward, starting a scratch session through the folder browser, and pinning, marking unread, renaming, copying, and archiving it.

**Decisions:**

- **Each window holds its tabs,** as in Locus Git Gui, since Wayland doesn't let an app group its windows. `SessionTabs` is a model of windows, and QML makes a window for each of its rows, so the tests drive tabs and windows with neither. The dashboard is a tab like any other, and only one is ever open.
- **Open windows are kept in** `$XDG_STATE_HOME/trestle-app/open-windows.json`, readable only by you: each tab's runner and session ID, which tab was selected, and each window's size. Wayland doesn't say where a window is. A session not started yet isn't kept. Closing the last window quits, and the next launch brings it back.
- **The palette's history,** in `command-palette.json` beside it, holds what was typed and the ID of what was picked, never a session's title.
- **Shortcuts** are the Mac's, with ⌘ as Ctrl and ⌥ as Alt. Two differ: Hide Sidebar is Ctrl+Alt+S, since ⌃ has no second key to map to, and Close Window is Ctrl+Shift+W. F11 is Full Screen. Each is in `App/AppActions.qml`, once, for the menu bar, the context menus, and the palette.
- **A session's tab shows its messages as plain text,** as E2's window did, and says it can't reply, until G3 brings the transcript and composer. It follows the session without opening it in its line, and reads it only while it's the selected tab of the window in front.
- **New Session is a draft tab** with a plain text box for the first prompt, which G3's composer replaces. The folder browser is the Mac's.
- **The running copy** listens on a socket in `$XDG_RUNTIME_DIR/trestle-app`, readable only by you, and takes only the launcher's activation token.

**Left for later:**

- Dragging a favorite into order and deleting a session are tested against a fake runner, but weren't clicked through.
- Merge All Windows keeps the front window's tabs first, as on the Mac, so the dashboard can end up after a session.
- Opening a `trestle://` link, and the Mac dashboard's notices, aren't in any Linux slice yet. Copy Link works.
