# H3. Images, files, and links in the TUI

**Phase H: The TUI** · UI, 1–2 sessions

References like §9 point to [00-Info.md](00-Info.md). Follows H1’s style. The apps’ transcript (§10) and Quick Look ([G4](37-G4-QuickLookOnLinux.md)) are the model.

**Start with a trial of images,** since scrolling them inside a full-screen program is the risk. foot and iTerm both draw Sixel, so one format may do for both. Try one image in a scrolling transcript, partly off the top and the bottom, behind a picker, after resizing, inside tmux, and over SSH. Look for leftovers, flicker, and slow scrolling. If Sixel can’t do it well, try iTerm’s own format there, and if nothing does, leave images as cards that open.

- **Images in the transcript,** where the terminal can draw them: sized to the text’s width and a sensible height, loaded with `session/image` only when they’re about to show. The TUI asks the terminal what it can draw, and never guesses from its name alone.
- **A card for each image where it can’t,** as in Apple’s Terminal, with its kind and size. It’s never a dead end.
- **Opening one,** by clicking it or pressing Return on it: it opens in the computer’s own viewer, such as Preview, or the Linux desktop’s default.
- **Files a session names,** in inline code or a link, can be chosen with the keyboard or clicked, then opened, saved, or have their path copied. A file on another computer’s runner is read with `files/read` first, only once a person chooses to, with its progress shown and a way to stop.
- **Saving** asks where, starting in Downloads, and never writes over a file without asking.
- **Opening is never running.** An app, a script, or anything else the system would run is offered only to save or show in its folder. Follow what the apps do, and test the refusal.
- **Over SSH,** opening would show on the other computer’s screen. Only saving there and copying the path are offered, and it says why.
- **Images on the web** in a reply aren’t loaded until a person chooses to, under §10’s rules, with the hosts the TUI trusts kept and removable.
- **Links to other sessions** (`trestle://session/…`) show as a card with the session’s title and status, kept current. Return or a click opens its tab, on whichever runner has it. A link only ever opens a session, since agent output can carry any link.
- **Web links** open in the browser when chosen, after showing the whole address when the text doesn’t.

**Done when:** a screenshot shows in the transcript in foot on Clu and in iTerm, and scrolls cleanly; in Apple’s Terminal, the same image opens in Preview from its card; a file on the other computer opens and saves; a link to another session opens it; and a script a session names can’t be run from the TUI.

**Session 1 (2026-12-26):** ran the trial of images, then built all of the above, in `Runner/internal/tui`. The tests cover it, each refusal included. By hand, it was looked at on a fake runner in real foot on Clu, in a headless desktop, at two font sizes, and in Apple’s Terminal on Ivy, where Return on an image’s card opened it in Preview.

**What the trial of images found:**

- **Bubble Tea 2.4 draws images itself,** and asks the terminal how: Kitty’s format in Ghostty and what’s built on it, iTerm’s own in iTerm, and Sixel in foot. It also clips them to the transcript. Where it would fall back to colored blocks, the TUI shows cards instead.
- **Sixel was slow.** Bubble Tea encodes a picture again whenever a different part of it shows, about 100 ms on Clu, so each step of scrolling took 200 ms. The TUI cuts a picture into strips that are always drawn whole, so each is encoded once, and ten steps now take as long as ten steps without a picture. A new picture appears a few strips at a time.
- **foot left slices of a picture over the tabs.** Bubble Tea scrolls by having the terminal move rows it recognizes, and foot carries Sixel past the edge of what moves. While Sixel is in use, each row gets invisible characters that make it unlike any other, which turns that off.
- **tmux works too,** with `allow-passthrough` on. Without it, tmux can’t be asked, so images are cards.

**Decisions in session 1:**

- **The terminal is asked about images only once it has given its version,** as for colors, since Apple’s Terminal could print the question.
- **A picture is at most 20 rows tall,** and never larger than its real size. Pictures load one at a time, from a screen away.
- **Return or a click** on an image the session holds opens it, and on a message that names several things lists them. `o` always lists what can be done: open, save, show in its folder, or copy.
- **Only kinds of file the system shows are opened,** from a list, such as images, documents, text, and code. Any other is only saved or shown in its folder. A file with no extension has to be plain text that isn’t a script. A link is judged by what it leads to, and a file from another computer again once it’s here. The apps open anything, with Gatekeeper’s check on the Mac, so the TUI is stricter than they are.
- **An image from the web or a file loads up to 50 MB,** here and in the apps, as Quick Look on Linux does. It was 5 MB, which a screenshot of a 4K screen passes. Images sent in a prompt keep their 5 MiB (§9).
- **A saved file can’t be run,** whatever it was, and one from another computer is marked as downloaded on the Mac.
- **In Muxy and tmux,** whose screen may be on another computer, opening is still offered, and says which computer’s screen it opens on.
- **A web address** opens at once when its text is the whole address. Otherwise the address shows first.
- **Images on the web, and image files,** have a “Load image” button, and their menu can trust the host or the runner. `i` on the dashboard lists what’s trusted, to take any out. It’s kept in `terminal-images.json`, apart from the app’s own list.
- **Paths in plain text** can be chosen too, as in the apps.
- **`golang.org/x/image`** was added, to read WebP and to scale pictures.

**Checked off (2026-12-26)** after TJ tried it in iTerm, in Muxy, and in a real session from an installed build.

**Known gap:** a photo that relies on its orientation tag, as an iPhone’s do, shows on its side in the terminal. It’s the right way up once opened.
