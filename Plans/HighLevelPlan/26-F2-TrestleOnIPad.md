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

- **Tabs.** Each iPad window holds its tabs as its scene value (`Tabs/WindowTabs.swift`), so iPadOS restores them: the dashboard first, as on the Mac, then sessions and drafts. `Tabs/TabbedWindow.swift` keeps a tab's screen alive behind the others and disables it, so the buttons in a hidden session's bar don't take Return. Values for the menu bar come only from the tab in front (`focusedSceneValueInFront`). The menu bar has Close Tab (⌘W), Show Dashboard (⌘0), ⌃Tab and ⌃⇧Tab, ⌘1 to ⌘9, and Bigger and Smaller text.
- **Reading** follows the Mac's rule: the tab in front, in an active scene. One session open in two iPad windows is followed once, and read while either window reads it (`Runners/SessionViewers.swift`).
- **Reconnecting.** Back from the background, each runner's connection is checked at once, and replaced when it doesn't answer within 5 seconds. Followed sessions pick up from their last position.
- **Settings and pairing.** The runners and their settings open as a sheet from the sidebar's gear, a runner's context menu, or a notice. Add a Runner and Pair a Device put their buttons in a navigation bar on iPad.

Left for session 2: the composer (the Markdown editor on UIKit, attachments from Photos and Files, dictation), files from sessions (Quick Look, Save to Files, Share), and the TestFlight checks. Ivy has no Simulator app, so the simulator can only be launched and screenshotted, not driven, and it can't pair. Everything with a runner is checked in TestFlight.
