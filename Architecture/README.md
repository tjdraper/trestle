# Architecture Notes

This codebase prefers organization by user flow and use case rather than by technical concern.

## Core Principle

Keep things together that belong together.

The main goal is locality of behavior:

- related UI, state, workflows, and helpers should live near each other
- working on a feature should not require jumping across unrelated namespaces
- boundaries should reflect user-visible behavior and system capabilities

## Preferred Shape

Good boundaries usually look like:

In the runner (`Runner/internal/`):

- `service/`
- `store/`
- `socket/`
- `protocol/`
- `lines/`
- `acp/`
- `sessions/`
- `search/`
- `attachments/`
- `downloads/`
- `login/`
- `tlsidentity/`
- `pairing/`
- `authentication/`
- `devices/`
- `devicekeys/`
- `pairedrunners/`
- `appkeys/`
- `notifications/`
- `remote/`
- `licenses/`
- `cli/`
- `tui/`

In the Mac app's helper, `Apple/TerminalKeys/`: the app's pairings, for the TUI (`Runner/internal/appkeys`).

In the app (`Apple/Trestle/`):

- `App/`
- `Runners/`
- `Pairing/`
- `Dashboard/`
- `Tabs/`
- `NewSession/`
- `SessionView/`
- `Transcript/`
- `Composer/`
- `PermissionRequests/`
- `Notices/`
- `Notifications/`
- `Updates/`
- `BuildExpiry/`

These are the expected areas, not folders to create ahead of time. Add each with the slice that needs it.

Within a feature area, prefer small named objects such as:

- `Workflow`
- `Coordinator`
- `Navigator`
- `Store`
- `Factory`
- `Resolver`
- `Builder`
- `Runner`, for a wrapper around a child process such as a line or a harness's login command

These names should describe a real role in the feature, not just wrap displaced code.

## What To Avoid

Avoid creating or growing broad cross-cutting buckets such as:

- `Services/`
- `Managers/`
- `Helpers/`
- `Utilities/`, or `util` and `common` packages in Go

Avoid extracting code just to deduplicate incidental duplication. Shared abstractions should be introduced carefully and only when the shared concept is real.

## Shared Code Rule

`Shared/` is a high bar, not a default destination.

Only move something into `Shared/` when:

- at least two distinct flows clearly depend on it
- the concept remains coherent outside its original feature
- the move improves clarity more than it increases indirection

## TrestleKit

TrestleKit holds the Trestle protocol's types and the client the app uses to reach a runner. Nothing else goes there, and it imports no UI framework, which SwiftLint enforces. It's the wire contract, not a `Shared/` folder for the app.

## The Go Module

`Runner/` builds the one `trestle` binary, whose roles are the runner, the CLI, and the TUI (§1 of the plan). `cmd/trestle` only parses arguments and hands off to packages in `internal/`, named by what they do. The CLI and TUI reach the runner through the protocol, the same as any other client, and never through the runner's packages directly, so the protocol stays the only contract.

## Three Clients, One Protocol

TrestleKit in Swift, the Linux app in C++, and the CLI and TUI in Go each implement the protocol. They stay in step through the spec and fixtures in `Protocol/`, never through shared code. A change to the protocol changes the spec and its fixtures first, then each client.

## Refactor Heuristics

When changing code:

1. Move related files closer together first.
2. Extract small feature-local collaborators second.
3. Reevaluate whether any higher-level abstraction is actually necessary.

When touching a large file:

- prefer carving out focused, named collaborators
- keep those collaborators in the same feature directory by default
- stop extracting when the top-level object becomes a clear composer rather than a god object

## Reference Example

No feature has been named as the reference example yet. Once one clearly shows the desired direction, name it here. It should have:

- thin top-level view composition
- feature-local workflows and coordinators
- nearby state and supporting objects
- user-behavior-driven names
