# H5. Setup and settings in the TUI

**Phase H: The TUI** · Mixed, 1–2 sessions, needs you

References like §9 point to [00-Info.md](00-Info.md). Follows H1’s style. The app’s Settings is the model, and §8’s rules hold throughout.

- **Settings,** opened with a key from the dashboard: each runner, with what the app shows for it.
- **Logging a line in** (`line/login/start`): the page to open, shown whole, and the code to paste back, or whatever the line asks for next. Over SSH, the address is there to copy. What’s typed is never kept, logged, or shown again.
- **Updating Claude Code** (`line/harness/update`), after a confirmation, with its progress, and the command’s last lines when it fails.
- **Runner settings:** its network addresses and port, when idle sessions close, and whether other runners can drive it, which needs a confirmation; how much space saved files take, and clearing those older than a date; its version, its status, and restarting it, after saying how many sessions are working.
- **Devices:** those paired with a runner, when each was last seen, and revoking one after a confirmation. Revoking this device says it’s the app’s pairing too.
- **Runners:** forgetting one, here and in the app, and pairing runners with each other.
- **Opening a pairing window,** with the code as text and as a QR code drawn in the terminal. It needs proof that a person is there, and the password that opened the TUI isn’t it:
  - This computer’s runner asks as it does for `trestle pair`: its own dialog on a Mac, and the account password on Linux.
  - Another computer’s runner wants a signature by the app’s presence key. On Linux the account password unseals it. On the Mac, the helper would have to sign with it, after Touch ID or the password in the system’s dialog. Today it signs only what signs in to a runner, so this is a change to that rule in `AGENTS.md`, with tests for what it still refuses.
  - Over SSH to a Mac there’s no dialog to answer, so it’s refused, and says where to do it instead.

**Done when:** on Clu and on a Mac, from the TUI alone, you log in a line that was logged out, using a separate `CLAUDE_CONFIG_DIR`; pair a new device on each runner and revoke it; and change a setting on the other computer’s runner.

**Built (2026-12-26),** in `Runner/internal/tui`, and checked against fake runners.

**Decisions:**

- **`s` on the dashboard** opens the settings in place of the list of sessions, one runner at a time. Tab goes to the next runner. A login or an update offered in the notices opens there too, and shows how it goes.
- **Pairing windows** follow the rules above. The helper in `Trestle.app` signs with the presence key only the exact message that opens a pairing window on that runner, once a person answers the system’s dialog, which names the runner. It refuses over SSH, and tests cover each refusal. On Linux the password is checked again, then unseals the key.
- **A window closes** when its panel does, and when the TUI locks or quits, so a code nobody sees stops working.
- **The QR code** is black on white in any theme, and takes about 50 rows with the text around it. In a smaller terminal only the text shows, with the size the code needs.
- **Changing the port, or removing an address,** says first which devices lose the runner. The apps don’t ask.
- **Revoking this device** is offered here, and not in the apps.
- **Which alerts to get** can be chosen here too. Giving a runner its push key, registering the runner at login, and checking folder access stay in the app.
- **A new dependency,** `rsc.io/qr` (BSD), encodes the QR code. It has none of its own.

**Checked off (2026-12-26)** at TJ’s word. These weren’t reported on, and need a person and an installed build of the app: the done-when above, and on the Mac, that the dialog for another computer’s runner names it, and that dismissing it opens nothing.
