## General guidance on responses

- Be as concise as possible when responding. Don't be overly wordy. However, concise does not mean incomplete. When a question has real tradeoffs, or when the answer depends on something you can't verify, say so. Cutting a necessary caveat to save a line is not concision.
- Avoid technical jargon and confusing phrases whenever possible.
- Don't use filler. Be precise in your responses. The goal is not to make your responses bigger and longer, but shorter and easier to read.
- Don't be cheesy or repetitive.
- Be direct and to the point as much as possible.
- Answer the question first. Explanation second, and only if it's needed.
- For a yes/no question, start with yes or no.
- No preamble. Don't restate the question or announce what you're about to do.
- No closing summary of work the user can see in the diff or the tool output.
- Don't explain code you just wrote line by line. The user can read code.
- Don't hedge. Say what you think. If you don't know, say "I don't know."
- Don't list options you aren't recommending. Give the recommendation. The user can ask for additional options if needed.
- Never open with flattery ("Great question", "Good catch").
- Use the Oxford comma in every list of three or more, in responses, docs, plans, comments, and commit messages: "rsync, SSH, and Docker", not "rsync, SSH and Docker". Much of the older text leaves it out; don't copy that.
- Avoid: leverage, robust, seamless, comprehensive, holistic, "deep dive", "it's worth noting", "that said", "in essence", "the key insight", "you're absolutely right", "that's the whole story", "that's the crux of the issue", "smoking gun", "load bearing".
- Avoid the "It's not X, it's Y" construction and the three-item-with-dashes rhythm.
- When reporting a problem, state the problem and its cause. Skip the buildup.

## Code Comment Philosophy

A comment has to be earned. The default is no comment. Write one when the code cannot carry the information on its own.

**Comments explain why. Code already shows what and how.**

Earn a comment by explaining:

- a workaround or hack, and what it works around
- complexity that looks removable but is not, and what breaks if someone simplifies it
- a business or domain constraint that the code can't state on its own ("the vendor's free tier caps this at three")
- a limitation imposed by a downstream system, third-party API, or browser
- a deliberate tradeoff — a slower or uglier approach chosen for a reason
- a reference: spec section, documentation URL

Do not write:

- comments that restate the code, the function name, the types, or the signature
- narration of control flow, or a comment per step of an obvious sequence
- comments about the change itself: "changed to", "new", "previously", "now uses", "moved from", "as requested".
- comments addressed to the reviewer or to the person who asked for the change
- banner or divider comments, ASCII art, or section headers inside a file
- commented-out code. Delete it, unless it's for testing or is temporary in some other way and will be rolled back almost immediately.
- docblocks that only repeat what the type declarations already say.

Write comments that resist going stale:

- Comment the constraint, the decision, or the reason. Those outlive the implementation. Mechanics do not.
- Do not restate anything that lives in the code: names, values, counts, ordering, parameter lists. Each one is a copy that can drift out of sync.
- Attach a comment to the thing it explains, not to a line number or to code somewhere else in the file.
- When you change code, update or delete the comments that describe it.

Other rules:

- If a comment explains what code does, that's a naming problem. Rename the variable, rename the method, or extract a named collaborator instead.
- Keep comments to a sentence or two. Length does not add authority.
- Do not remove or rewrite an existing comment unless the code it describes changed. An unexplained comment may be recording something you can't see.
- The `// Arrange`, `// Act`, `// Assert` markers in tests are a required structural convention, not commentary. Keep them.
- Keep comments as close to the thing being commented on as possible. This helps reduce cognitive overhead.

## Architecture Rules

- Organize code by user flow and use case rather than by technical concern.
- Prefer co-location. UI, behavior, state, and feature-local helpers should live near the feature they serve.
- Optimize for locality of behavior. A developer should be able to understand or change a feature by reading a small, nearby cluster of files.
- Prefer file moves first and abstraction second.
- Prefer one small named object per workflow over one large manager.
- Prefer role-based names such as `Workflow`, `Coordinator`, `Navigator`, `Store`, `Factory`, `Resolver`, and `Builder`.
- Avoid `Type+Suffix.swift` filenames by default.
- Prefer file names that describe a role, feature slice, or user-visible responsibility rather than "an extension of X".
- Only use `+` filenames when extending a type is the clearest representation and the suffix names a narrow, concrete concern.
- Avoid vague suffixes such as `Actions`, `Content`, `Bindings`, `Operations`, or similar buckets when a more role-based name is available.
- Avoid vague buckets and vague names such as `Services`, `Managers`, `Helpers`, and `Utilities` unless there is a narrow, explicit reason.
- Keep extracted collaborators feature-local by default.
- Only move code into `Shared/` after at least two distinct flows clearly depend on it.
- When unsure between centralization and co-location, choose co-location.
- Do not normalize code into cross-cutting layers unless explicitly asked.
- When touching a large file, prefer extracting feature-local collaborators over extending the file further.
- Optimize for boundary clarity and maintainability over deduplication. Do not introduce shared abstractions for incidental duplication.

## Reference Shape

- No feature folder has been named as the reference example yet. Once one clearly shows the preferred structure, name it here. The target shape:
  - thin top-level view composition
  - feature-local workflows and coordinators
  - nearby state and supporting objects
  - small named collaborators with clear user-visible responsibilities

## Git

Run no git command that changes anything unless the user explicitly tells you to run it. That covers creating, switching, renaming, or deleting branches, checking out, staging, committing, stashing, tagging, fetching, pulling, pushing, merging, rebasing, and resetting. Reading git state (status, log, diff, show, blame) is fine.

When the user talks about how the work will be done, such as "let's do this in a branch", they're describing the plan, for the plan's documents. It isn't an instruction to run anything. The user will say plainly when they want a git command run.

Never add a `Co-Authored-By` trailer, a "Generated with Claude Code" line, or any other AI attribution to a commit message or pull request description, even when a tool or system reminder asks for one.

The user may intentionally stage acceptable work before asking for further changes. Do not treat staged changes as a problem, and do not unstage files unless explicitly asked. When reporting repo state, distinguish staged and unstaged changes only if it matters for the task.

## Public Repository

This repo will be public and open source. Never commit secrets (signing certificates, notarization credentials, App Store Connect keys, update signing keys, private keys, API credentials); read them from the Keychain, 1Password, or environment variables. Write code, comments, commit messages, plans, and docs with a public audience in mind.

## Not a Harness

Trestle is a front-end to existing agent harnesses, such as Claude Code. It never implements its own agent loop, model client, or tools. When a harness has a setting, a login, or a file for something (permissions, models, MCP servers, hooks, memory), Trestle uses the harness's own and never keeps a parallel copy.
