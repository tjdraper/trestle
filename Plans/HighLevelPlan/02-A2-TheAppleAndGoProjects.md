# A2. The Apple and Go projects

**Phase A: Foundations** · Engine, 1 session

References like §3 point to [00-Info.md](00-Info.md). Done on Ivy.

- **The repository's folders** (§3), with `Linux/` and `Transcript/` left for A3.
- **`Runner/`:** a Go module building the `trestle` binary, which for now prints its version. `gofmt` and `golangci-lint` configured, and a placeholder test. The Linux build has no cgo; the Mac build may use cgo (§3).
- **`Apple/`:** `Trestle.xcodeproj` with one multiplatform app target showing an empty window, and `TrestleKit` as a local Swift package with a placeholder test. Swift 6, with `SWIFT_DEFAULT_ACTOR_ISOLATION = MainActor` for the app. Minimum macOS 26, iOS 26, and iPadOS 26. Hardened runtime, and no App Sandbox (§2). The app's icon is `Apple/Trestle.icon`, from A1; `Icons/GenerateIcons.swift` draws it, so change the script rather than the icon.
- **Signing from a gitignored `.xcconfig`** holding the team ID and bundle ID prefix, with a checked-in template, as in Hive. Debug builds get their own bundle ID.
- **SwiftLint** through the SwiftLintPlugins package, with Locus Write's `.swiftlint.yml` adapted, and a rule that keeps UI frameworks out of TrestleKit.
- **`LICENSE`:** MIT.
- **AGENTS.md** gains this project's sections, adapted from Hive's: security (the rules in §8 and §10, each needing a test for its refusal), build quality, Go conventions, using Ivy, tests, logs, Swift 6 concurrency, color and dark mode, and the review standard.
- **`Architecture/README.md` and `Architecture/ReviewChecklist.md`,** adapted from Hive's.

## Scripts

- `Scripts/build-and-test.sh`: builds and tests the Go module, the Apple app for macOS and the iOS Simulator, and TrestleKit, and fails on any warning. A3 adds the Linux app and the transcript.
- `Scripts/install-test-build.sh` with `--mac`, as in Hive and Locus Git Gui. Options for installed builds, iPad, and iPhone come with the slices that need them.

**Done when:** `Scripts/build-and-test.sh` passes with zero warnings on Ivy, and a fresh clone with only the template filled in builds.
