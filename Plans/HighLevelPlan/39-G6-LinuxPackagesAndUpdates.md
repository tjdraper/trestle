# G6. Linux packages and updates

**Phase G: The Linux app** · Engine, 1–2 sessions, needs you

References like §2 point to [00-Info.md](00-Info.md).

Adapted from Locus Git Gui's `Linux/packaging/` and `Scripts/release-linux.sh`.

- **An AppImage** for x86_64 and arm64, with `trestle` and the Claude line's folder inside, adapter and skill plugin included (F7), and an **Arch package** (§2).
- **Qt WebEngine in the AppImage,** as `Linux/AGENTS.md` describes. The x86_64 AppImage is built on Ubuntu 22.04 and the arm64 one on Ubuntu 24.04, both with Qt's own binaries, so arm64 drops Locus Git Gui's Qt built from source (§17).
- **Where WebEngine's sandbox can't start,** such as Ubuntu 23.10 and later without an AppArmor profile, the app says why and how to fix it, and never turns the sandbox off.
- **Installing the runner** as a `systemd --user` service from the app, the Linux counterpart of E1. G1's Turn On runs `trestle runner install` with the `trestle` beside the app's binary, or else on the PATH. The service runs whatever path that copy has, and an AppImage's is gone once the app quits, so the AppImage has to copy `trestle` and its lines somewhere lasting first, and replace them when it updates.
- **Updates** for the AppImage from an appcast, checked against the update key, as Locus Git Gui's are.
- **The toolbar's notices area,** as E9 builds it on the Mac, with a harness's available update and its Update button.
- **The tarball** of `trestle` and the Claude line's folder, with its adapter and the plugin carrying Trestle's skill (F7), for computers that only run sessions, and `trestle update`, which checks the same feed and key and restarts the runner.
- **The icon** from A1 installed into `hicolor`: `Linux/packaging/trestle.svg` as `scalable/apps`, and each `Linux/packaging/icons/<size>/trestle.png` as `<size>/apps`, with the 256 px PNG at the AppImage's root. The files are named `trestle`, not a reverse-DNS ID (§15).
- **`bin/install`** for test builds, as Locus Git Gui has it.

**Done when:** the AppImage runs on Clu and in the ARM virtual machine on Ivy, installs the runner, and updates itself to a newer build; and the tarball on Clu updates itself with `trestle update`.
