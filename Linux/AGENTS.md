# The Linux app

This folder is Trestle for Linux, written in C++20 and Qt 6 Quick. The root AGENTS.md applies here too, apart from its sections marked as the Apple app's; this file says what's different. The Mac app is the specification, as it is for Locus Git Gui's Linux port, whose `Linux/` this folder's setup is copied from.

## Building

- `bin/build` builds the app into `build/clu`, Debug by default.
- `bin/build --ubuntu` builds the same in the Ubuntu 22.04 container (GCC 11, glibc 2.35, Qt's own binaries for Qt 6.12.1) into `build/ubuntu-22.04`. `Scripts/build-and-test.sh` runs it, since GCC 11 lacks `std::format` and parts of `<ranges>` that Clu's GCC has.
- `bin/test` builds and runs the Qt Test binaries offscreen.
- `bin/run` builds and starts the app with its log on standard error.

The app's binary is `trestle-app`, since the runner and CLI are already `trestle`. Its `.desktop` entry, icon, and Wayland app ID are `trestle`, not a reverse-DNS ID, so nothing team-specific is in the repository.

Every build has zero warnings. The compiler's (`-Wall -Wextra -Wpedantic`), `clang-tidy`'s (`.clang-tidy`, standing in for SwiftLint), and `qmllint`'s (`src/.qmllint.ini`) are errors, so a build with a warning fails. Format C++ with `clang-format` (`.clang-format`). The container has no `clang-tidy`, so Clu's build is the one that runs it.

What Clu needs installed: `cmake`, `ninja`, `gcc`, `clang` (for `clang-tidy` and `clang-format`), `qt6-base`, `qt6-declarative`, `qt6-svg`, `qt6-wayland`, and `docker`, and for the rest of `Scripts/build-and-test.sh`, `go`, `golangci-lint`, and `npm`.

## Tests

Each test binary compiles only the app files it tests, as in Locus Git Gui's `tests/CMakeLists.txt`, so a test never starts the app. Tests pass temporary folders to anything that reads the disk, and never touch the user's own Omarchy theme, runtime folder, or settings. The root AGENTS.md's rules for tests hold: no real harness, no real login, and no real keyring.

## Logs

Each feature logs under its own `Q_LOGGING_CATEGORY`, named `trestle.<feature>`, and the root AGENTS.md's rule on what may be logged holds. Until the app logs to the journal, as Locus Git Gui's `JournalLog` does, `bin/run` shows its log on standard error.

## Threads

Everything runs on the main thread, as the Apple app's code runs on the main actor. Processes and network calls are already asynchronous on Qt's event loop; write them as QCoro coroutines. Only pure functions, such as parsing a large output, run on other threads (`QtConcurrent`), taking and returning values and touching no `QObject`.

## Layout

`src/<Feature>/` uses the Apple app's folder names (`src/Dashboard/`, `src/SessionView/`), so a Mac file and its port are found under the same name, and `Architecture/README.md` applies as it is. Tests are in `tests/<Feature>/`, packaging in `packaging/`, scripts in `bin/`. C++ owns state and work, as `QObject`s registered with `QML_ELEMENT`; QML owns layout and interaction. A folder with a `QML_ELEMENT` goes on the include path in `src/CMakeLists.txt`, since QML type registration includes headers by their bare names. Every visible string goes through `tr()` or `qsTr()`.

## Colors

Color views with a `Theme` singleton's roles, never with literal colors, once the first view that needs colors ports Locus Git Gui's `src/Theme/`. Its roles follow the Omarchy theme live, or the desktop's light or dark elsewhere, so check every view in a light and a dark theme (`omarchy-theme-set "Rose Pine"` and `omarchy-theme-set "Tokyo Night"`, switching back to the user's theme afterwards). The transcript takes its colors from the app (§10 of the plan).

## Using Clu

Clu is the Omarchy computer the Linux app is built on, and several threads share its one screen. Any thread that launches, drives, or screenshots the app takes the screen lease first, as `~/.config/amp/AGENTS.md` describes (`screen-lease acquire -m "trestle: …"`). With the lease, launch and drive the app without asking, close every window you opened, and release the lease before ending the turn. Never unlock a locked session. Tests, builds, and QML rendered offscreen (`QT_QPA_PLATFORM=offscreen`) need no lease.

Omarchy's launcher is its shell's menu, opened with Super+Space; typing in its search box finds apps, and it starts them with `uwsm-app`. Super+Space sent with `wtype` doesn't always open it, so open it with `omarchy-menu summon root` before typing.

## Using Ivy

Ivy, an M4 Mac reached as `ssh ivy`, builds the aarch64 releases in OrbStack's Docker and runs the ARM virtual machine (`~/VMs/omarchy-arm/`, in UTM). Its login shell is fish, so send it single-quoted commands, or `bash -lc "…"` for anything with Bash syntax. It's short of memory and other threads use it, so nothing of ours keeps running there after a build or a check, and OrbStack is left running or stopped as it was found.

Ivy's screen is shared the way Clu's is, through its own lease, which Ivy's `~/.config/amp/AGENTS.md` describes to threads running there. From Clu, the command isn't on the PATH over SSH, and the thread's ID isn't in the remote environment, so pass it: `ssh ivy '~/.local/bin/mac-gui acquire --owner <thread ID> -m "trestle: …"'`, then `… mac-gui release --owner <thread ID>` when done, and `… mac-gui status` to see who holds it. Take it before opening UTM, starting or stopping the virtual machine from its window, or taking screenshots there.

An SSH session on Ivy has none of macOS's privacy permissions, so from Clu `screencapture` fails ("could not create image from display"), `utmctl` fails with Automation's "not permitted" error (-1743), and AppleScript waits on an Automation prompt nobody can answer. Don't change Ivy's privacy settings to get around it. `open "utm://start?name=<VM name>"` goes through Launch Services instead and may start the virtual machine over SSH; it hasn't been tried yet. When something needs Ivy's own session, start a thread on Ivy's Amp runner with the newest Sonnet at medium effort, only to run the commands you give it and reply to your thread, since it runs as a local process there. Inside the virtual machine, SSH works once it's turned on there, and `grim` takes its screenshots.
