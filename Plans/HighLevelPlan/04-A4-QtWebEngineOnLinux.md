# A4. Qt WebEngine on Linux

**Phase A: Foundations** · Engine, 1 session

References like §10 point to [00-Info.md](00-Info.md).

A check, before anything depends on it, that the Linux app can use a web view for the transcript (§10). Locus Git Gui never shipped Qt WebEngine.

- **Find Qt WebEngine** for the Qt version the AppImage bundles, on x86_64 and arm64: Qt's own builds, the Ubuntu 22.04 container's packages, or building it.
- **A throwaway AppImage** with a `WebEngineView` loading a local page under the content security policy in §10, built for both architectures.
- **Run it** on Clu and in the ARM virtual machine on Ivy, taking the screen leases. Check that it runs with Chromium's sandbox on, and how much it adds to the AppImage's size.
- **If it can't work,** bring the options to you before D1, since the transcript's design depends on it.
- **Record the answer** in §17 and in `Linux/AGENTS.md`, and delete the throwaway.

**Done when:** a web view shows a local page in an AppImage on Clu and in the ARM virtual machine with its sandbox on, or you've chosen another way, and §17 says which.
