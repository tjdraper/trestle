# G3. The Linux session view and composer

**Phase G: The Linux app** · UI, 2 sessions

References like §10 point to [00-Info.md](00-Info.md). Done on Clu.

- **The transcript in Qt WebEngine** (§10), as A4 settled, through the bridge from D1, with the Omarchy theme's fonts and colors.
- **The native bar** for permission requests and forms, following a terminal's session, login problems, and copying, as E4 has them, and the waiting indicator and context popover as F6 has them.
- **The composer,** as E5 and F6 have it.
- **Files from sessions,** as E8 has them, with the Omarchy theme's file manager and image viewer.
- **What G2 left as plain text** is replaced: `Session/SessionView.qml` and `SessionMessages` by the transcript, and the prompt box in `NewSession/DraftView.qml` by the composer. A tab's view is made again when the tab moves to another window, so what has to outlast that, such as an unsent prompt, belongs on its `SessionTab`.
- **Performance** checked on Clu with a long real session, against §10's targets.
- **The first run's last step,** Start a Session, which opens a draft tab on the first run's runner, as E7 has it. G1 left it out, since there was nothing to open.
- **Opening in pieces** (F8): the client sends no `pieces` feature in `hello` yet.

**Done when:** you can work in a real Claude session on Clu from the Linux app, from first prompt to finished, with attachments, a permission request, and a mode change, and a 5,000-message session meets §10's targets.
