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

- **Sessions push on iPhone.** The session in front is pushed with the system's slide, back button, and back swipe. The window's tabs are still the open sessions the quick switcher moves between. The iPad keeps its tabs, and a narrow iPad window its own back button.
- **What a window keeps of a session** lives apart from its screen (`Tabs/KeptSessions.swift`): the unsent prompt and its attachments for every open session, and the followed transcript with its web view and scroll position for the last 4 on a phone and every tab on iPad. So a prompt survives the screen being made again, which lost it before.
- **The composer's height** is passed into the editor, which reports no more than the limit and scrolls the rest, rather than a frame around it, which let a long prompt spill over the controls and stretched an empty box. The limit is a quarter of the room on a phone and a third on iPad.
- **Notices crashed** on a phone when the bell was tapped in a working session. iOS turned the popover into a sheet growing out of the bell, and the toolbar drew the bell again as it opened. A phone now shows Notices as a plain sheet.
- **Working** shows with a spinner just above the composer while a turn runs.
- **Jump to End** is a glass circle, and jumping stops the transcript gliding after a flick, which went on moving it from where it was.
- **The transcript doesn't zoom** with a pinch or a double tap.
- **Images in the transcript** have the app's own menu for a held touch: Copy, Save to Photos, and Share, which hand over the picture, rather than WebKit's, whose Share sent its `blob:` address.

Session 4 followed the third TestFlight run:

- **One navigation stack on iPhone:** the places, the sessions there, which a phone opens on, and the session in front. A split view folded into a stack, with a stack of its own inside for sessions, went back two screens at once.
- **The iPhone's composer** is a pill of glass over the transcript's foot, with the context ring, +, and the start of an unsent prompt (`Composer/PhoneComposer.swift`). Tapping it opens the composer on a glass panel with the keyboard. A swipe down its grabber, hiding the keyboard, or sending puts it back, and its corner button grows it to all the room above the keyboard and back. The transcript runs the whole height of the screen, with room under its end for what floats over its foot (`--bottom-inset`). The iPad and the Mac keep the composer under the transcript.
- **Formatting:** a button beside + shows a bar of Markdown formatting, on every platform, and the device remembers it (`Composer/FormattingBar.swift`, `Composer/MarkdownFormatting.swift`). Bold, italic, and code wrap the selection or take the markers off, the lists and quote prefix each line, a code block fences the lines, and a link puts the cursor where the address goes. ⌘B, ⌘I, and ⌘E work with the bar hidden.
- **The composer's limits come from where UIKit put the screen,** found with the keyboard, rather than from SwiftUI measuring it. Measuring the screen while the iPhone's floating composer was sized from what was measured never settled, and left the composer in the screen's corner.
- **Model and effort:** the runner gives a client opening a session its mode and options as they are now. It kept the line's answer from loading the session, and the Claude adapter announces no change it makes on request, so an app opening the session later showed Opus and medium while the session went on with Haiku and low. This needs the runner on Ivy updated.
- **A kept transcript's web view** is held by a host on screen, which takes it back from a screen being taken down, and shows the session the quick switcher moves to rather than the last one. That's the likely cause of a transcript coming up blank, which wasn't reproduced.
- **Scrolling a transcript on a touch screen:** a finger on it lets go of the end, so it doesn't fight a reply streaming in, and a jump to the end holds through any glide until something moves it. While a session opens with only its end drawn, room is kept above it, so it scrolls from the first frame, and the page under it no longer bounces.
- **How long a turn has run** comes from the runner, which sends when the turn under way started (`turnStartedAt`, `Protocol/spec.md` §8 and §9), so every device shows the same time whenever it opens the session. Each window kept its own before, and the iPhone, which makes a session's screen again each time, often had none. This needs the runner updated too.

Session 5 followed the fourth TestFlight run:

- **The iPhone's pill** has the context ring at its right end, and a new session has the same composer, as a pill until it's tapped.
- **Putting the composer away:** a swipe down anywhere on the panel but its text, or down the transcript until the finger reaches the composer, as in Messages, so reading back while typing leaves it up. The keyboard button is gone. The web view's own setting for this needs the page to scroll, and the transcript scrolls inside the page, so `TranscriptHost` watches the drag itself.
- **The panel's size** comes only from the screen (`PhoneFloatingFoot`), and in full screen the text is laid out last, from what everything else leaves. It could come out taller than its room, over the title bar, which the keyboard's reader then measured as a taller screen.
- **The composer's round buttons** are one size whatever their symbol (`ComposerCircleButtonStyle`), on iPad too, and the panel has less room around its grabber, with the runner and folder in line with the text.
- **The formatting button** stays put as its bar opens and closes. A tap animates the button it was on, which slid in alone from where it had been in a composer of the other height.
- **Mode, model, and effort** reach every device with the session open when one changes them. The runner sends the change as ACP's own update, which the Claude adapter leaves out. This needs the runners updated.
- **Following the end:** sending jumps to the end and follows the reply, a message that changes height, such as once its image loads, keeps the end in view, and on a touch screen only a finger, a trackpad, or a glide from one lets go of it, so the keyboard and the composer coming and going don't.
- **Still open:** the app froze once on the iPhone while a session was working, and its crash report hasn't reached App Store Connect. The panel and the keyboard's reader could feed each other, which is fixed, but nothing yet says that was it. A transcript also showed blank twice in the simulator while it was starting up, and not once in 56 opens after.

Session 6 fixed how the transcript scrolls at its ends, found in the fourth TestFlight build (2026.2 (9)):

- **Bouncing at either end:** iOS lets a scroll run past the end or the top and bounces it back, and the transcript set its position on every frame meanwhile, so the two pulled against each other. Now a person's scroll finishes on its own. A reply streaming in shows during the bounce, and the transcript goes back to following the end a tenth of a second after the list comes to rest. Films of swipes in the simulator, measured frame by frame, showed the old build turning back and forth up to 23 times in one bounce, and the new one turning once.
- **A scroll that stops just short of the end** stays where it stopped until there's more to show, rather than snapping down.
- **The Mac** shares this code, and its scrolling was tried by hand afterwards. The Linux app will get it with its transcript (G3).

Every check in `TestFlightChecks.md` passed on TestFlight 2026.2 (10), which finishes F3. The freeze from session 5 wasn't seen again, and its cause was never confirmed.
