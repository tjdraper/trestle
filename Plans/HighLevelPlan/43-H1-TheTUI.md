# H1. The TUI

**Phase H: The TUI** · UI, 3 sessions, needs you

References like §13 point to [00-Info.md](00-Info.md).

- **`trestle` with no command** opens the TUI, built with Bubble Tea (§13).
- **The dashboard:** every runner's sessions, what needs you first, narrowing, and search across runners.
- **A session:** its transcript rendered with Glamour, streaming, tool calls and diffs in a compact form, and the fallback for unknown elements.
- **The composer:** multi-line input, slash commands, attachments by path, and the model and mode pickers.
- **Permission requests and forms,** answered in place after a confirmation, since the TUI only runs in an interactive terminal (§8).
- **Switching between open sessions** from the keyboard.
- **Following the terminal's colors,** so it fits Omarchy's themes and the Mac's Terminal.

**Done when:** you can work in a real Claude session from the TUI on Clu and on Ivy over SSH, from first prompt to finished, including answering a permission request; everything that scrolls has a scroll bar; and TJ has made their own pass and is happy with how it looks.

**Session 1 (2026-12-23):** built the TUI, in `Runner/internal/tui`. Checked by hand on Ivy with a real session in a scratch project: starting it, its model and mode, its first prompt, requests answered from another device, reopening it through search, and its tool calls and diffs. On Clu, only that the dashboard opens and lists Clu’s sessions.

**Decisions:**

- **`trestle` opens the TUI only in a terminal.** Without one it prints the version, as before, and `trestle --version` always does.
- **Its runners** are the app’s, through the app’s own pairings (below).
- **Colors** are only the terminal’s own 16, its default text and background, and faint text, so it follows any theme. Code is highlighted in the same colors.
- **Text from a runner is cleaned as it’s decoded** (`cleanText`), so agent output can’t send the terminal escape sequences, and characters that reorder text show as �. References to control characters in Markdown are taken out too.
- **An answer needs a choice, then `y`.** The keyboard moves to a new request only while the prompt box is empty, so typing a prompt never answers one.
- **Long sessions** open in pieces, and only what’s on screen is drawn.
- **It takes the mouse,** for the wheel and for clicking tabs and sessions, so selecting text needs Shift, or Fn in the Mac’s Terminal. `y` copies a whole message or tool call.
- **The CLI and the TUI share** uploads (`internal/client`).

**Sharing the app’s pairings (built 2026-12-23):** the TUI is the app with a different interface, so it uses the app’s pairings rather than its own (§8 and §13).

- **On the Mac,** the app’s keys are in a keychain group only programs with an Apple profile can read, and only an app can carry a profile. So `Trestle.app` carries a small helper app, `Trestle Terminal.app` (`Apple/TerminalKeys`), with its own bundle ID and the app’s keychain group. `trestle` becomes the helper, which starts `trestle` again, checks that its own team signed it, and signs for it over a socket. A `trestle` outside `Trestle.app` can’t open the TUI.
- **On Linux,** it reads the app’s item in the Secret Service over D-Bus, in the format `Linux/src/Pairing/DeviceKeyring.cpp` writes, and reads it again before each change, since the app writes the same item.
- **Opening it** asks for Touch ID or the account password at the Mac, the account password over SSH, checked through Open Directory, and the account password on Linux, checked with `unix_chkpwd` as the Linux app does. Wrong passwords wait longer each time.
- **It locks** after 15 minutes without a key pressed: it hides the sessions, closes its connections, and keeps what’s in the prompt boxes.
- **`c` on the dashboard** pairs with another runner by its code, for the app and the TUI both.
- **When the keyring is locked or missing,** it shows this computer’s own runner and says why the rest aren’t there. The Linux app’s pairings are found only in the Secret Service, so not in KWallet’s own store. Using the TUI on a server without a desktop needs its own decision about where the keys go.

**Tried on Ivy (2026-12-23)** with throwaway signed programs and a throwaway key: a helper app nested in another app read and signed with the Secure Enclave key the outer app saved, from a shell and over SSH to the same Mac. A program without the profile was refused. Open Directory refused a wrong password over SSH. On Clu, the keyring is reachable and unlocked over SSH while the desktop is logged in.

**Checked by hand:** the lock screen and a wrong password in Debug and Developer ID builds on Ivy and on Clu, the helper refusing a `trestle` it didn’t sign, and the keyring code on Clu with a throwaway item.

**Still to check,** which needs a person: opening it with the right password, on Ivy at the Mac and over SSH, and on Clu, with the app’s real pairings; the app and the TUI connected at once; and Clu’s keyring after a restart with nobody logged in.

**Left to do,** in this order. What the TUI still lacks beside the app is in H2 to H5.

1. The checks above that need a person, and answering a real permission request in the TUI, on Ivy over SSH and on Clu.
2. The polish below.
3. The fix for subagents and titles, below.
4. TJ uses the TUI and makes a pass of their own. What comes of it is done here, before H2 builds on the style.

## Polish

The first version’s look is rough: tabs, filters, and the selected row are all bright filled bars, inline code is bright orange, and nothing shows how far through a list or a session you are.

- **Scroll bars on everything that scrolls:** the session list, the transcript, requests, pickers, the prompt box, and the help. A bar shows whenever there’s more than fits, never only while scrolling, and takes a column of its own, so nothing moves or is covered when it appears. The mouse can drag it, and clicking its track moves a page.
- **The transcript’s bar counts what isn’t loaded.** A long session opens in pieces, so the bar can’t know its exact height. Work out how to estimate the rest from what the runner says is earlier, so the thumb is never at the top while there’s more above, and moves little as pieces arrive. Dragging it to the top loads what’s needed.
- **Selecting text by dragging,** with no key held, the same in every terminal. The TUI takes the mouse, so today it needs Shift in foot, Option in iTerm, and Fn in Apple’s Terminal, and the help leaves out iTerm. The TUI draws the selection itself: dragging highlights, double-clicking takes a word and triple-clicking a line, dragging past the edge scrolls, and letting go copies and says so. What’s copied is the text alone, without bars, borders, or the line breaks wrapping added. A click without a drag still does what it does now. The terminal’s own selection keeps working with its key, and the help names each.
- **Copying that works everywhere.** `y` and a selection copy through the terminal, which can refuse without saying so, as iTerm may until its clipboard access is allowed. At this computer, use the system’s own clipboard instead, and over SSH the terminal’s, with the iTerm setting named in the help. Check both.
- **Colors mixed from the terminal’s own.** Ask the terminal for its background, text, and 16 colors, and mix quiet shades from them: a soft fill for the selected row and a prompt you sent, and a dimmer text for details. This changes H1’s decision to use only the 16, and still follows any theme, light or dark, and a theme changed while it’s open. A terminal that doesn’t answer, or has only 16 colors, keeps to those, with no fills but the selection’s.
- **One accent.** The selection and what has the keyboard use it. Other tabs and filters are quiet, but still look like something to press. Yellow is for what needs you, red for what failed or was removed, and green for what was added. Nothing else gets a color of its own, except highlighted code.
- **Room.** A gap between the tabs, the filters, and the content; the same spacing between messages and around a run of tool calls; and a longest line for text, with the rest left as margin in a wide terminal.
- **Fewer hints.** The four or five keys most useful where you are, with switching tabs among them, and the rest in the help.
- **Markdown as the apps show it:** tables sized to their content, and still readable when they’re wider than the terminal; nested lists, task lists, and quotes; headings by weight rather than by `#`; inline code on a faint fill instead of in color; code blocks with their language, on a fill, highlighted in shades that suit the theme; and links whose text can be opened, showing where they go.

Look at each in foot on Clu and in iTerm and Terminal on a Mac, in a light and a dark theme, at 80 columns and full screen, and over SSH.

## Subagents and titles after a session reopens

**Found (2026-12-23):** a prompt sent to a session the runner had closed as idle was followed by “Model: Haiku 5.5” and “Title set to …”, with the title it already had. The session was on Opus 5.6 throughout. The model was that of a subagent that had finished hours before.

**What the Claude adapter sends,** read from the session’s own events:

1. Loading the session replays its history. The subagent’s start, prompt, model (`claude-haiku-5-5`), and tool calls come where they happened, but its `subagent_state_update`, `completed`, comes only at the end of the history.
2. The next prompt goes in.
3. The adapter then sends that subagent’s model again, as `haiku` this time, and the session’s title again.

Nothing is wrong with the session or its model. The apps and the TUI show each of these as news, and only a thin bar beside the line says it’s a subagent’s.

**The fix is in the clients,** the transcript both apps share (`Transcript/src/session.ts`) and the TUI (`Runner/internal/tui/transcript.go`). The runner passes on updates exactly as the line sent them (`Protocol/spec.md` §9), so it stays as it is.

- **A subagent’s options say whose they are:** “Subagent model: Haiku 5.5”, with the subagent’s name when it’s known.
- **A finished subagent’s options show nothing.** Neither does an option whose name is the same as the last one shown for that subagent, so `claude-haiku-5-5` and `haiku` count as one.
- **A title shows only when it changes,** compared with the last one in the transcript, or the one the session had when it was opened.
- **In the TUI, a subagent whose start isn’t loaded** doesn’t show as a bare “Subagent completed” at the end of the history. The transcript already marks such an item as starting earlier. The TUI leaves it out until the piece with its start is loaded, then shows it there with its name.

**Tests:** a recording of this order, with made-up content: a subagent, its late `completed`, a prompt, then its model and the title again. It’s played to the transcript’s tests and the TUI’s, opened whole and in pieces, with a subagent still running whose model does show, and a title that did change.

**Done when:** sending a prompt to a session that was closed as idle, and had used a subagent, adds only the prompt and the reply, in the Mac app, the Linux app, and the TUI.

**Size:** about a third of a session. It needs no change to the runner or the protocol, so only the apps and the TUI need updating.
