# G4. Quick Look on Linux

**Phase G: The Linux app** · UI, 1 session

References like §10 point to [00-Info.md](00-Info.md). Done on Clu.

Linux has nothing like the Mac's Quick Look, so G3 opens an image in the desktop's own app for it. That's heavy for a glance at a screenshot. This slice gives images a window of their own.

- **Only images:** PNG, JPEG, GIF, and WebP, the types the transcript draws. Everything else, PDFs and text included, keeps opening in its own app.
- **A floating window, not an overlay in the session's window.** Chats are often kept in small windows, and the point is to see an image much larger than that. Hyprland keeps floating windows above tiled ones.
- **Its size** comes from the image's shape and the screen, never from the session's window: as large as the image needs, up to about 90% of the screen, and never past the image's real size.
- **It floats without a rule in anyone's Hyprland config,** by opening at a fixed size, as the Welcome window does (`FirstRun/FirstRunWindow.qml`).
- **Looking closer:** it opens fitted to the window. Scrolling or pinching zooms at the pointer, dragging pans, and a double click switches between fitted and actual size.
- **Space or Escape closes it.** Another image takes the place of the one showing, in the same window.
- **Open, Save As…, and Copy Image** are in the window.
- **It opens from** an image in the transcript, an image attached in the composer, and a Quick Look item first in a path's menu when the path is an image. The first two open the default app today (`SessionFiles::previewImage`, `Composer::open`).
- **An image on another computer's runner** is read first, only once a person chooses to, with its progress in the downloads bar, as G3 does for Open.

**Safety:** an agent can save an image from anywhere, so it's drawn in the sandboxed web engine, from bytes the app passes in, never by the app's own image code. The page follows the transcript's rules (§10): the same content security policy, nothing from the network, and one port to the app.

## To settle first

- **Whether it can be resized.** A window that opens at a fixed size can't be. Try lifting the limit once it's open, and see whether Hyprland keeps it floating and centered. If it doesn't, it stays a fixed size.
- **Where its page lives:** one more file in the transcript's bundle, which the Apple apps would carry without using, or a small page of the Linux app's own.
- **The largest image it takes.** The transcript stops at 5 MB, and a screenshot of a large display can be more.

**Done when:** on Clu, from a session in a small tiled window, an image in the transcript, an attached image, and an image file on Ivy each open in a large floating window above the tiled ones, and zoom, pan, save, copy, and close from there; a file that isn't one of these images is never drawn; and a test shows the page loads nothing from the network.
