# B7. The runner on Linux

**Phase B: The runner** · Engine, 1 session

References like §4 point to [00-Info.md](00-Info.md). Done on Clu.

- **The runner on Clu** as a `systemd --user` service with lingering (§4), with the Claude line working with Clu's `claude` and its login.
- **Everything in B1 to B6 checked on Clu,** fixing anything that only worked on the Mac.
- **A static `trestle` binary** for x86_64 and arm64, with no cgo (§3), built in the Ubuntu 22.04 container as Locus Git Gui builds, alongside the adapter's Linux builds. G5 packages and updates them.

**Done when:** Clu's runner runs at boot, and the CLI on Clu does everything B4 to B6 list against it.
