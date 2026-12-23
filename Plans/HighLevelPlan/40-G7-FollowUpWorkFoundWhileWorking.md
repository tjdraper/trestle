# G7. Follow-up work found while working

**Phase G: The Linux app** · Mixed, 1 session

References like §10 point to [00-Info.md](00-Info.md). Small things found during G-phase sessions that belong to no slice of their own. Add to the list as more turn up, saying where each was found.

- **Agents learn how Trestle shows paths** (found in G6). The transcript makes a path in inline code a file the person can open, and an image's path shows the image, reading a relative path from the session's folder (`Transcript/src/paths.ts`). An agent that names a folder in one place and its files by bare name in another, such as screenshots in `/tmp`, gets image cards that find nothing. The Trestle skill can't carry this, since it loads only for its own requests. The Claude line's plugin (`Lines/claude/plugin/`) adds a `SessionStart` hook that puts one sentence in every session's context, using the harness's own hooks: a path in inline code is a file the person can open, an image's path shows the image, and a relative path is read from the session's folder, so a file anywhere else needs its full path.
- **A missing file's card says where it looked** (found in G6). "There's no file at this path" names the full path the transcript tried, such as the session's folder joined to a bare name, so the cause shows at a glance. In both apps, since they share the transcript.
- **Disabled buttons don't dim on Linux** (found in G6). Under the Fusion style, a disabled `Button` in the notices panel kept its enabled text color, though the panel sets `palette.disabled.buttonText`, as `TabWindow` does. The first-run window's disabled buttons do dim, so it may be only popups: check a sheet, such as Install and Restart in `UpdateSheet` while installing, and fix it wherever it happens. The notices panel hides a busy card's buttons instead, which can stay.
- **First run's button takes the keyboard** (found in G6). Turn On is drawn as the default button, but nothing has the keyboard's focus when the window opens, so Space does nothing until a Tab. Give the step's button the focus, and check that Return presses it.
- **The Linux app calls `lineForms/list`** (found in F9). On connecting, it asks for the forms still waiting, as the Apple apps do, in place of keeping the ones it was sent across a reconnect, so a form answered while it was away goes. A runner older than the list refuses it, and the app then keeps what it was sent.

**Done when:** a session under the Claude line that names a screenshot outside its folder gives its full path and the image shows; a card for a missing file names the path it tried; disabled buttons dim across the Linux app in a light and a dark theme; first run on Linux can be done with Space or Return alone, from the moment it opens; and the Linux app drops a form answered on another device while it was disconnected.

## Progress

**Session 1 (2026-12-22):**

- Done: the `SessionStart` hook, in `Lines/claude/plugin/hooks/hooks.json`. Checked with `claude --plugin-dir`: asked to save two images in a folder outside its own and say where, a session named both by full path. Clu's runner has it installed, and a session resumed under it got the sentence.
- Done: a missing file's message names the full path, in the image card and in the bar below the transcript that says why a file couldn't be opened. The apps write it rather than the transcript, which doesn't know the session's folder. A file on another computer's runner is named the same way, from the `missing` reason, so the runner still sends no path. Checked in the Linux app on Clu and the Mac app on Ivy.
- Done: disabled buttons dim in popups and windows alike. Setting `palette.buttonText` sets the disabled color too, and sheets never set one of their own. Each group is now set by name (`Linux/AGENTS.md`). Checked with Add a Runner's Pair button, in Tokyo Night and Rose Pine.
- Done: in the first run, the current step's button has the keyboard, and Space and Return both press it. Focus moves on as each step finishes, unless the person has moved to another control. Checked from Turn On to a new session's tab with Return alone, and through a Turn On that failed. Logging in still needs the code pasted, and its Open in Browser button is a Shift+Tab or two back from the code field.
- Done: the Linux app calls `lineForms/list` on connecting. A form that's still waiting keeps the answers a person has begun. Tested against the fake runner, not with a form answered on a second device.
- Found and fixed on the way: Open in Browser, in the first run's login, was drawn light in a dark theme, since the window set no palette. The first run and Settings windows now do. Return on a login's empty code field sent an empty code, and now does nothing.
- `Scripts/build-and-test.sh` passes on Clu and on Ivy.
