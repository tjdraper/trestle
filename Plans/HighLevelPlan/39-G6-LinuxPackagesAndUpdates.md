# G6. Linux packages and updates

**Phase G: The Linux app** · Engine, 1–2 sessions, needs you

References like §2 point to [00-Info.md](00-Info.md).

Adapted from Locus Git Gui's `Linux/packaging/` and `Scripts/release-linux.sh`.

- **An AppImage** for x86_64 and arm64, with `trestle` and the Claude line's folder inside, adapter and skill plugin included (F7), and an **Arch package** (§2).
- **Qt WebEngine in the AppImage,** as `Linux/AGENTS.md` describes. The x86_64 AppImage is built on Ubuntu 22.04 and the arm64 one on Ubuntu 24.04, both with Qt's own binaries, so arm64 drops Locus Git Gui's Qt built from source (§17).
- **Where WebEngine runs under part of its sandbox,** such as Ubuntu 23.10 and later without an AppArmor profile, where Chromium keeps its system call filter but makes no namespaces, the app says why and how to fix it, and never turns the sandbox off.
- **Installing the runner** as a `systemd --user` service from the app, the Linux counterpart of E1. G1's Turn On runs `trestle runner install` with the `trestle` beside the app's binary, or else on the PATH. The service runs whatever path that copy has, and an AppImage's is gone once the app quits, so the AppImage has to copy `trestle` and its lines somewhere lasting first, and replace them when it updates.
- **Updates** for the AppImage from an appcast, checked against the update key, as Locus Git Gui's are.
- **The toolbar's notices area,** as E9 builds it on the Mac, with a harness's available update and its Update button.
- **The tarball** of `trestle` and the Claude line's folder, with its adapter and the plugin carrying Trestle's skill (F7), for computers that only run sessions, and `trestle update`, which checks the same feed and key and restarts the runner.
- **The icon** from A1 installed into `hicolor`: `Linux/packaging/trestle.svg` as `scalable/apps`, and each `Linux/packaging/icons/<size>/trestle.png` as `<size>/apps`, with the 256 px PNG at the AppImage's root. The files are named `trestle`, not a reverse-DNS ID (§15).
- **`bin/install`** for test builds, as Locus Git Gui has it.

- **The AppImage offers to add itself to the launcher.** Nothing else does, so a downloaded AppImage is in no launcher and can't be pinned to a dock. A notice under the bell offers it once, with Add and Not Now, and Help keeps it as Add to Launcher… afterward, or Remove from Launcher once it's added.
  - **What it adds:** the `trestle.desktop` and `trestle-quick-look.desktop` it carries, with `Exec` naming the AppImage, in `~/.local/share/applications`, and its icons in `~/.local/share/icons/hicolor`. The files keep their names, since the windows' app IDs match them.
  - **When the AppImage has moved,** the entry points nowhere, so at launch the app points an entry it wrote at the file it's running from. It never changes one it didn't write.
  - **Not offered** when a `trestle.desktop` is already there from anything else, such as the Arch package.

**Done when:** the AppImage runs on Clu and in the ARM virtual machine on Ivy, installs the runner, and updates itself to a newer build; the tarball on Clu updates itself with `trestle update`; and an AppImage added to the launcher from its own notice opens from there, can be pinned to Omarchy's dock, and still opens after the file is moved and run once.

## Progress

Split in two: the engine first, then the parts a person sees and the checks on real systems.

**Session 1 (done):**

- Linux releases share the Mac's version, tag, and GitHub release, since apps compare a runner's version with their own. `Scripts/release-linux.sh <version>` builds from the tag, after the Mac release is pushed (`Scripts/README.md`).
- The AppImage (`Linux/bin/package-appimage`): built and run offscreen on Clu, and built on Ivy, whose tests passed there with the sandbox on. Not yet run in the ARM virtual machine.
- The Arch package (`Linux/bin/package-arch`, `Linux/packaging/arch/`, `Linux/bin/install`): the x86_64 package was built in its pinned container, and its install checker accepts it and refuses tampered copies. aarch64 hasn't been built.
- The runner goes in `usr/lib/trestle/` in both, with `/usr/bin/trestle` a link to it in the Arch package. An AppImage copies it to `~/.local/share/trestle/runner` before Turn On, and after an update `RunnerLeftBehind` replaces that copy and calls `runner/restart`.
- AppImage updates: `AppUpdater` checks `docs/linux-appcast.xml` at launch and daily, and checks each download against the update key with OpenSSL. Help > Check for Updates… opens `UpdateSheet` to install.
- The runner's tarball and `trestle update`, which checks `docs/linux-runner-appcast.xml` and the key, replaces `trestle` and its lines in place, and restarts the runner it replaced through `runner/restart`.
- Signing uses the Mac's Sparkle key from the Secret Service, through `openssl`.

**Session 2:**

- Done: the notices area (`Linux/src/Notices/`), a bell with a count at the right end of each window's tab bar, opening a panel. It holds what the Mac's does: the app's waiting update, the runner's restart into this copy's version and its failure, a runner that isn't turned on or is stopped (Turn On), and each runner's notices, a harness's update with its Update button among them. The Linux client now reads each line's `quota`, `runner/status` and `runner/changed` with `pairingFailures`, and each project's `access` (fixture 21). A copy a package manager installed offers no Check for Updates. Checked in a Debug build on Clu, in a light and a dark theme, with real notices absent and sample ones added for the check and removed after: the bell, its count, the cards with long text, one or two buttons, or none, a busy one, scrolling, and Install… opening the update sheet.
- Done: where WebEngine runs under part of its sandbox, the app says why and how to fix it. In an Ubuntu 24.04 virtual machine on Clu, the pages ran under Chromium's seccomp filter in the app's own user, PID, and network namespaces, and AppArmor logged its refusal; with the profile the app now offers installed, each page had namespaces of its own again. `TranscriptSandbox` compares each page's user namespace with the app's, and a notice opens a sheet with the profile and the commands to install it. For an AppImage, the profile matches every folder its mount could take (`/tmp/.mount_Trestl*`), so a program the person runs could start from such a folder to use namespaces too, which the sheet says. The AppImage with the check, run in the virtual machine without the profile, logged it and counted the notice in the bell; the panel and the sheet, and Copy, were checked in a Debug build on Clu made to report the same. Qt doesn't pass `renderProcessPidChanged` on to QML, so each page is checked once it has loaded.
- Done: the first real `Scripts/release-linux.sh` run, for 2026.8, which built both Arch packages, both AppImages, and both runner tarballs, with the containers run as a normal user. The feeds are live, and Clu's runner is on the release's tarball, where `trestle update --check` reads its feed. The checks of an update need 2026.9, which [G8](41-G8-OneReleaseForEveryPlatform.md) releases.
- Done: 2026.8's aarch64 AppImage in the ARM virtual machine (2026-12-22). It opened in the machine's own theme with each page in namespaces of its own, Turn On copied the runner to `~/.local/share/trestle/runner` and started it at login, the runner kept going after the app quit, and the app connected to it when opened again. The AppImage is left there as `~/Applications/Trestle.AppImage`, with its runner on, to update to 2026.9.
- Done: 2026.8's AppImage in the ARM virtual machine updated itself to 2026.9 (2026-12-23). Install and Restart in its update sheet replaced the file, the app restarted as 2026.9, and it replaced `~/.local/share/trestle/runner` and restarted the runner, which answered as 2026.9.
- Done: `trestle update` from 2026.8 to 2026.9 (2026-12-23), in the Ubuntu 24.04 virtual machine on Clu, since a session Clu's runner runs can't restart that runner. What it installed is identical to 2026.9's tarball, and the runner restarted into it.
- Done: 2026.8's x86_64 AppImage on Clu (2026-12-22). It opened, reached Clu's runner, and drew a session with the whole sandbox, but couldn't read the keyring, so it had no paired runners. It bundles Ubuntu 22.04's `libsystemd`, which Clu's newer `libmount` refuses, so `libsecret` didn't load. `bin/package-appimage` now leaves out `libdbus`, `libsystemd`, and the libraries only that needs. An AppImage built that way read the keyring and reached both runners on Clu, and still starts on Ubuntu 24.04. 2026.8 has the fault, and 2026.9 fixes it. Turn On wasn't tried on Clu, since it would need the runner taken off first, and the virtual machine covered it.
- Done: `trestle-install-package` and its sudoers rule are set up on Clu, so `bin/install` installs without a password.
- Done: the offer to add the AppImage to the launcher (`Linux/src/Launcher/`, 2026-12-23). The entries it writes carry an `X-Trestle-AppImage` key with the AppImage's path, which is how it knows its own. At launch it points an entry at itself only when the AppImage that entry names is gone, so trying a second copy doesn't take the first one's entry. An AppImage of the working tree was checked on Clu in a second Hyprland and Omarchy shell with a home of their own: added from its notice, it opened from the launcher, was kept in the dock from the dock's menu, and, after moving to a folder with a space in its name and running once, opened from the dock again. Help's Remove and Add, and Not Now, worked too. `uwsm-app`, which Omarchy starts apps through, was a stand-in there, since it needs a systemd session. The launcher only noticed the entry when `~/.local/share/applications` was there as Omarchy's shell started.
- Clu's own entries, set up by hand for 2026.9, have no such key, so the app leaves them alone and offers nothing there. To hand them to the app once a release has this, delete both entries and choose Add to Launcher… in Help.
