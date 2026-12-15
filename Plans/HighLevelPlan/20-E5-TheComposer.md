# E5. The composer

**Phase E: The Mac app** · UI, 1–2 sessions

References like §11 point to [00-Info.md](00-Info.md).

- **A native Markdown editor** with syntax highlighting, replacing E4's text field (§11), in the same rounded box, as wide as the window's conversation width.
- **Slash commands** from the line, with completion.
- **@-mentions** of files in the project, browsed through the runner.
- **Attachments** by drag, paste, and a file picker, uploaded as §9 describes.
- **The model and mode pickers,** with a confirmation when switching to a more permissive mode (§8).
- **Starting a session in a draft tab,** replacing E2's New Session sheet. The tab opens with the runner, the folder, and the agent at its top, chosen there, folder browsing included, with no sheet. The composer is below them, and sending the first prompt starts the session and fixes those choices. Its model, effort, and mode pickers work before the session exists: the line only lists its options in the answer to `session/new`, so the draft offers the ones the line last listed and starts at the harness's defaults, and the first send starts the session, applies any change with `session/setOption` or `session/setMode`, then sends the prompt.
- **Sending while a reply streams,** queued or cancelling the turn, as the line allows.
- **The session's info in the box,** below the text, as Claude Code, Amp, and OpenClaw show it: the + for attachments, the permission mode, the context window as a small ring that shows the numbers on hover (from `usage_update`), the model and effort pickers (the Claude adapter offers both as ACP config options), dictation, and send. Dictation starts macOS's own, which already works in any text field.
- **The suggested next prompt,** as gray text in the empty box that Tab or the right arrow fills in without sending, and that typing or Escape dismisses. Claude Code predicts one prompt after most turns, and the Claude adapter sends it as ACP's unstable `prompt_suggestions_update` to a client that advertises `session.promptSuggestions`. The runner advertises it, and the protocol carries the suggestion to the apps. Check first that the adapter version Trestle pins sends it. A turn that predicts nothing clears the suggestion, and Claude Code's own setting turns it off.
- **Where the session runs,** in the same row: the runner's name and the folder's full path, shortened in the middle when space is short and shown whole on hover, since sessions run on many computers.

**Done when:** New Session opens a draft tab that starts the session on the first send, and you can work in a real Claude session on Ivy from the Mac app, from first prompt to finished, with a slash command, an @-mention, an image and a file attached, and a mode change.
