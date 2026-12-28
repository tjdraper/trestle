# I2. README, writing a line, and public release

**Phase I: Imports and open source** · Mixed, 1 session, needs you

References like §15 point to [00-Info.md](00-Info.md).

- **The README,** in the shape of Hive's: what Trestle is, installing on the Mac and on Linux, pairing, auto-login and the privacy approvals on the Mac (§4), building it yourself, and that iPhone and iPad builds are yours to make.
- **`SECURITY.md`,** adapted from Hive's, with the trust model in §15: what the local socket allows, that a person answers permission requests, and what pairing runners with each other allows.
- **`docs/writing-a-line.md`:** the manifest, ACP, testing a line against the fake agent, and what the apps show for elements they don't know (§5, §15).
- **Signed builds** for the Mac and Linux published on a GitHub release.
- **Needs you:** creating the public GitHub repository and adding it as a remote.

**Done when:** someone with only the README can build and install Trestle and pair a device, and the repository is public.

## Progress

**Written (2026-12-27):** the README, `docs/writing-a-line.md`, and what lines you add can do, in `SECURITY.md`, which already covered the rest.

- **The guide’s example** is a new scratch line, `Scripts/scratch-lines/echo/`: a small ACP agent in Python. It ran against a throwaway runner on Clu: streaming, a permission request, cancelling, an element no app knows, loading a session again after a restart, and refusing a script that switched to a mode with less oversight. Allowing and refusing were checked by driving the agent directly.
- **The README’s steps, as far as they were tried:** a clean copy of the sources built the Debug Mac app on Ivy, the published `PKGBUILD` built its package on Clu, and the published runner tarball unpacked and ran there. Not tried: installing on a computer that never had Trestle, `makepkg --install`, `trestle runner install` from the tarball, a build with a free Apple account, and pairing by following the README alone.
- **The repository** is already public, with signed builds for the Mac and Linux on its releases since 2026.1 and 2026.8.

**The README leaves out automatic login,** though the plan above lists it. TJ decided on 2026-12-27 that how people set up their computers is up to them.

**Left:**

- [x] GitHub’s private vulnerability reporting, which `SECURITY.md` links to, is on (2026-12-27).
- [x] License notices (2026-12-27). `Scripts/write-third-party-notices.py` writes them and `Scripts/build-and-test.sh` checks them. `trestle licenses` prints the command’s, the Claude adapter’s sit beside it in `lines/claude/`, and the Mac app’s About panel shows both with its own. They reach every Linux package too, inside `trestle` and `lines/`.
- [x] The Linux app’s own notices (2026-12-27): the transcript’s packages, QCoro, qtkeychain, ZXing, and the Wayland protocol it reads, in both packages. The AppImage adds Qt’s and Chromium’s, made by `Linux/bin/qt-notices` from what Qt’s own files say is in the copy being bundled. `.qt-source.txt` now also says where Qt WebEngine’s source is, which Qt’s own archive leaves out. The x86_64 packages were built on Clu from a copy of the working tree. On aarch64, only Qt’s notices were tried.
- [x] The Claude adapter includes Anthropic’s Claude Agent SDK, which isn’t open source and is under Anthropic’s own terms. Its notice says so. TJ decided on 2026-12-27 that shipping it is fine.
- [x] A release with the TUI, the imports, and adding the AppImage to the launcher, which the README describes and 2026.9 doesn’t have: 2026.10, on 2026-12-28. It was published with only one of its nine files, so updates failed until the rest were uploaded. The publish step doesn’t check that every file arrived.

**Checked off (2026-12-28)** after the release. Ivy and Clu run 2026.10, and Clu’s runner now comes from the AppImage, so it updates with the app. Nobody has yet installed Trestle on a new computer from the README alone.
