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
