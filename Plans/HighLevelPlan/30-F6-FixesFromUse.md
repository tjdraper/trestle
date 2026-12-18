# F6. Fixes from use

**Interlude: Fixes from use** · UI, 2 sessions, TestFlight

References like §10 point to [00-Info.md](00-Info.md).

Things noticed while using the Mac, iPad, and iPhone apps after Phase F, each too small to interrupt a phase alone. Each applies on every Apple platform unless it says otherwise. The Linux app picks them up in G3, and the transcript's changes reach it through the shared bundle.

## The composer

- **The send button shows a spinner** while a sent message is waiting to go out, such as while its images are still being processed, and goes back to the arrow once the runner has it.
- **The send button is grey** when there's nothing to send, and when its window isn't the active one, as the Mac's accent-colored buttons are. It's orange only when pressing it would send.
- **Dropping files offers two targets.** While files are dragged over the session, the drop area splits in two: one half attaches them, as today, and the other inserts their paths into the composer at the cursor, quoted when they contain spaces. On iPad, the same split applies to drops from other apps.
- **A large paste becomes an attached text file.** Text pasted over a size limit goes into the message as a `.txt` attachment (B6) rather than into the editor, with a way to paste it inline anyway. Settle the limit in the slice, from what the editor handles comfortably.
- **The editor stays responsive with long text.** Pasting a long log slowed the app so far that undoing it looked impossible. Profile the editor with a long paste, find what scales badly (highlighting, measuring height, or something else), and fix it, so typing, scrolling, and undo stay quick at the size limit above and well past it.

## The session view

- **A waiting indicator** shows when the agent's turn has ended but something it started will wake it, such as a background command or a scheduled wakeup. The Claude adapter tracks these background tasks and turns the agent starts itself, through its `asyncTasks` extension, but reports them only to a client that says it supports it. The runner or the apps turn that on, and show what the agent is waiting on and that it will continue by itself.
- **The context popover hides the cost on a plan that isn't metered.** The figure is Claude Code's `total_cost_usd`, worked out at API prices, which isn't what a subscription pays. Find how the runner can tell a subscription login from an API key from the harness's own report, and show the cost only for the latter.

## The transcript

- **Code blocks can wrap.** Each code block has a wrap toggle beside its copy button, and a setting chooses whether code blocks start wrapped.
- **Each paragraph, list, and code block can be copied,** with a copy button shown on hover (on iPad and iPhone, from a long press), not only a whole reply. It copies the block's Markdown source.

**Done when:** each item above works on the Mac, the iPad and iPhone items are added to `TestFlightChecks.md` and checked there, pasting a 5 MB log neither slows the editor nor lands in it as text, and a session waiting on a background command shows that it is.
