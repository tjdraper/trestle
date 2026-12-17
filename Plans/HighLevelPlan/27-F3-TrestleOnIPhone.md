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

## Progress

Session 1 built the phone's layout, seen in the simulator only as far as it can go without a runner:

- **The quick switcher.** At a compact width, such as on iPhone, the tab bar gives way to a menu from the screen's title (`Tabs/QuickSwitcher.swift`), listing the dashboard and the open sessions with their runner and status, with New Session, Close Session, and Close Other Sessions. A session or a new session has a back button to the dashboard, which leaves it open behind. The menu shows on iPad too, since an empty one still draws its arrow. The text size moves into the menu on a phone, and the width control goes, since a phone is narrower than any width.
- **Screens kept.** A phone keeps the screens of only the last 4 tabs in front, besides the dashboard, since tabs pile up behind the switcher and each holds a web view following its session. One further back follows its session again when it comes forward.
- **The dashboard** shows the list first, with Needs You at its top, and the sidebar's places one screen back. Search sits on the list's column, at the bottom on a phone, since on the split view a phone put it with the sidebar.
- **Answering from the dashboard.** A session waiting on a permission request or a form shows Answer in its row, on iPad too. It opens a sheet with the session's bar (`Dashboard/QuickAnswerSheet.swift`), which follows the session without reading it and closes once nothing waits.
- **Narrow layouts.** The composer's controls go on two rows when one doesn't fit, with the pickers above (`Composer/ComposerControlRows.swift`). A permission request's buttons stack when they don't fit side by side. The login sheet has a navigation bar on iPhone and iPad, Settings shows the runners' list first at a compact width with Done on it, and Notices is as wide as the screen there.

Session 2 followed the first TestFlight run on the iPhone:

- **The sidebar's places** show none as chosen on a phone while they're in front, and choosing the one shown already opens it again. Going back to them no longer picks All Sessions, which had sent the dashboard back into it.
- **Hiding the keyboard:** a button beside send while the keyboard is up at a compact width, since the iPhone's keyboard has no key or bar for it.
- **The composer's text** is limited to a third of the room above the keyboard on iPhone and iPad, then scrolls (`Composer/ComposerHeightLimit.swift`). The Mac keeps its limit of 12 lines.
- **Notices** on a phone is a sheet with a title and Done, opening at half height.
- **Pasting an image** copied from the transcript attaches it, rather than pasting its `blob:` address, which a web view copies beside it. Text beside an image still pastes as text.
- **Save to Photos** crashed, since the app didn't say why it adds to the photo library. It does now.
- **The iPhone stays in portrait,** since landscape leaves no room for the composer above the keyboard. The iPad turns as before.
- **Settings › Sessions** has no width on iPhone, whose conversation always runs the screen's width.
- **The transcript at its end** stays there when its view gets shorter, such as when the keyboard comes up, whatever scroll events came with the change. In the simulator the end stayed in view with and without this, so whether it fixes what the iPhone showed is for the next TestFlight run.

Session 3 followed the second TestFlight run:

- **Sessions push on iPhone.** The dashboard's list is the root of a navigation stack, and the session in front is pushed onto it, with the system's slide, back button, and back swipe. The window's tabs are still the open sessions the quick switcher moves between. The iPad keeps its tabs, and a narrow iPad window its own back button.
- **What a window keeps of a session** lives apart from its screen (`Tabs/KeptSessions.swift`): the unsent prompt and its attachments for every open session, and the followed transcript with its web view and scroll position for the last 4 on a phone and every tab on iPad. So a prompt survives the screen being made again, which lost it before.
- **The composer's height** is passed into the editor, which reports no more than the limit and scrolls the rest, rather than a frame around it, which let a long prompt spill over the controls and stretched an empty box. The limit is a quarter of the room on a phone and a third on iPad. Past it, a corner button fills the screen above the controls with the prompt, and sending or the same button shrinks it.
- **Notices crashed** on a phone when the bell was tapped in a working session. iOS turned the popover into a sheet growing out of the bell, and the toolbar drew the bell again as it opened. A phone now shows Notices as a plain sheet.
- **Working** shows with a spinner just above the composer while a turn runs, with how long it has run when the window saw it start.
- **Jump to End** is a glass circle, and jumping stops the transcript gliding after a flick, which went on moving it from where it was.
- **The transcript doesn't zoom** with a pinch or a double tap.
- **Images in the transcript** have the app's own menu for a held touch: Copy, Save to Photos, and Share, which hand over the picture, rather than WebKit's, whose Share sent its `blob:` address.

