# G8. One release for every platform

**Phase G: The Linux app** · Engine, 1–2 sessions, needs you

References like §2 point to [00-Info.md](00-Info.md). Done before 2026.9, which is also the release G6 needs to check updates on Linux. Start it on Ivy, where the release runs; Ivy already reaches Clu and its Docker over SSH (`clu-omarchy`).

2026.8 is spread over three commits. `Scripts/release.sh` builds the Mac app, then commits and tags, but `Scripts/release-linux.sh` builds from that tag, so its feeds and checksums can only go in a later commit. A fix for the iPhone and iPad landed between the two, and the release notes never mention Linux. Leave 2026.8 as it is, since its tag is published.

## One command, one commit, one tag

`Scripts/release.sh <version>`, on Ivy, builds everything:

1. **Checks first:** `main` is clean and in step with GitHub, the version isn't tagged, the notes are written, the signing and notary keys are there, Clu answers, and both computers have a passing test record for this code (below).
2. **Builds every platform from that one commit:** the Mac app and the aarch64 Linux builds on Ivy, and the x86_64 Linux builds on Clu. Every signature is made on Ivy, so Clu no longer needs the update key.
3. **Writes the release commit's changes:** the version, the notes, the three feeds, and the PKGBUILD with its `.SRCINFO`. It changes nothing else, so the tag's code is the code that was built.
4. **Prints the commands to publish,** and publishes nothing itself. They commit and tag, upload every file to a draft GitHub release, push `main` and the tag together (`git push --atomic`), and publish the draft. If something else reached `main` during the build, the push is refused whole, so no tag is left on a commit outside `main`.
5. **TestFlight** gets its build from the tag. Building from the working tree stays, for trying a change on an iPad or iPhone, and so does uploading a version again before its build expires.

A build that fails on any platform holds up the whole release, since the versions would split again otherwise. `--rebuild`, for a new Qt minor on Arch, still makes a later commit of its own. `--rehearsal` covers Linux too.

## One set of release notes

`docs/release-notes/<version>.md` is the GitHub release's description, and is shown by Sparkle, by the Linux app's `UpdateSheet`, and as TestFlight's "What to Test". An item for only some platforms says which, as in "On the Mac and iPad". The feed isn't signed, only the downloads are, so `UpdateSheet` shows the notes with no raw HTML and loads no images.

## Tests before the commit, not during the release

Release builds compile and run no tests. Instead, the code is known to have passed:

- **A record of what passed.** `Scripts/build-and-test.sh` hashes the files each part of it tests, tracked or not, and keeps the hash inside `.git` when that part passes. It's kept only if the files are the same after the run as before it. A part whose files already have a record is skipped, with a flag to run it anyway.
- **A pre-commit hook,** in `Scripts/hooks/`. It hashes what's staged and refuses the commit when a part this computer can test has no record, printing the command to run. It never runs the tests itself. A part only the other computer can test goes through, with a line saying so, and plans, docs, and release notes need no record. Each clone turns it on once with `git config core.hooksPath Scripts/hooks`.
- **The release check.** The release reads the records on Ivy and Clu and refuses unless every part has one for the commit it builds. This is what protects a release, since `git commit --no-verify` skips the hook, as splitting tested code into two commits needs.

| Changed | On Clu | On Ivy |
| --- | --- | --- |
| Linux app | needs a record | goes through |
| Mac, iPhone, and iPad app | goes through | needs a record |
| Runner, transcript, or protocol | needs a record | needs a record |
| Plans, docs, and release notes | goes through | goes through |

Two things only the release builds test today:

- **Optimized code.** `bin/test --ubuntu` builds Debug, and GCC 11's miscompiled coroutines may show only in a Release build, so it builds Release instead.
- **Linux on arm64.** In place of its tests, each AppImage is started once, offscreen in its container, and has to load a transcript page with the sandbox on.

## Shorter builds

2026.8 took about 38 minutes: 35 for Linux, whose four builds ran one after another, and 3 for the Mac. In order of what each is worth:

1. **Clu and Ivy build at the same time.** Clu's two builds took 20 minutes, and Ivy's two took 14.
2. **No tests are compiled.** They're 411 of the 752 C++ files in each build.
3. **QCoro, qtkeychain, and ZXing are built into the container images,** at the versions `cmake/Dependencies.cmake` pins. They're 131 of the rest.

That should come to about 7 minutes, which is an estimate from the number of files. Ivy is short of memory, so check how the Mac and arm64 builds run side by side, and measure each step before trying anything further.

**Done when:** 2026.9 goes out for the Mac, Linux, iPhone, and iPad from one command, one commit, and one tag, with one set of notes shown everywhere; the script refuses code that hasn't passed on both computers; the hook refuses an untested change on each computer and lets the other's through; and the release's build time is written here.

## Progress

**Session 1 (2026-12-22):** built and tried with rehearsals. Nothing is published, and the hook isn't turned on.

- **Records, the hook, and the release check:** `Scripts/tested-code.sh` names each part's code with a hash, the same in the working tree, staged, or committed. `Scripts/build-and-test.sh` tests in parts (the runner, the transcript, and the computer's app) and records each in `.git/trestle-tested`. `Scripts/hooks/pre-commit` was tried in throwaway clones on Ivy and Clu, and does what the table above says on both.
- **What the hash leaves out:** the version numbers a release writes into the Xcode project, since the release commit would otherwise need its own test run; `Linux/packaging/`'s files that only a release uses; the runner, in the apps' parts, since its own part tests it; and `.md` files.
- **Linux builds without tests** (`TRESTLE_TESTS=OFF`), and `bin/test --ubuntu` as a Release. `Linux/bin/check-appimage` starts each AppImage and waits for the app to log that a transcript page loaded in the whole sandbox.
- **Docker refuses user namespaces,** so in a container, as `TranscriptPageTests` has always run there, Chromium's sandbox is only its seccomp filter. The AppImage's container runs with `--security-opt seccomp=unconfined`, so the start check covers the whole sandbox.
- **Libraries in the images:** `Linux/packaging/libraries/` builds QCoro, qtkeychain, and ZXing from the pins in `Linux/cmake/Dependencies.cmake`, in images named by a hash of the pins and the image under them.
- **The runner for Linux** is built on Ivy without a container, with the exact Go version in `Runner/go.mod`. Ivy and Clu make the same binaries, byte for byte.
- **`Scripts/release.sh`** covers everything, with its parts in `Scripts/release/`. `Scripts/release-linux.sh` and `Linux/packaging/Updates.template.env` are gone, since Ivy signs everything. It builds from a copy of the commit rather than the working tree, and changes the repository only once every platform has built, so a failed release leaves nothing to undo.
- **Notes:** in the Linux feeds and `UpdateSheet`, with HTML shown as text and images replaced by their descriptions (`ReleaseNotes`), and in TestFlight's What to Test, once Apple has processed an upload from a tag.
- **File permissions:** the builds took on the umask of whoever ran the release, which left the first rehearsal's `/usr/lib/trestle` closed to everyone but root. The scripts now set their own, and a release refuses a tarball holding anything only its owner can read.
- **The updated `UpdateSheet`** was seen in light and dark, in a headless desktop on Clu, and a signed AppImage update from one rehearsal to the next installed and restarted.
- **The keyring on a newer computer:** the G6 session found that 2026.8's x86_64 AppImage couldn't read the keyring on Clu, since it bundled Ubuntu 22.04's `libsystemd`. The container's start check can't show that, so the release also starts the x86_64 AppImage on Clu itself (`Linux/bin/check-appimage-keyring`), with a session bus and a throwaway keyring of its own, so it never loads the real pairing keys or hands over to an open Trestle. It refuses an AppImage with the fault. Nothing like it covers aarch64.

**What was measured:** a rehearsal takes 7½ to 8½ minutes with the container images already built, against about 38 for 2026.8.

| Build | Time |
| --- | --- |
| Mac app, on Ivy, beside the arm64 builds | 2¼ min (under 2 alone) |
| Both arm64 builds, on Ivy, one after the other | 4¼–5 min |
| x86_64 Arch package, on Clu | 6 min |
| x86_64 AppImage, on Clu, beside it | 6½–7 min |

- Ivy kept at least 62% of its memory free with the Mac and arm64 builds side by side, and swapped no more than before.
- The two x86_64 builds are the longest, with all of Clu's 8 cores busy, so they're what to look at if this needs to be shorter.
- A rehearsal isn't notarized, so a release takes as much longer as Apple does.
- Testing everything on Clu took 33 minutes from nothing, and 10 after a change to the Linux app. On Ivy it took 1.

**2026.9 (2026-12-23)** was the first real release, for the Mac, Linux, iPhone, and iPad, from one command, with its commit and tag on `6bf9c26`.

- **It took 7 minutes 45 seconds,** Apple's notarization included, against about 38 for 2026.8. The Mac app was done in 3½ minutes, the arm64 builds in 5, and the x86_64 builds, still the longest, in 7.
- **The printed commands worked** as they are. The same notes are on GitHub, in all three feeds, and in TestFlight's What to Test.
- **The release refuses untested code:** tried in a throwaway clone on Ivy, where the released code got past the check, and one untested line in the runner was refused for both computers before anything was built.
- The hook is on in both checkouts.
