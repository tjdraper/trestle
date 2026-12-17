# Checks for TestFlight

What a simulator can't show and has to be tried on a real iPhone or iPad, in a TestFlight build. TestFlight builds are Release builds, so they also answer anything about the Secure Enclave, Face ID, the camera, local network access, and push notifications. Simulators have no Secure Enclave, so they show layouts but can't pair or sign in. The first TestFlight build comes from F1.

Add a check here whenever a slice leaves one, with the slice it came from. Check it off once it's been tried, and note anything that failed in the slice it belongs to.

- [x] **F1:** The TestFlight build installs on the iPhone and opens, with Trestle's icon on the Home Screen.
- [x] **F1:** The same on the iPad.
- [x] **F1:** TestFlight shows the project's version and the build number the release script printed, with no export compliance question.
- [x] **F1:** With no runners, the dashboard shows No Runners. Add a Runner… pairs with Ivy's runner over Tailscale from a code pasted from Pair a Device on the Mac, and Ivy's sessions show. The same on the iPad.
- [x] **F1:** After the app is closed and opened again, Ivy's runner is still there and connects, since its keys are in the Secure Enclave and the Keychain.
- [ ] **F1:** The first time Trestle reaches a runner by a LAN address, iOS asks for local network access with Trestle's explanation. Allowing it lets the connection through, and turning it off in Settings › Privacy & Security › Local Network stops it. A Tailscale address never asks.
- [x] **F2:** On the iPad, opening a session from the dashboard opens it in a tab, with the dashboard as the first tab. Opening it again brings its tab forward. Tabs reorder by dragging, close with their button, ⌘W, or their menu, and come back after the app is quit and opened again.
- [x] **F2:** With a hardware keyboard, ⌘N starts a session in a new tab, ⌘0 shows the dashboard, ⌘1 to ⌘9 and ⌘⇧] and ⌘⇧[ move between tabs, ⌘W closes a tab and ⌘⇧W the window, and Return in a permission request answers only the tab in front. The menu bar lists the tab commands.
- [x] **F2:** A session read in the iPad's front tab clears its unread mark on the Mac. One left in a tab behind another, or open while the iPad is locked or in another app, stays unread.
- [x] **F2:** After a few minutes in the background, the app reconnects to Ivy and Clu within a few seconds of coming back, and an open session shows what happened meanwhile without starting over.
- [x] **F2:** Settings, from the gear in the sidebar, lists the runners with their lines, devices, and settings. Pair a Device and Add a Runner have their buttons at the top, and pairing works from them.
- [x] **F2:** On the iPad, the composer highlights Markdown as it's typed, code blocks included, and the software keyboard's Return adds a line. With a hardware keyboard, Return sends, Shift-Return adds a line, and Return inside a code block adds a line. A smart quote typed inside backticks stays straight.
- [x] **F2:** The composer’s + attaches a photo from the Photo Library and a file from Files. Each shows a chip with a thumbnail or icon, and the prompt sends with them. A photo arrives as a JPEG Claude can see. Pasting a copied image attaches it.
- [x] **F2:** Typing / lists the session's commands and @ lists project files. Tapping one completes it, and with a hardware keyboard the arrows, Return, Tab, and Escape work the list.
- [x] **F2:** Dictation from the keyboard's microphone types into the composer.
- [x] **F2:** A permission request in a session shows in the bar above the composer, and answering it there works.
- [x] **F2:** Tapping a file path in the transcript shows Quick Look, Save to Files, Share, and Copy Path. Quick Look shows the file, Save to Files saves a copy, and Share shows the share sheet beside the path.
- [x] **F2:** The transcript and composer text start at the iPad's body size, 17 points.
- [x] **F2:** Runner Settings, from a runner's context menu in the sidebar, opens Settings with that runner selected, on the iPad and on the Mac.
- [x] **F2:** Each tab's toolbar, with its title, status, notices, conversation width, and text size, sits above the tab bar on a solid bar, and the transcript doesn't run under it. On the dashboard the title is inline.
- [x] **F2:** In dark mode, the composer's surroundings match the transcript, with no band of another color across the window.
- [x] **F2:** With the floating keyboard, the composer stays at the bottom and doesn't follow the keyboard. With the docked keyboard, it moves up above it.
- [x] **F2:** The keyboard's shortcut bar has a button that hides the keyboard, and swiping down the transcript hides it too.
- [x] **F2:** The composer's mode, model, and effort are bordered buttons with arrows, + is a bordered circle, and send is big enough for a finger, with room around it. The permission bar's options are bordered buttons, with Allow in the accent color.
- [x] **F2:** The context ring's popover opens above it, sized to its numbers, with how full the context is shown first.
- [x] **F2:** A suggested next prompt shows "Use" at its end without a hardware keyboard, and "Tab" with one. Tapping it fills in the suggestion. Tapping elsewhere in the box puts the cursor there.
- [x] **F2:** On a new session, Runner and Folder are bordered buttons. Folder opens a sheet with a path field, the runner's projects, and Browse, which moves into a folder on each tap, with Choose at the top.
- [x] **F2:** The width pills keep their own size whatever the window's width, and in a window narrower than about 760 points they become one menu showing the current width.
- [ ] **F3:** On the iPhone, the dashboard opens on All Sessions, with Needs You first, the search field at the bottom, and the sidebar's places behind the back button. Search finds sessions on Ivy and Clu.
- [ ] **F3:** Opening three sessions from the dashboard and switching between them from the title's menu shows each, and only the one on screen clears its unread mark on the Mac. One behind the switcher, or open while the iPhone is locked or in another app, stays unread.
- [ ] **F3:** A session's back button shows the dashboard, and the title's menu brings the session back where it was. Close Session and Close Other Sessions in the menu close them, and New Session starts one where the session in front runs.
- [ ] **F3:** A session waiting on a permission request shows Answer in its dashboard row. Answering in the sheet works, the sheet closes, and the session stays unread.
- [ ] **F3:** The composer's mode, model, effort, +, the context ring, and send all fit on the iPhone, on two rows, and a prompt sends. A permission request's buttons in the bar fit, stacked when they're long.
- [ ] **F3:** Logging in to Claude on Ivy from the iPhone, with the line's runner using a separate `CLAUDE_CONFIG_DIR`, shows the link and a code field in a sheet that fits the screen, and the login completes.
- [ ] **F3:** Settings, from the sidebar's gear, lists the runners first with Done, and Add a Runner and Pair a Device fit the iPhone and pair.
- [ ] **F3:** Text size, from the title's menu in a session, makes the transcript and composer text smaller and bigger.
- [ ] **F3:** On the iPad, the title's menu lists the tabs too, and the tab bar, width, and text size controls are as before.
- [ ] **F3:** On the iPhone, back from the list to the sidebar's places shows none chosen. Tapping All Sessions, or any other, opens it, and going back and forth never lands on All Sessions by itself.
- [ ] **F3:** With the transcript at its end, bringing up the keyboard keeps its last message in view above the composer.
- [ ] **F3:** While the keyboard is up on the iPhone, a button beside send hides it.
- [ ] **F3:** A long prompt grows the composer to about a third of the room above the keyboard, then scrolls, on the iPhone and the iPad.
- [ ] **F3:** Notices on the iPhone opens at half height with a title and Done, which closes it.
- [ ] **F3:** An image copied from the transcript pastes into the composer as an attachment. Save to Photos on it asks for access once, then saves, without the app closing.
- [ ] **F3:** The iPhone app stays in portrait when the phone turns. The iPad still turns.
- [ ] **F3:** Settings › Sessions on the iPhone has the text size and no width.
- [ ] **F3:** On the iPhone, tapping a session slides it in over the list, and the back button or a swipe from the left edge slides it away, with the list moving as in other apps.
- [ ] **F3:** A prompt typed and an image attached in a session are still there after going to the dashboard and to another session and back.
- [ ] **F3:** A long prompt stops growing at about a quarter of the room above the keyboard on the iPhone and scrolls, without covering the controls, and an empty composer is two lines tall. The corner button fills the screen with the prompt and back, and sending shrinks it.
- [ ] **F3:** Tapping the bell in a session that's working opens Notices without the app closing.
- [ ] **F3:** While a turn runs, "Working…" with a spinner and the time shows above the composer, on the iPhone, the iPad, and the Mac.
- [ ] **F3:** Jump to End is a round button that's easy to tap, and it reaches the end even while the transcript is still gliding.
- [ ] **F3:** Pinching or double-tapping the transcript doesn't zoom it.
- [ ] **F3:** Holding a finger on an image in the transcript shows Copy, Save to Photos, and Share. Share to Messages sends the picture.
