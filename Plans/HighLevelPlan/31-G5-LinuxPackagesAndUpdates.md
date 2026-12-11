# G5. Linux packages and updates

**Phase G: The Linux app** · Engine, 1–2 sessions, needs you

References like §2 point to [00-Info.md](00-Info.md).

Adapted from Locus Git Gui's `Linux/packaging/` and `Scripts/release-linux.sh`.

- **An AppImage** for x86_64 and arm64, with `trestle` and the Claude adapter inside, and an **Arch package** (§2).
- **Installing the runner** as a `systemd --user` service from the app, the Linux counterpart of E1.
- **Updates** for the AppImage from an appcast, checked against the update key, as Locus Git Gui's are.
- **The tarball** of `trestle` and the adapter for computers that only run sessions, and `trestle update`, which checks the same feed and key and restarts the runner.
- **The icon** from A1 installed into `hicolor`: `Linux/packaging/trestle.svg` as `scalable/apps`, and each `Linux/packaging/icons/<size>/trestle.png` as `<size>/apps`, with the 256 px PNG at the AppImage's root. The files are named `trestle`, not a reverse-DNS ID (§15).
- **`bin/install`** for test builds, as Locus Git Gui has it.

**Done when:** the AppImage runs on Clu and in the ARM virtual machine on Ivy, installs the runner, and updates itself to a newer build; and the tarball on Clu updates itself with `trestle update`.
