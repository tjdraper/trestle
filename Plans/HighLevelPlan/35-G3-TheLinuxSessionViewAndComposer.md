# G3. The Linux session view and composer

**Phase G: The Linux app** · UI, 2 sessions

References like §10 point to [00-Info.md](00-Info.md). Done on Clu.

- **The transcript in Qt WebEngine** (§10), as A4 settled, through the bridge from D1, with the Omarchy theme's fonts and colors.
- **The native bar** for permission requests and forms, following a terminal's session, login problems, and copying, as E4 has them, and the waiting indicator and context popover as F6 has them.
- **The composer,** as E5 and F6 have it.
- **Files from sessions,** as E8 has them, with the Omarchy theme's file manager and image viewer.
- **What G2 left as plain text** is replaced: `Session/SessionView.qml` and `SessionMessages` by the transcript, and the prompt box in `NewSession/DraftView.qml` by the composer. A tab's view is made again when the tab moves to another window, so what has to outlast that, such as an unsent prompt, belongs on its `SessionTab`.
- **Performance** checked on Clu with a long real session, against §10's targets.
- **The first run's last step,** Start a Session, which opens a draft tab on the first run's runner, as E7 has it. G1 left it out, since there was nothing to open.
- **Opening in pieces** (F8): the client sends no `pieces` feature in `hello` yet.

**Done when:** you can work in a real Claude session on Clu from the Linux app, from first prompt to finished, with attachments, a permission request, and a mode change, and a 5,000-message session meets §10's targets.

**Session 1 (2026-12-19):** built and tested on Clu. Checked by hand in a scratch project, against Clu's runner:

- A draft tab's first prompt with a pasted image and an @-mention, its permission request answered in the bar, and the turn to its end.
- A change to Accept edits, with its confirmation, and a prompt that steered a running turn.
- Two questions answered from the keyboard, and the line that says what the agent waits on, until its own reply came.
- A terminal's session followed, refused while Claude was still open there, then taken over.
- Light and dark Omarchy themes, changed while a session showed, a tab moved to its own window with its page, and tabs restored at launch.

TJ then checked dropping files on a session and on a new one, Save As…, files and images from a session on Ivy, small windows, the colors, and the keyboard, and left feedback to work through in session 2.

**Performance,** on a Debug build with a made-up session of 5,000 messages (7.7 MB):

- It opens in 237 to 264 ms. A tab restored at launch takes about 540 ms, since Qt WebEngine starts and the runner connects in that time too.
- Scrolling and a streaming reply held 60 frames a second with none dropped, and no message took the page over 2 ms. Clu's display runs at 60 Hz, so 120 Hz wasn't measured, as in E4.
- The earlier pieces load only once the last turn is on screen.

**Decisions:**

- **Open takes Quick Look's place** until G4 gives images a window of their own. A file or an image opens in the desktop's own app for it, and Show in File Manager asks the desktop's file manager. A file from another runner is downloaded to `~/.cache/trestle-app/downloads` for a day, readable only by you and never executable.
- **Dictation is left out,** since Linux has none to start.
- **The width pills and the text size** sit at the right of the tab bar, and in the View menu. In a window too narrow for the pills, one button with a menu takes their place, as on iPad.
- **Return and Escape answer a request** only while the prompt box is empty, and Return in the box never does.

**Session 2 (2026-12-19):** worked through TJ's feedback:

- The width and the text size stay in the tab bar at any window size.
- The formatting buttons have drawn icons that match the Mac's, and the mode, model, and effort have arrows.
- A code block's box in the composer scrolls with its text, and the composer's text takes the text size setting when it opens, which it didn't before.
- Resizing showed the desktop and pieces of older frames past the page's last frame, since Chromium leaves that part of its view unpainted. `UnpaintedEdges.qml` covers it until the page has drawn there.
- Text blurred toward the bottom at a scale of 1.5 when the page's height wasn't a whole number of pixels. `WholePixels` keeps the page on whole ones.
- Quoted lines in the composer have a bar beside them and a light fill, since their softer color alone was hard to tell from other text. The composer on the Mac, iPad, and iPhone draws them the same way, in `MarkdownBackground.swift`, with the code blocks.
- A click on a button whose menu is open closes it, where it closed and opened again. `ButtonMenu.qml` is the menu for such a button.

TJ confirmed the fixes on Clu, apart from the menus and the Apple composer's quotes, which came after.

**Left for later:**

- A session started in a terminal while the app is open isn't in its list until the app connects again.
- Forms outside any session, such as an MCP server's login, show nowhere yet (G5).
