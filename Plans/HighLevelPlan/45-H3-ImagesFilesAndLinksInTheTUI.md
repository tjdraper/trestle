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
