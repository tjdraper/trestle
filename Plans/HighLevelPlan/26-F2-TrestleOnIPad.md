# F2. Trestle on iPad

**Phase F: iPad and iPhone** · UI, 1–2 sessions, TestFlight

References like §11 point to [00-Info.md](00-Info.md).

Read how Locus Git Gui's iOS version does tabs on iPad first (`LocusGitGuiIOS/`), and reuse what fits.

- **The dashboard and sessions in tabs** (§11), sized for iPad, with a hardware keyboard's shortcuts.
- **The composer** with the software keyboard, attachments from Photos and Files, and dictation through the system's own.
- **The native bar** for permission requests and forms (E4).
- **Files from sessions** (E8), previewed with Quick Look and saved to Files or shared.
- **Reconnecting** after the app was in the background, from where it left off (§7).
- **Reading a session,** by the Mac's rule (E3): a session counts as read only while it's the selected tab, in a scene that's in the foreground and active. Switching tabs, sending the app to the background, or locking the iPad stops reading it, and a session left in another tab or window stays unread. Today the iPad never reads a session, so one read only there stays unread everywhere.
- **Runners and pairing** on iPad: the runners, their settings, and Add a Runner, in place of F1's No Runners stopgap on the dashboard. The runners window and first run are Mac-only today, and the pairing sheet still has the Mac's layout, whose buttons don't suit a touch screen.

**Done when:** on your iPad you can open a session on Ivy and one on Clu in tabs, send a prompt with a photo attached, answer a permission request, search across both runners, see a session read on the iPad clear its unread mark on the Mac, and pick up where you left off after the app was in the background; and the iPad items in `TestFlightChecks.md` pass.

## Progress

Session 1 built the window and the connection:

- **Tabs.** Each iPad window holds its tabs as its scene value (`Tabs/WindowTabs.swift`), so iPadOS restores them: the dashboard first, as on the Mac, then sessions and drafts. `Tabs/TabbedWindow.swift` keeps a tab's screen alive behind the others and disables it, so the buttons in a hidden session's bar don't take Return. Values for the menu bar come only from the tab in front (`focusedSceneValueInFront`). The menu bar has Close Tab (⌘W), Close Window (⌘⇧W), Show Dashboard (⌘0), ⌘⇧] and ⌘⇧[, ⌘1 to ⌘9, and Bigger and Smaller text. ⌃Tab isn't used, since iPadOS takes it to move the focus, and the system's Close is replaced, since it took ⌘W for the window.
- **Reading** follows the Mac's rule: the tab in front, in an active scene. One session open in two iPad windows is followed once, and read while either window reads it (`Runners/SessionViewers.swift`).
- **Reconnecting.** Back from the background, each runner's connection is checked at once, and replaced when it doesn't answer within 5 seconds. Followed sessions pick up from their last position.
- **Settings and pairing.** The runners and their settings open as a sheet from the sidebar's gear, a runner's context menu, or a notice. Add a Runner and Pair a Device put their buttons in a navigation bar on iPad.

Session 2 built the composer and files:

- **The composer** uses the Mac's Markdown editor, rebuilt on `UITextView` (`Composer/UIKitMarkdownEditor.swift`), with the highlighter shared between them. A hardware keyboard's Return sends, as on the Mac; the software keyboard's Return adds a line. It takes the keyboard when a tab opens only when there's a hardware keyboard, since the software one would cover the transcript. Dictation is the keyboard's own.
- **Attachments** come from the Photo Library, as JPEG at most 2,048 pixels on a side, since photos are often HEIC and larger than the runner takes into a prompt, and from Files, copied while the app may read them. A pasted image attaches.
- **Files from sessions:** tapping a path shows an edit menu with Quick Look, Save to Files, Share, and Copy Path.
- **Text size** starts at 17 points on iPad and iPhone, the system's body size there, rather than the Mac's 13.

The simulator can't pair, and the composer shows only with a connected runner, so none of session 2 was seen running before TestFlight.

Session 3 followed the first TestFlight run:

- **Each tab's toolbar sits above the tab bar,** as the Mac's does, on a solid bar, since the transcript is a web page whose scrolling draws no edge under glass. The tab bar is a top inset under each screen's toolbar (`showsTabBar()`), in the dashboard's list column. Session tabs have the conversation width and text size controls there.
- **The transcript takes the iPad's colors,** so the composer's background matches it in dark mode.
- **Only a docked keyboard moves the composer** (`Composer/DockedKeyboardAvoidance.swift`, from Locus Git Gui). The keyboard's shortcut bar has a button to hide it, and swiping down the transcript hides it.
- **Touch-sized controls:** bordered menus for mode, model, and effort, a bordered +, a larger send, bordered buttons in the permission bar with the default one prominent, and bordered runner and folder buttons on a new session.
- **The context popover** sizes to its content and opens above the ring.
- **A suggestion's key is a button** on iPad, reading "Use" without a hardware keyboard.
- **The folder chooser** is a sheet on iPad (`NewSession/FolderPickerSheet.swift`): a path field, the runner's projects, and browsing folder by folder. (Since 2026-12-21, the iPad has the Mac's lists. The iPhone lists the projects in the window, and its sheet, now `NewSession/FolderBrowserSheet.swift`, only browses.)
- **Tab shortcuts:** ⌘W closes a tab in place of the system's Close, ⌘⇧W closes the window, and ⌘⇧] and ⌘⇧[ move between tabs, since iPadOS takes ⌃Tab for focus.
- **Runner Settings** from a runner's context menu opens Settings at that runner, on the Mac too.
