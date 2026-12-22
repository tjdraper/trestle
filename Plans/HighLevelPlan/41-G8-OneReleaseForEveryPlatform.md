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
