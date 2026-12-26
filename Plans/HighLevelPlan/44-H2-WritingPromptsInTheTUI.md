# H2. Writing prompts in the TUI

**Phase H: The TUI** · UI, 1–2 sessions

References like §9 point to [00-Info.md](00-Info.md). Follows H1’s style. The Mac app’s composer ([E5](20-E5-TheComposer.md)) is the model.

- **@-mentions of files.** Typing `@` lists the session’s files as you type, from `files/search` on the session’s runner, best match first, in the same list slash commands use. Tab or Return puts in the path, as the apps write it. It works for a session on another computer, since its runner does the searching.
- **Pasting images with the terminal’s own paste:** `Cmd+V` on a Mac, and `Super+V` and `Ctrl+Shift+V` in foot. Pasting text already works and stays as it is. Start by finding out what Muxy, iTerm, Apple’s Terminal, and foot each send when the clipboard holds an image, or files copied in the Finder or a file manager:
  - **A file’s path** is attached already.
  - **An empty paste** means looking in the clipboard for an image or files, through the system’s own pasteboard on the Mac, and with `wl-paste` or `xclip` on Linux. Without either, it says what to install.
  - **Nothing at all,** in a terminal TJ uses, is the only reason to add `Ctrl+V`, which would look in the clipboard the same way. Otherwise it’s left out.
- **Dropping files.** A terminal pastes a dropped file’s path, quoted or escaped in its own way. One path is attached today. Handle several at once, `file://` addresses, and names with spaces and quotes, checked in foot, iTerm, and Terminal. Text that only looks like a path stays text.
- **Over SSH, and in Muxy from another computer,** the clipboard and dropped files are on the computer you’re at, which the TUI can’t reach. When there’s nothing to paste there, it says so, and that running `trestle` on this computer reaches the same sessions.
- **Attachments show** by name and size above the prompt, chosen and removed with the keyboard or the mouse, with the limits in §9 checked before sending.
- **Suggested prompts.** The prompt Claude predicts shows faintly in an empty prompt box, and Tab puts it in to edit or send. It never sends by itself, and Tab keeps its other meanings when there’s no suggestion or the box isn’t empty. The Claude adapter sends it in `session_info_update`’s `_meta`, as well as ACP’s `prompt_suggestions_update` (`Protocol/spec.md` §9).
- **Markdown in the prompt box.** Bold, italics, code, lists, quotes, and links are styled as you type, with their marks left in. Return in a list or a code block goes on with it where the apps’ composers do.
- **Choices before the first prompt.** A new session opens as a draft, as in the apps: its runner, agent, folder, model, effort, and mode are chosen first, and the first prompt starts it. One opened from a session starts like it. A mode with less oversight still asks for confirmation.

**Done when:** on Clu and on a Mac, you start a session on the other computer with a model, effort, and mode chosen first, mention one of its files with `@`, and attach a screenshot by pasting it and two files by dropping them; and a suggested prompt can be taken and edited.

**Session 1 (2026-12-25):** built all of the above, in `Runner/internal/tui`. The tests cover it on a fake runner. By hand, it was looked at on a fake runner in light and dark, and in real foot on Clu, in a headless desktop: pasting an image, pasting two copied files, and dropping three files.

**What each terminal sends** for a paste, read from the source of foot, iTerm, and Muxy, and seen in foot:

| Terminal | An image | Copied files | Dropped files |
| --- | --- | --- | --- |
| foot | An empty paste | Their paths, with no quotes and their spaces bare | Their paths, in single quotes, with `\'` for a quote inside them |
| iTerm 3.7 | It asks, then pastes the path of a copy it saves. Over SSH it can upload the copy first | It asks, then pastes their paths, escaped | Their paths, escaped |
| Muxy 2.7, at the Mac it runs on | Ctrl+V | Only their names, as text | Their paths, quoted as a shell does |
| Muxy, from another computer | It uploads the image, then pastes its path there | The same | The same |
| Apple’s Terminal | Not known, since its source isn’t public | Not known | Not known |

**Decisions in session 1:**

- **Ctrl+V looks in the clipboard,** since that’s what Muxy sends when `Cmd+V` finds only an image. It works in any terminal, so it’s also the way in where `Cmd+V` sends nothing.
- **Text that’s only file names,** such as `notes.txt`, is compared with the files in the clipboard first, for Muxy. When they’re the same, the files are attached. Otherwise the text goes in as it is.
- **The Mac’s clipboard is read with `osascript`,** which takes about 50 ms. Linking AppKit into `trestle` would load it in the runner and every command too.
- **A pasted image is kept in memory** until it’s sent, never in a file.
- **Return adds a line only in a code block.** The apps’ composers don’t go on with a list, so neither does the TUI. While a code block isn’t closed, Return can’t send, and the hints say so.
- **A new session’s choices** are above its prompt, reached with Tab or the mouse. `n` asks for the folder first when it isn’t known.
- **`Ctrl+R` and the `+` tab** start a session like the one that’s open, without a mode with less oversight than a new session has, as in the apps.
- **↑ from the top of the prompt** goes to the attachments, and Backspace or ✕ removes one. An image over 5 MB says it’s sent as a file.

**From TJ’s testing (2026-12-26):** the options `Ctrl+S` lists stay open after one is changed, on that option with its new value, until Esc closes them.

**Checked off (2026-12-26)** after TJ’s own testing. These weren’t each reported on, so daily use will show whether any needs work:

- Pasting an image and copied files in Muxy, iTerm, and Apple’s Terminal, at the Mac, and dropping files on each, and whether macOS asks to allow the paste.
- Pasting in Muxy from another computer, and in iTerm and foot over SSH.
