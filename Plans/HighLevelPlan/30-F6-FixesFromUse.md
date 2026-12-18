# F6. Fixes from use

**Interlude: Fixes from use** · UI, 2 sessions, TestFlight

References like §10 point to [00-Info.md](00-Info.md).

Things noticed while using the Mac, iPad, and iPhone apps after Phase F, each too small to interrupt a phase alone. Each applies on every Apple platform unless it says otherwise. The Linux app picks them up in G3, and the transcript's changes reach it through the shared bundle.

## The composer

- **The send button shows a spinner** while a sent message is waiting to go out, such as while its images are still being processed, and goes back to the arrow once the runner has it.
- **The send button is grey** when there's nothing to send, and when its window isn't the active one, as the Mac's accent-colored buttons are. It's orange only when pressing it would send.
- **Dropping files offers two targets.** While files are dragged over the session, the drop area splits in two: one half attaches them, as today, and the other inserts their paths into the composer at the cursor, quoted when they contain spaces. Every runner gets both, since a path from this Mac can still be a start to edit for a runner elsewhere. On iPad, a drop only attaches, since a dropped file's path there is the app's own copy.
- **A large paste becomes an attached text file.** Text pasted over 10,000 characters goes into the message as `Pasted Text.txt` (B6) rather than into the editor. There's no way to put it in the box anyway: a Paste as Text action locked the app up with a very large paste, and the editor's speed isn't worth more work for it.
- **A New Session tab restored when the Mac app opens works.** Today it shows no mode, model, or effort, and its send stays grey with a folder and a prompt, while a New Session tab opened afterwards works. It looks like the restored draft picks its line before the runner connects. Check iPad, whose windows keep their new sessions too.
- **The editor stays responsive with long text.** Pasting a long log slowed the app so far that undoing it looked impossible. Profile the editor with a long paste, find what scales badly, and fix it, so typing, scrolling, and undo stay quick at the size limit above and well past it.

### Decisions

- **The highlighter colors only the lines an edit touched,** and all of the text only when a code fence's line changes. It used to color everything on each keystroke, one attribute change at a time, which laid the whole text out again each time: 20 seconds a keystroke for a 2.5 MB log, now about 6 ms.
- **The composer and editor hold the prompt draft, not bindings to its text.** SwiftUI compares a view's inputs on every update, and `@Observable` compares a value before setting it. Both went through a long prompt character by character on every keystroke.
- **The composer's text view takes only text drops,** so a file dragged over it reaches the tab's two targets.
- **The transcript's web view hands a dragged file to the tab's drop targets,** so the whole tab is the drop area. SwiftUI's drop target is a view beside the web view, not behind it, and AppKit only looks for one in the view under the pointer and the views holding it, so the web view registers for file URLs itself, never WebKit's own types, and passes each drag to the drop target under the pointer.
- **Session links are cards on a line of their own,** whatever text they sat in. Otherwise it inserted a Finder file reference URL.
- **A New Session tab picks its runner and agent again whenever the runners change,** until its first send. A tab restored at launch appears before any runner has connected, so picking once found no agent and never tried again. It keeps a runner that's still connecting, and moves to a connected one only when its own is missing, such as on an iPad, or has stopped trying.

## The session view

- **A waiting indicator** shows when the agent's turn has ended but something it started will wake it, such as a background command or a scheduled wakeup. The Claude adapter tracks these background tasks and turns the agent starts itself, through its `asyncTasks` extension, but reports them only to a client that says it supports it. The runner or the apps turn that on, and show what the agent is waiting on and that it will continue by itself.
- **The context popover hides the cost on a plan that isn't metered.** The figure is Claude Code's `total_cost_usd`, worked out at API prices, which isn't what a subscription pays. Find how the runner can tell a subscription login from an API key from the harness's own report, and show the cost only for the latter.

### Decisions

- **The runner turns on the adapter's `asyncTasks`,** beside the two Air extensions it already declared, which made the adapter treat it as JetBrains Air and shape tool calls Air's way long before this. The adapter then reports each background task as it starts and ends, and a turn the agent starts itself as a task of type `turn`. Recorded from claude-agent-acp 0.117.1 with a background `sleep 20`: the task spawned during the turn, completed 20 seconds after it ended, and a `turn` task ran while the agent replied, then completed.
- **The runner keeps a session's live tasks and sends them as `background`** in `session/state` and the session's summary (`Protocol/spec.md` §9), so every client, and one that opens the session later, shows the same. A turn the agent starts itself stays `idle`, not `running`, since no prompt started it, and the line above the composer says "Working on its own" for it. The transcript and the CLI draw none of the task updates.
- **An idle session with background work stays open in its line,** since closing it would stop the work. One that leaves its line forgets its tasks.
- **A scheduled wakeup isn't a task to the adapter,** so the session shows nothing while it waits for one, and shows the turn it starts when it fires.
- **The runner keeps each session's mode and options,** such as its model and effort, and sets them back when it loads a session it closed. Closing an idle session, which keeps `claude --resume` safe, lost its effort, since Claude Code keeps none with a session, and a closed session showed the line's defaults. TJ agreed this justifies Trestle keeping its own record of them, against "Not a Harness", since only Trestle's closing loses them. A session that changed well after they were kept, such as in a terminal, keeps its own (`Protocol/spec.md` §9).
- **The Claude adapter says what kind of login a line has,** in each account's `_meta.claudeCode.kind` in `auth/status`: `account` for a subscription, `api_key` for an API key, and `gateway` or `external` for the rest, which the runner already passes through. The popover hides the cost only for `account`, since a gateway or a cloud provider pays per token too, and shows it when a harness doesn't say.

## Session links

- **A session has a link that opens it in a tab,** such as `trestle://session/<runner>/<session>`. `trestle new` and `trestle self` print it, so a session that starts another can hand the person a link to click, and the transcript draws it as a link.
- **The apps open it,** on the Mac and on iPad and iPhone, through a URL scheme they register, so a link works from the transcript, a terminal, or a note. Clicking one in the transcript goes through the app, as every link does (AGENTS.md), and opens or brings forward the session's tab rather than a browser.
- **A link only opens a session.** It never sends a prompt, answers a request, or changes a mode, since agent output can carry any link.
- **Settle how a link names its runner,** since the apps know runners by their pairing while the CLI knows them by name. §16's links between commits and sessions use the same link.

### Decisions

- **A link names its runner by its key hash,** the SHA-256 of the runner's public key that every device pins (§8), in base64url: `trestle://session/<key hash>/<session ID>`. A name can be shared by two runners, and changes when a computer is renamed, while every client already knows each runner's key: from its pairing, and for the runner on the same computer from `hello`, which now carries `keyHash` on the Unix socket. Over TLS and through a relay, the CLI takes the key it pinned, never the one a runner reports. The format and its examples are in `Protocol/spec.md` §17, which the Go and Swift tests share.
- **A link for a runner this device hasn't paired with opens nothing** and says so, naming no runner, since the link alone can't say which one it was.
- **`trestle new` and `trestle self` print the link,** and their `--json` carries it as `link`. The dashboard's Session menu and context menu have Copy Link.
- **A session link in inline code is a card too,** since agents put a link in backticks.
- **The transcript draws a session link as a card,** with the session's title and, under it, its runner and status, with the dashboard's status colors. The transcript asks the app once per link, and the app answers from the session list it already keeps and sends again whenever the title or status changes. A link for an unpaired runner or a session that's gone says so on the card.
- **On the Mac, the app takes the Apple event that opens a link before SwiftUI sees it.** SwiftUI otherwise answers a link by showing the dashboard, its first window, and moving it into the front window's tabs, even with the app delegate's `application(_:open:)` implemented. A link clicked in the transcript goes to this copy of the app, never one the system picks, such as an installed build behind a Debug one.

## The transcript

- **Code blocks can wrap.** Each code block has a wrap toggle beside its copy button, and a setting chooses whether code blocks start wrapped.
- **Each paragraph, list, and code block can be copied,** with a copy button shown on hover (on iPad and iPhone, from a long press), not only a whole reply. It copies the block's Markdown source.

### Decisions

- **The setting travels in the `appearance` message,** as `wrapsCode`, which the app already sends on every change and whenever the page loads. A block's own toggle is kept by its code, so it survives the list drawing the block again, and the setting changing resets them all.
- **A code block keeps its one Copy, of the code without its fences,** since that's what's wanted from one. Paragraphs, lists, quotes, and tables get a Copy of their Markdown source, at the block's top right over its text, shown only over that block rather than over the whole message as the others are.
- **The buttons say what they copy:** Copy Response for a whole reply, Copy Chunk for one of its blocks, and Copy Code for a code block. A reply that's one block has no Copy Chunk.
- **Every code block numbers its lines,** in a gutter CSS draws from each line's number, so selecting lines or Copy Code never takes the numbers along. A wrapped line's continuation is indented a little and starts with a grey ↪, as PhpStorm marks soft wraps. CSS can't tell where a line wraps, so the marks are a column of them from the line's second row down, cut off at its end.
- **On a touch screen a block's button shows after a 350 ms hold,** shorter than WebKit waits before selecting text, so the button shows first. Not checked on a device yet.

**Done when:** each item above works on the Mac, the iPad and iPhone items are added to `TestFlightChecks.md` and checked there, pasting a 5 MB log neither slows the editor nor lands in it as text, and a session waiting on a background command shows that it is.

## Progress

- **Session 1 (2026-12-17):** the composer items, except restoring a New Session tab, checked in the Debug app on the Mac. The iPad and iPhone checks wait in `TestFlightChecks.md`. Next: restoring a New Session tab, then the session view and the transcript.
- **Session 2 (2026-12-17):** restoring a New Session tab, checked in the Debug app on the Mac: the restored tab showed Auto, Opus 5.5, and Medium, and send turned orange with a folder and a prompt. The cost hides on a subscription, from the live runner's `kind: "account"`. Code block wrapping and per-block copy, checked in WebKit in light and dark. The iPad and iPhone checks wait in `TestFlightChecks.md`. The waiting indicator, through the adapter's `asyncTasks`, checked against the adapter itself and in the runner's tests. Checked in the installed app with a background `sleep 90` in a scratch session: it showed what the session waited on once the turn ended, and the agent's own reply came 90 seconds later and cleared it. The "Working on its own" line was too brief to catch with a one-word reply, and is covered by the runner's tests. Next: session links.
- **Session 3 (2026-12-17):** session links, built and covered by the Go, TrestleKit, app, and transcript tests, which share `Protocol/session-links.json`. The iPad and iPhone check waits in `TestFlightChecks.md`. Next: check on the Mac in the installed app, since a link needs the installed runner's `keyHash` and macOS registering the `trestle` scheme.
- **Session 4 (2026-12-18):** TJ checked the Mac items in a notarized build on his laptop. Fixed what that turned up: a file dragged over the transcript did nothing, a link moved the dashboard, and Paste as Text locked the app up with a huge paste, so it's gone. Added line numbers and wrap marks to code blocks, and renamed the copy buttons. Not fixed, at TJ's choice: a New Session tab restored at launch still doesn't send on the laptop, though it did on Ivy. Follow-up, not part of done when.
- **Session 5 (2026-12-18):** from TJ's second laptop test. Drops over the transcript still failed: the web view had stopped taking drags, but SwiftUI's drop target never got them either, so the web view now passes them on. Checked in the Debug app with a drag tool written for it: both halves took a drop over the transcript, in a wide window and a narrow one. Subagents the Claude adapter announces in Air's form (`subagent_spawned`, `subagent_state_update`) drew as unknown content; the runner routes them and the transcript draws them as the subagent line it already had. Cards sit on their own line.
- **Session 6 (2026-12-18):** TJ still saw a session open with an empty transcript now and then, on the Mac and the iPhone, as E3 and F3 had. The likeliest cause: the transcript page loaded ahead for the next tab had no delegate, so when the system ended its web process, as iOS does to an app in the background, a tab was given a dead page and never heard of it. Reopening the tab on the Mac took a fresh page; on the iPhone the window keeps the session's page, so only quitting helped. Now the waiting page notices its process ending and isn't handed out, a tab whose page hasn't said it's ready after four seconds loads it again, and a tab stops waiting for the page to say it painted after two. Checked in the Debug app with a waiting page made never to load: the tab came up empty and drew its session four seconds later. Not proved to be what TJ saw, since that wasn't reproduced.
- **Session 7 (2026-12-18):** on the iPhone, a session TJ had run on Haiku at low effort showed Opus and Medium. The runner had closed it while idle, and a closed session carried no options, so the app showed the line's defaults; loading it again would have brought Haiku back from the transcript but not the low effort. The runner now keeps and sets them back, covered by a test of the whole round trip. Sessions closed before this build still show the defaults until they're used once.
