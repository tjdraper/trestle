# The Linux app

This folder is Trestle for Linux, written in C++20 and Qt 6 Quick. The root AGENTS.md applies here too, apart from its sections marked as the Apple app's; this file says what's different. The Mac app is the specification, as it is for Locus Git Gui's Linux port, whose `Linux/` this folder's setup is copied from.

## Building

- `bin/build` builds the app into `build/clu`, Debug by default.
- `bin/build --ubuntu` builds a Release in the Ubuntu 22.04 container (GCC 11, glibc 2.35, Qt's own binaries for Qt 6.12.1) into `build/ubuntu-22.04`, since GCC 11 lacks `std::format` and parts of `<ranges>` that Clu's GCC has.
- `bin/test` builds and runs the Qt Test binaries offscreen, and `bin/test --ubuntu` does in the container, since GCC 11 has miscompiled coroutine code in Locus Git Gui in ways that only showed when the tests ran, and optimizing may bring out more. `Scripts/build-and-test.sh` runs both.
- `bin/build` first builds the transcript (`Transcript/`) with `npm` and copies its bundle to `build/transcript`, which the app embeds and the container, which has no Node, sees.
- For a quick build while working, without `clang-tidy`: `cmake -S . -B build/quick -G Ninja -DTRESTLE_CLANG_TIDY=OFF`. Finish with `bin/test`, which runs it.
- `bin/run` builds and starts the app with its log on standard error.

The app's binary is `trestle-app`, since the runner and CLI are already `trestle`. Its `.desktop` entry, icon, and Wayland app ID are `trestle`, not a reverse-DNS ID, so nothing team-specific is in the repository.

Every build has zero warnings. The compiler's (`-Wall -Wextra -Wpedantic`), `clang-tidy`'s (`.clang-tidy`, standing in for SwiftLint), and `qmllint`'s (`src/.qmllint.ini`) are errors, so a build with a warning fails. Format C++ with `clang-format` (`.clang-format`). The container has no `clang-tidy`, so Clu's build is the one that runs it.

What Clu needs installed: `cmake`, `ninja`, `gcc`, `clang` (for `clang-tidy` and `clang-format`), `qt6-base`, `qt6-declarative`, `qt6-svg`, `qt6-wayland`, `qt6-webengine`, `wayland`, `pkgconf`, `libsecret`, `openssl`, and `docker`, and for the rest of `Scripts/build-and-test.sh`, `go`, `golangci-lint`, and `npm`.

QCoro, qtkeychain, and ZXing are downloaded at pinned versions and built statically by `cmake/Dependencies.cmake`, never installed from a package. The release's images have them already built from the same file (`packaging/libraries/`). OpenSSL comes from the system, since Qt's TLS loads the system's too.

## Qt WebEngine

The transcript is a `WebEngineView` (§10 of the plan). A4 ran one in a throwaway AppImage on Clu and in the ARM virtual machine: it loaded a page from a custom URL scheme whose handler sent `Content-Security-Policy: default-src 'self'` with `QWebEngineUrlRequestJob::setAdditionalResponseHeaders`, the policy blocked inline script, inline style, a remote image, and `fetch`, and the renderer ran in its own user, PID, and network namespaces under seccomp (`Seccomp: 2` in `/proc/<pid>/status`). It added about 110 MB to the AppImage on each architecture.

- **WebEngine has its own version,** 6.140.x for Qt 6.12.1, and ships as an extension in Qt's online repository (`https://download.qt.io/online/qtsdkrepository/<linux_x64|linux_arm64>/extensions/qtwebengine/6121/`), which aqt 3.3 can't install. Download the archive and pin its checksum, as the AppImage tools are. It needs the `qtwebchannel` and `qtpositioning` modules, and `qtserialport`, since Positioning's plugins link it; the AppImage drops `plugins/position` and SerialPort afterwards.
- **x86_64:** Qt's build is made on RHEL 9.6 and needs glibc 2.34, so it fits the Ubuntu 22.04 image beside Qt's own binaries.
- **arm64:** Qt's build is made on Ubuntu 24.04 and needs glibc 2.38, and links more of the system's libraries (Opus, WebP, lcms2, minizip, snappy, and libSM for Qt's xcb plugin). It can't run on Ubuntu 22.04, so the arm64 AppImage is built on Ubuntu 24.04 with Qt's own binaries, as A4 tested, and needs Ubuntu 24.04, Debian 13, or newer. Building WebEngine from source to keep 22.04 would mean a Chromium build of hours on Ivy for each Qt release (§17 of the plan).
- **linuxdeploy-plugin-qt** deploys `QtWebEngineProcess`, its resources, locales, and `qt.conf` on its own. `QML_SOURCES_PATHS` has to name folders, since `qmlimportscanner` ignores a file, and must not include a build folder.
- **Ubuntu 23.10 and later** block unprivileged user namespaces through AppArmor, unless an AppArmor profile allows them for an app, which an AppImage can't install for itself. There, WebEngine doesn't fail: Chromium runs each page under its seccomp filter alone, in the app's own user, PID, and network namespaces, and says nothing. G6 found this in an Ubuntu 24.04 virtual machine. `TranscriptSandbox` compares each page's user namespace with the app's, and a notice shows how to install the profile, which gave the pages their namespaces back there. Never turn the sandbox off (`QTWEBENGINE_DISABLE_SANDBOX`, `--no-sandbox`).
- **To check it,** run the AppImage in Ubuntu's 24.04 cloud image under QEMU on Clu, headless, with `sway` on its headless backend and `grim` for screenshots, reached over SSH. The server image needs `libopengl0`, which a desktop has. Clu itself can't show it, since its kernel runs no AppArmor and a container shares that kernel.
- **Clu** builds against Arch's `qt6-webengine`. **The Ubuntu container** downloads WebEngine's archive in its Dockerfile, pinned by checksum. In the container as `bin/build` runs it, WebEngine's sandbox is its seccomp filter alone, since Docker refuses user namespaces, so `TranscriptPageTests` runs there with that much of it.
- **The page** comes from `Session/Transcript/TranscriptSource.cpp`, which serves the bundle's files under their own scheme, the transcript's from one host and Quick Look's page from another, so each is its own origin, sends the content security policy, and blocks every other request. Messages go in through `runJavaScript` and come out through `TranscriptPort`, the one object on its web channel, whose one method takes a message and answers nothing.
- **A page waits, loaded,** for the next tab (`TranscriptPages.qml`), since loading one takes most of the 300 ms a session has to open in. A tab's `TranscriptBridge` then keeps the page, so it moves between windows with its tab.
- **The page is always behind its view** by a few frames while a window resizes, and Chromium paints nothing past its last frame. `UnpaintedEdges.qml` covers that part, and `WholePixels` keeps the page on the screen's own pixels, without which its text blurs at a scale such as 1.5.
- **A hidden window's page would come back black,** since Qt WebEngine frees its picture when its window is covered or on another workspace, and goes on drawing it afterwards. `PagePictureKeeper` prevents it, and goes in every `WebEngineView`.
- **To check resizing without the screen,** run Sway with `WLR_BACKENDS=headless`, a temporary `XDG_RUNTIME_DIR`, and an output scaled to 1.5, then resize the window with `swaymsg` and capture it with `grim`. It has no pointer of its own. For clicks, run a second `agent-pointerd` on it, with its own FIFO.
- **To measure in the page,** start a Debug build with Qt's `QTWEBENGINE_REMOTE_DEBUGGING=127.0.0.1:<port>` and drive it over Chromium's protocol, with only scratch sessions open, since any program on the computer can read the page through that port.

## Packaging

- `bin/package-appimage <file.AppImage>` builds a Release without the tests, installs into an AppDir, and runs linuxdeploy with its Qt plugin and `appimagetool`, all pinned in `packaging/appimage/` and run in that image. `--docker` does it for x86_64 on Clu. `Scripts/release.sh` runs it in the same image on each architecture, whose base is `packaging/ubuntu-22.04` (x86_64) or `packaging/ubuntu-24.04-arm64`.
- It also writes the license notices into the AppImage's `usr/share/trestle/`: the app's own, Qt's and Chromium's (`bin/qt-notices`, from Qt's own list of what's in it), and the bundled system libraries'. `<name>.qt-source.txt` goes beside it, for the LGPL. A new Qt that includes something under another license fails the build until the license's text is in `packaging/appimage/licenses/`.
- The runner is copied in last: `trestle` and `lines/` from `RUNNER_DIR` (default `build/runner-linux/<arch>`, made by `Scripts/build-runner-linux.sh`) go to `usr/lib/trestle/`, after linuxdeploy so nothing strips or patches them. The Claude adapter there is a Bun executable whose payload breaks if stripped.
- `bin/check-appimage <file.AppImage>` starts it once, offscreen in that image, and fails unless a transcript page loads in the whole sandbox. Docker's own seccomp filter refuses user namespaces, where Chromium falls back to its seccomp filter alone, so the container runs with `--security-opt seccomp=unconfined`. `TranscriptPageTests` runs in a container without that, so it only has the partial sandbox there.
- `bin/check-appimage-keyring <file.AppImage>` starts it once on the computer itself, with a session bus, a keyring, and folders of its own, and fails unless it reads that keyring. A library bundled from Ubuntu 22.04 can stop a newer computer’s `libsecret` from loading, which the container can’t show, since its libraries are the same age.
- Run the container as a normal user (`--user`), since WebEngine's sandbox refuses to start as root.
- `TRESTLE_UPDATES_FEED` and `TRESTLE_UPDATES_KEY` in the environment are compiled in; without them the app never updates.
- `bin/package-arch <tarball.tar.zst>` makes the Arch package's tarball the same way, against the system's Qt, in `packaging/arch/`'s pinned container or Arch Linux ARM's. The runner goes to `usr/lib/trestle/` there too, and the PKGBUILD links `/usr/bin/trestle` to it and never strips.
- `bin/install` builds an Arch package of the working tree against Clu's Qt and installs it, for trying the installed app. It installs without asking through `/usr/local/sbin/trestle-install-package`, a root-owned copy of `packaging/arch/install-package` with a sudoers rule for it alone, when that's set up, and otherwise asks pacman for the password. It never touches the runner's service.
- The app finds the runner in `../lib/trestle` beside its binary, then on the PATH. An AppImage copies it to `~/.local/share/trestle/runner` before turning it on, since its own files are gone once it quits, and `RunnerLeftBehind` replaces that copy after an update (`Runners/ThisComputer/RunnerFiles.h`).
- An AppImage offers to add itself to the launcher (`src/Launcher/`), from a notice once and from Help afterward. It copies in the entries and icons it carries, with `Exec` naming the AppImage, and marks each entry with `X-Trestle-AppImage`, its path. It only ever changes or removes an entry with that mark, and points one at itself at launch only when the AppImage it names is gone. To try it without touching your own launcher, run the AppImage with a scratch `XDG_DATA_HOME`, `XDG_CONFIG_HOME`, and `XDG_STATE_HOME`. For the launcher and the dock too, run a second Hyprland nested in a window, with a home, a runtime folder, and a session bus of its own, and Omarchy's shell in it (`quickshell -n -p /usr/share/omarchy/shell`). Hyprland starts neither headless nor inside Sway here.

## Tests

Each test binary compiles only the app files it tests, as in Locus Git Gui's `tests/CMakeLists.txt`, so a test never starts the app. Tests pass temporary folders to anything that reads the disk, and never touch the user's own Omarchy theme, runtime folder, or settings. The root AGENTS.md's rules for tests hold: no real harness, no real login, and no real keyring.

## Logs

Each feature logs under its own `Q_LOGGING_CATEGORY`, named `trestle.<feature>`, and the root AGENTS.md's rule on what may be logged holds. Read it with `journalctl --user -t trestle-app`, where `-o verbose` shows each entry's category as `QT_CATEGORY`. `bin/run` also shows it on standard error.

## Threads

Everything runs on the main thread, as the Apple app's code runs on the main actor. Processes and network calls are already asynchronous on Qt's event loop; write them as QCoro coroutines. A coroutine outlives whatever started it, so one on an object kept by `std::shared_ptr` (`RunnerConnection`, `RunnerLink`) holds a reference from its first line, and one on an object QML owns checks a `QPointer` to itself after each `co_await`. GCC 11, which builds the x86_64 AppImage, miscompiles objects made inside an awaited call's arguments: it crashes on a `QJsonObject`, and destroys a lambda's captures twice. Name arguments first, and keep a call given a lambda in a `QFuture`, then wait for that. Only pure functions, such as parsing a large output, run on other threads (`QtConcurrent`), taking and returning values and touching no `QObject`.

## Layout

`src/Protocol/` is the protocol's client, as TrestleKit is for the Apple app, and nothing else goes there. `src/<Feature>/` otherwise uses the Apple app's folder names (`src/Dashboard/`, `src/SessionView/`), so a Mac file and its port are found under the same name, and `Architecture/README.md` applies as it is. Tests are in `tests/<Feature>/`, packaging in `packaging/`, scripts in `bin/`. C++ owns state and work, as `QObject`s registered with `QML_ELEMENT`; QML owns layout and interaction. A folder with a `QML_ELEMENT` goes on the include path in `src/CMakeLists.txt`, since QML type registration includes headers by their bare names. Every visible string goes through `tr()` or `qsTr()`.

## QML

- Every command is an `Action` in `App/AppActions.qml`, with its title, shortcut, and when it's enabled. The menu bar, context menus, and palette all use it from there.
- Menus are `FittedMenu`s of `CommandItem`s. To leave an item out, set `isOffered`. Never size one by its `visible`, which is false for every item while its menu is closed, so the menu would open with no height.
- A button's menu is a `ButtonMenu`, opened with `toggle()`. Any other popup a button opens sets `Popup.CloseOnPressOutsideParent`. Otherwise the press on the button closes it, and the click opens it again.
- Show a sheet in a window of tabs with `TabWindow.present`, which keeps the window's commands from running behind it.

- A session's tab holds what outlasts its view: its `SessionFollower`, `TranscriptBridge`, `SessionBar`, `SessionFiles`, and `Composer`. The composer's text is a `QTextDocument` the editor is given, so its undo history outlasts the view too.

## Colors

Color views with the `Theme` singleton's roles, never with literal colors. `src/Theme/ThemePalette.h` says which of the Mac's semantic colors each role stands for. A window that shows menus or tooltips sets its own `palette` from the roles, as `TabWindow.qml` does, since popups otherwise stay light in a dark theme. So does every other window and every popup with controls, as `Sheet.qml` does. Set `windowText`, `text`, and `buttonText` in each of `palette.active`, `palette.inactive`, and `palette.disabled`: `palette.text` sets all three groups, so disabled controls wouldn't dim. The roles follow the Omarchy theme live, or the desktop's light or dark elsewhere, so check every view in a light and a dark theme (`omarchy-theme-set "Rose Pine"` and `omarchy-theme-set "Tokyo Night"`, switching back to the user's theme afterwards). The transcript takes its colors from the app (§10 of the plan).

## Using Clu

Clu is the Omarchy computer the Linux app is built on, and several threads share its one screen. Any thread that launches, drives, or screenshots the app takes the screen lease first, as `~/.config/amp/AGENTS.md` describes (`screen-lease acquire -m "trestle: …"`, with `--owner <session ID>` from Claude Code). With the lease, launch and drive the app without asking, close every window you opened, and release the lease before ending the turn. Never unlock a locked session. Tests, builds, and QML rendered offscreen (`QT_QPA_PLATFORM=offscreen`) need no lease.

Omarchy's launcher is its shell's menu, opened with Super+Space; typing in its search box finds apps, and it starts them with `uwsm-app`. Super+Space sent with `wtype` doesn't always open it, so open it with `omarchy-menu summon root` before typing.

## Using Ivy

Ivy, an M4 Mac reached as `ssh ivy`, builds the aarch64 releases in OrbStack's Docker and runs the ARM virtual machine (`~/VMs/omarchy-arm/`, in UTM). Its login shell is fish, so send it single-quoted commands, or `bash -lc "…"` for anything with Bash syntax. It's short of memory and other threads use it, so nothing of ours keeps running there after a build or a check, and OrbStack is left running or stopped as it was found.

Ivy's screen is shared the way Clu's is, through its own lease, which Ivy's `~/.config/amp/AGENTS.md` describes to threads running there. From Clu, the command isn't on the PATH over SSH, and the thread's ID isn't in the remote environment, so pass it: `ssh ivy '~/.local/bin/mac-gui acquire --owner <thread ID> -m "trestle: …"'`, then `… mac-gui release --owner <thread ID>` when done, and `… mac-gui status` to see who holds it. Take it before opening UTM, starting or stopping the virtual machine from its window, or taking screenshots there.

An SSH session on Ivy has none of macOS's privacy permissions, so from Clu `screencapture` fails ("could not create image from display"), `utmctl` fails with Automation's "not permitted" error (-1743), and AppleScript waits on an Automation prompt nobody can answer. Don't change Ivy's privacy settings to get around it. `open "utm://start?name=Omarchy%204%20ARM64"` does nothing over SSH, even with the virtual machine in UTM's list (G6), so a session on Ivy starts it by pressing its play button in UTM's window, through System Events. `utmctl` is refused there too. Once it's running, `ssh ivy 'arp -an'` shows its address on UTM's bridge (`192.168.64.2` in A4), and `ssh ivy 'ssh omarchy@<address> …'` reaches it with Ivy's key. `systemctl poweroff` over SSH needs a password, and UTM's "Request power down" left it running in A4, so stop it from UTM's window with Virtual Machine > Power > Force shut down. When something needs Ivy's own session, start a thread on Ivy's Amp runner with the newest Sonnet at medium effort, only to run the commands you give it and reply to your thread, since it runs as a local process there. Inside the virtual machine, SSH works once it's turned on there, and `grim` takes its screenshots.
