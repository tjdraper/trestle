# G8. The New Session tab on Linux

**Phase G: The Linux app** · UI, 1 session

References like §10 point to [00-Info.md](00-Info.md). Done on Clu. The Mac and iPad got a new design for a new session's tab on 2026-12-21 (`Apple/Trestle/NewSession/`), and the Linux app follows it, in `Linux/src/NewSession/`.

- **Three lists in place of the menus,** always there: Runner, Agent, and Folder, each with a search field above it and scrolling at a set height. The agent's list shows with only one agent too.
- **In line with the composer,** at the window's conversation width, up to 1100 points. Side by side where there's room, with Folder the widest, and otherwise Folder under the other two.
- **Search** keeps a row when every word typed is in its name or its detail, which is a folder's path. The arrows highlight a row while the field keeps focus, Return chooses it, and Escape clears the search.
- **A runner or an agent that can't be used** stays listed, dimmed, with the reason below its name.
- **Folder** lists the runner's projects, most recent first, after the chosen folder when it isn't one of them. Browse…, beside its search field, puts the path field and its folders in the same place, with Projects to go back and Choose.
- **A new session opened from another** takes its agent, model, effort, and mode as well as its runner and folder, as [E5](20-E5-TheComposer.md) describes. `AppSession::newSessionLike` passes only the runner and folder.
- **The toolbar** has what a session's does, so nothing moves between a session's tab and a new one: the dashboard, the notices, the conversation widths, and the text size. A width chosen there stays as the tab becomes the session's.

**Done when:** on Clu, a session starts from each of a project found by searching and a folder found by browsing, using only the keyboard; the lists look right in a narrow and a wide window, in a light and a dark theme; and switching between a session's tab and a new session's moves nothing above the content.
