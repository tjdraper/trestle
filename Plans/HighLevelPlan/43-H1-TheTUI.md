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

**Left to do:**

- Answering a real permission request in the TUI, on Ivy over SSH and on Clu.
- @-mentions of files, and logging a line in. The dashboard names the `trestle login` command instead.
