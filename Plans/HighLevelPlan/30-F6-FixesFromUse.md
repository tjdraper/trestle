# F6. Fixes from use

**Interlude: Fixes from use** · UI, 2 sessions, TestFlight

References like §10 point to [00-Info.md](00-Info.md).

Things noticed while using the Mac, iPad, and iPhone apps after Phase F, each too small to interrupt a phase alone. Each applies on every Apple platform unless it says otherwise. The Linux app picks them up in G3, and the transcript's changes reach it through the shared bundle.

## The composer

- **The send button shows a spinner** while a sent message is waiting to go out, such as while its images are still being processed, and goes back to the arrow once the runner has it.
- **The send button is grey** when there's nothing to send, and when its window isn't the active one, as the Mac's accent-colored buttons are. It's orange only when pressing it would send.
- **Dropping files offers two targets.** While files are dragged over the session, the drop area splits in two: one half attaches them, as today, and the other inserts their paths into the composer at the cursor, quoted when they contain spaces. Every runner gets both, since a path from this Mac can still be a start to edit for a runner elsewhere. On iPad, a drop only attaches, since a dropped file's path there is the app's own copy.
- **A large paste becomes an attached text file.** Text pasted over 10,000 characters goes into the message as `Pasted Text.txt` (B6) rather than into the editor. Paste as Text in the chip's menu puts it in the box anyway.
- **A New Session tab restored when the Mac app opens works.** Today it shows no mode, model, or effort, and its send stays grey with a folder and a prompt, while a New Session tab opened afterwards works. It looks like the restored draft picks its line before the runner connects. Check iPad, whose windows keep their new sessions too.
- **The editor stays responsive with long text.** Pasting a long log slowed the app so far that undoing it looked impossible. Profile the editor with a long paste, find what scales badly, and fix it, so typing, scrolling, and undo stay quick at the size limit above and well past it.

### Decisions

- **The highlighter colors only the lines an edit touched,** and all of the text only when a code fence's line changes. It used to color everything on each keystroke, one attribute change at a time, which laid the whole text out again each time: 20 seconds a keystroke for a 2.5 MB log, now about 6 ms.
- **The composer and editor hold the prompt draft, not bindings to its text.** SwiftUI compares a view's inputs on every update, and `@Observable` compares a value before setting it. Both went through a long prompt character by character on every keystroke.
- **The composer's text view takes only text drops,** so a file dragged over it reaches the tab's two targets. Otherwise it inserted a Finder file reference URL.

## The session view

- **A waiting indicator** shows when the agent's turn has ended but something it started will wake it, such as a background command or a scheduled wakeup. The Claude adapter tracks these background tasks and turns the agent starts itself, through its `asyncTasks` extension, but reports them only to a client that says it supports it. The runner or the apps turn that on, and show what the agent is waiting on and that it will continue by itself.
- **The context popover hides the cost on a plan that isn't metered.** The figure is Claude Code's `total_cost_usd`, worked out at API prices, which isn't what a subscription pays. Find how the runner can tell a subscription login from an API key from the harness's own report, and show the cost only for the latter.

## The transcript

- **Code blocks can wrap.** Each code block has a wrap toggle beside its copy button, and a setting chooses whether code blocks start wrapped.
- **Each paragraph, list, and code block can be copied,** with a copy button shown on hover (on iPad and iPhone, from a long press), not only a whole reply. It copies the block's Markdown source.

**Done when:** each item above works on the Mac, a New Session tab restored at launch sends, the iPad and iPhone items are added to `TestFlightChecks.md` and checked there, pasting a 5 MB log neither slows the editor nor lands in it as text, and a session waiting on a background command shows that it is.

## Progress

- **Session 1 (2026-12-17):** the composer items, except restoring a New Session tab, checked in the Debug app on the Mac. The iPad and iPhone checks wait in `TestFlightChecks.md`. Next: restoring a New Session tab, then the session view and the transcript.
