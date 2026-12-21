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

## Settled

- **It can be resized.** It opens at a fixed size, which Hyprland floats and centers, and lifts the limit half a second later. Hyprland keeps it floating, and a person can resize it, but ignores the app resizing it afterwards, so another image keeps the window's size.
- **Its page lives in the transcript's bundle,** as `Transcript/src/quickLook/`, so it gets Biome, `tsc`, and the happy-dom tests. `Scripts/bundle-transcript.sh` copies only the transcript's three files, so the Apple apps don't carry it. `TranscriptSource` serves it from a host of its own, so it's an origin apart from every transcript.
- **The largest image is 50 MB.** The bytes cross to the page as base64 through `runJavaScript`, as the transcript's do. A larger one is refused with its reason, in the downloads bar, and Open still opens it. An image on another runner is read whole before its size is checked, since the downloads bar reads it.
- **What counts as an image** is its bytes, never its name: the app checks them with the MIME database's magic, and the page draws only those four types and shows "This image can't be shown" when the engine can't decode them. The path menu offers Quick Look by the name alone, before anything is read.
- **Copy Image** puts the image's own bytes on the clipboard under their type, so nothing decodes them on the way. The composer now attaches an image copied that way as it is, so an image copied from Quick Look pastes into a prompt.

## Checked on Clu

From a session in a small tiled window, beside two terminals: the image attached in the transcript, a JPEG pasted into the composer, and `small.png` and `fake.png` from a session on Ivy. Each opened in a floating window above the tiled ones; zoom at the pointer, panning, double click, Copy Image (the same bytes on the clipboard), Save As… (the same bytes on the disk), and Space and Escape all worked; another image took the place of the one showing; `fake.png`, text named like a PNG, was refused in the downloads bar and never drawn. Open hands the file to the desktop, which asked which app to use, as G3's Open does.

**Quick Look's window has an app ID of its own,** `trestle-quick-look`, so a window manager's rules for Trestle's other windows leave it alone. Qt has no app ID per window, and gives a window the app's desktop file name each time it's shown, so `QuickLook::bringForward` changes that name just around `show()`. `packaging/trestle-quick-look.desktop`, hidden from the launcher, gives it the app's name and icon. On Clu, TJ's `remember-geometry.lua` had been putting every floating `trestle` window where the main window last was, Quick Look included, and saving Quick Look's place over the main window's. On an Omarchy floating workspace, the mode takes Quick Look as one of its own windows, since it doesn't float on its own account: it sits centered in the mode's 1100x760 slot, stepped by the mode's cascade, and is tiled if the workspace stops floating while it's open. TJ's `hyprland.lua` gives it `o.window("^trestle-quick-look$", { float = true })` and `center = true`, as Omarchy gives Omaview, since `remember-geometry.lua` would otherwise remember it as it does every window the mode floats. Nobody else needs a rule.

**Done when:** on Clu, from a session in a small tiled window, an image in the transcript, an attached image, and an image file on Ivy each open in a large floating window above the tiled ones, and zoom, pan, save, copy, and close from there; a file that isn't one of these images is never drawn; and a test shows the page loads nothing from the network.
