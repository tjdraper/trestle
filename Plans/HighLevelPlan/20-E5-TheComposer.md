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
- **Where the session runs,** in the same row: the runner's name and the folder's full path, shortened from the left when space is short, so the folder's own name stays, and shown whole on hover, since sessions run on many computers.

**Done when:** New Session opens a draft tab that starts the session on the first send, and you can work in a real Claude session on Ivy from the Mac app, from first prompt to finished, with a slash command, an @-mention, an image and a file attached, and a mode change.

## The design

Most of what the composer needs is already in the protocol: `session/setMode`, `session/setOption`, `session/cancel`, queueing (spec §9), and attachments (§11). The session's commands, options, and usage come as ACP events the transcript already leaves undrawn (`available_commands_update`, `config_option_update`, `current_mode_update`, `usage_update`, and `prompt_suggestions_update`). The runner gains three things, spec and fixtures first:

- **Prompt suggestions.** The runner's `initialize` advertises `session.promptSuggestions`. The pinned adapter, 0.117.1, then sends `prompt_suggestions_update` with `suggestions: [{prompt: [{type: "text", text}]}]` after a turn that predicts one, and an empty list to clear it, including when the next turn starts.
- **`files/search`** with `path`, a project folder, and `query`, answers with up to 50 `files`, each `{"path", "folder"}` relative to `path`, best match first. It lists what `git ls-files --cached --others --exclude-standard` lists in a repository, and otherwise walks the folder, skipping hidden files and folders, up to 20,000 entries either way. It keeps a folder's listing for a few seconds, since each keystroke searches again. This replaces the spec's note that E5 adds listing a project's files.
- **What each line last offered.** A read-only tab and a draft have no `acp` state, since the line lists its options only when a session opens. So the runner keeps, for each line, the modes, models, and config options from its last `session/new`, `session/load`, or `session/resume` answer, and its last `available_commands_update`, and `lines/list` and `line/changed` carry them as `offered`. It keeps them in its store, so a draft after a restart still has them. These are the lists the harness offered, never its settings.

**The editor** is an `NSTextView` in the rounded box E4 drew, as wide as the conversation's column, growing to about 12 lines and then scrolling. Its text follows the transcript's text size.

- Markdown is highlighted as you type: headings, emphasis, inline code and fences, lists, quotes, and links, in the system's semantic colors for light and dark mode. Slash commands and @-mentions show as tokens in the accent color.
- Return sends, and Shift-Return or Option-Return adds a line. Inside a fenced code block Return adds a line too.
- macOS's own text services work as in any text field: spelling, substitutions, and Edit › Start Dictation, which the dictation button sends.
- iPad and iPhone keep E4's plain field until F2 brings the composer there.

**Slash commands.** A `/` at the start of the prompt opens a list above the box of the session's commands, from `available_commands_update`, or the line's `offered` commands before then, filtered as you type, each with its description. The arrows move, and Return or Tab completes `/name ` and shows the command's input hint in gray. A command the manifest lists in `settingsCommands`, such as `/mcp`, needs a person (spec §5), and the composer sends it with `"byPerson": true`, since a person typed and sent it.

**@-mentions.** An `@` opens the same kind of list, filled by `files/search` in the session's folder as you type. Choosing one inserts a token showing the relative path. On send, each token becomes an ACP `resource_link` to the file's `file://` URI between the text blocks around it, which the Claude adapter passes to Claude as an @-mention.

**Attachments** come from the + button's file picker, dragging onto the tab, and pasting. Each shows as a chip above the text: a thumbnail for an image, otherwise the file's icon, name, and size, with a button to remove it. They upload when the prompt is sent, since a draft has no session to upload to before then, with progress in the chip. The prompt names each with a `trestle-attachment:` resource link (spec §11). An upload the runner refuses, such as one too large, stays in the box with the reason, and nothing is sent.

**The row below the text,** left to right: +, the mode, the context ring, then the model and effort on the right, dictation, and send. Each picker is a compact menu button showing its current value.

- **Mode** comes from the config option with category `mode`, or else ACP's `modes`. Choosing one with less oversight than the current one, by the manifest's order, asks first with a confirmation naming the mode and what it lets the agent do without asking, and sends `"byPerson": true`. Choosing more oversight just changes it.
- **Model and effort** are the config options with categories `model` and `thought_level`. Effort hides when the model offers none.
- **The context ring** fills with `used` of `size` from the last `usage_update`, and its help tag shows the tokens and the cost when the line sends one. It hides until the first update.
- **Send** becomes a stop button while a turn runs and the box is empty. With text in the box during a turn, Return queues the prompt as E4 does, and the box says how many wait. Option-Return during a turn stops the turn and sends, which `session/cancel` then `session/prompt` does, after any prompts already queued. ⌘. stops the turn, as in other Mac apps, and Escape does too when the box is empty and no list or suggestion is showing.

**Where the session runs** is the row under the box, in secondary text: the runner's name, then the folder's full path, shortened from the left when space is short, as `…/git/trestle`, with the whole path in its help tag.

**The suggested next prompt** shows as gray text in the empty box. Tab or → fills it in without sending, and typing anything else or Escape dismisses it for that turn. The follower takes the last `prompt_suggestions_update` in the stream, so reopening a tab shows it again.

**Choices made before the session is open in its line,** in a draft or a tab following read-only, are held by the composer: the pickers show the line's `offered` values, starting at the harness's defaults, and the first send opens the session, applies each change with `session/setOption` or `session/setMode`, and then sends the prompt. A change that needs a person carries the confirmation the person already gave.

**The draft tab** replaces the New Session sheet, and opens from the tab bar's +, File › New Session (⌘N), and the dashboard's New Session actions, which pass their runner and folder.

- Above the composer, centered in the empty transcript, are the runner, the agent (only when the runner has more than one), and the folder, as menus. The folder menu lists the runner's recent projects, and its last item, Other Folder…, shows the folder browser in place, inline below it, with no sheet. `FolderBrowser` moves out of its sheet into a view both use. (Since 2026-12-21, three lists that are always there, as [G9](42-G9-TheNewSessionTabOnLinux.md) describes.)
- The composer works as soon as there's a folder. The first send starts the session with `session/new`, uploads its attachments, applies the held choices, sends the prompt, and turns the tab into the session's tab in place, keeping its window and position. The runner, agent, and folder then show only in the row under the box.
- Opened from a session's tab or another draft, the new one starts with its runner, agent, folder, model, effort, and mode (since 2026-12-21). A mode with less oversight than a new session has is left behind, since a person confirms that for one session at a time. Choosing another runner or agent drops the model, effort, and mode.
- A draft that fails to start keeps everything in it, with the reason above the box.
- `NewSessionSheet` and `NewSessionTab` go away.

**What stays native and what goes through the runner:** everything the composer draws is native SwiftUI and AppKit. Nothing it does passes through the transcript's web view or its bridge.

**The order of the work:**

1. Spec and fixtures: `files/search`, `offered` on lines, and the `promptSuggestions` capability. Then the runner, with tests against the fake agent.
2. TrestleKit: `files/search`, `offered`, `session/cancel`, `session/setMode`, `session/setOption`, prompts with content blocks and `byPerson`, and attachment uploads, with fixture tests.
3. The follower: the session's commands, options, usage, and suggestion from its events.
4. The editor in the box, with highlighting, Return, and the text size.
5. The row: mode, model, effort, context, send and stop, and where the session runs.
6. Slash commands and @-mentions.
7. Attachments.
8. The suggested prompt.
9. The draft tab, replacing the sheet.
10. Checking against a real Claude session on Ivy in a scratch project.

## Follow-ups

- **A draft's mode starts at what the line last offered,** not the harness's default. A draft showed Manual, and the session it started came up in Auto, which the user's Claude settings choose. A held change still applies, so only the picker's starting value is wrong. Showing the default needs the line to say what a new session would start in, such as the runner keeping the answer to its last `session/new` apart from `session/load`.
- **The runner's view of a session's mode goes stale** after `session/setMode`: `trestle mode` still lists Auto after the composer switched the session to Bypass permissions, and the transcript showed the change. This is the same gap as the model and effort change the adapter doesn't echo, so sending followers the update after `session/setMode` and `session/setOption` fixes both.
- **An @-mention reaches Claude as a link,** `[@name](file://…)`, which the pinned adapter makes of a `resource_link`, so Claude reads the file with its Read tool rather than getting its text, as Claude Code's own `@` does. Embedding small text files as `resource` blocks in the runner would match it.
- **`files/search` ranks `Sources/App/Reader.swift` above `README.md` for "READ".** A match of the whole last part, or a prefix of it, could rank above one spread across the path.
- **Dragging files onto a tab** isn't checked by hand yet, since Ivy can't drive a drag.

