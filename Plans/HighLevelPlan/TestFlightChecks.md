# Checks for TestFlight

What a simulator can't show and has to be tried on a real iPhone or iPad, in a TestFlight build. TestFlight builds are Release builds, so they also answer anything about the Secure Enclave, Face ID, the camera, local network access, and push notifications. Simulators have no Secure Enclave, so they show layouts but can't pair or sign in. The first TestFlight build comes from F1.

Add a check here whenever a slice leaves one, with the slice it came from. Check it off once it's been tried, and note anything that failed in the slice it belongs to.

- [x] **F1:** The TestFlight build installs on the iPhone and opens, with Trestle's icon on the Home Screen.
- [x] **F1:** The same on the iPad.
- [x] **F1:** TestFlight shows the project's version and the build number the release script printed, with no export compliance question.
- [x] **F1:** With no runners, the dashboard shows No Runners. Add a Runner… pairs with Ivy's runner over Tailscale from a code pasted from Pair a Device on the Mac, and Ivy's sessions show. The same on the iPad.
- [x] **F1:** After the app is closed and opened again, Ivy's runner is still there and connects, since its keys are in the Secure Enclave and the Keychain.
- [ ] **F1:** The first time Trestle reaches a runner by a LAN address, iOS asks for local network access with Trestle's explanation. Allowing it lets the connection through, and turning it off in Settings › Privacy & Security › Local Network stops it. A Tailscale address never asks.
- [ ] **F2:** On the iPad, opening a session from the dashboard opens it in a tab, with the dashboard as the first tab. Opening it again brings its tab forward. Tabs reorder by dragging, close with their button, ⌘W, or their menu, and come back after the app is quit and opened again.
- [ ] **F2:** With a hardware keyboard, ⌘N starts a session in a new tab, ⌘0 shows the dashboard, ⌘1 to ⌘9 and ⌃Tab move between tabs, and Return in a permission request answers only the tab in front.
- [ ] **F2:** A session read in the iPad's front tab clears its unread mark on the Mac. One left in a tab behind another, or open while the iPad is locked or in another app, stays unread.
- [ ] **F2:** After a few minutes in the background, the app reconnects to Ivy and Clu within a few seconds of coming back, and an open session shows what happened meanwhile without starting over.
- [ ] **F2:** Settings, from the gear in the sidebar, lists the runners with their lines, devices, and settings. Pair a Device and Add a Runner have their buttons at the top, and pairing works from them.
- [ ] **F2:** On the iPad, the composer highlights Markdown as it's typed, code blocks included, and the software keyboard's Return adds a line. With a hardware keyboard, Return sends, Shift-Return adds a line, and Return inside a code block adds a line. A smart quote typed inside backticks stays straight.
- [ ] **F2:** The composer's + attaches a photo from the Photo Library and a file from Files. Each shows a chip with a thumbnail or icon, and the prompt sends with them. A photo arrives as a JPEG Claude can see. Pasting a copied image attaches it.
- [ ] **F2:** Typing / lists the session's commands and @ lists project files. Tapping one completes it, and with a hardware keyboard the arrows, Return, Tab, and Escape work the list.
- [ ] **F2:** Dictation from the keyboard's microphone types into the composer.
- [ ] **F2:** A permission request in a session shows in the bar above the composer, and answering it there works.
- [ ] **F2:** Tapping a file path in the transcript shows Quick Look, Save to Files, Share, and Copy Path. Quick Look shows the file, Save to Files saves a copy, and Share shows the share sheet beside the path.
- [ ] **F2:** The transcript and composer text start at the iPad's body size, 17 points.
