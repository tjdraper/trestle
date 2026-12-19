# H1. The TUI

**Phase H: The TUI** · UI, 2 sessions

References like §13 point to [00-Info.md](00-Info.md).

- **`trestle` with no command** opens the TUI, built with Bubble Tea (§13).
- **The dashboard:** every runner's sessions, what needs you first, narrowing, and search across runners.
- **A session:** its transcript rendered with Glamour, streaming, tool calls and diffs in a compact form, and the fallback for unknown elements.
- **The composer:** multi-line input, slash commands, attachments by path, and the model and mode pickers.
- **Permission requests and forms,** answered in place after a confirmation, since the TUI only runs in an interactive terminal (§8).
- **Switching between open sessions** from the keyboard.
- **Following the terminal's colors,** so it fits Omarchy's themes and the Mac's Terminal.

**Done when:** you can work in a real Claude session from the TUI on Clu and on Ivy over SSH, from first prompt to finished, including answering a permission request.
