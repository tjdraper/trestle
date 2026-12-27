# Releasing

```
Scripts/release.sh 2026.9
```

On Ivy, this releases every platform from one commit, under one tag, with one set of notes. It publishes nothing: it prints the commands at the end.

1. **It checks first:** `main` is clean and in step with GitHub, the version isn't tagged, Clu answers over SSH, both computers have a passing test record for this code (below), the signing and notary keys are there, and the notes are written.
2. **It builds from a copy of the commit,** so nothing another session changes meanwhile gets in: the Mac app and the aarch64 Linux builds on Ivy, and the x86_64 Linux builds on Clu, at the same time. The containers on Clu are given the sources and hand back what they made, so its checkout is never touched. If any platform fails, the release stops, and nothing in the repository has changed.
3. **It writes the release commit's changes:** the version in the project, the three feeds in `docs/`, and `Linux/packaging/arch/`'s `PKGBUILD` and `.SRCINFO`. Every signature is made on Ivy.
4. **It prints the commands to publish.** The files wait in a draft GitHub release while `main` and the tag are pushed together, so if something else reached `main` during the build, the push is refused whole.

The version is `YYYY.N`, or `YYYY.N.P` for a fix. `CFBundleVersion` is the same value, and so is the runner's build, which the app compares with its own to tell when a runner was left behind. Sparkle compares `CFBundleVersion` too, so a version that has shipped can never be rebuilt under the same name: ship a new version.

The logs are in `build/release/<version>/`: `mac.log` and `linux.log`, and one for each Linux build in `linux/`.

## Release notes

`docs/release-notes/<version>.md` is the GitHub release's description, and is shown by Sparkle on the Mac, by the Linux app's update sheet, and as TestFlight's What to Test, which takes at most 4,000 characters. An item for only some platforms says which, as in "On the Mac and iPad". If the notes are missing, the script checks everything else first, then creates the empty file and stops. They don't need committing first; they go in with the release commit.

## Tested code

Release builds run no tests. Instead, `Scripts/build-and-test.sh` keeps a record in `.git/trestle-tested` of the code that passed, by a hash of the files each part of it tests: the runner, the transcript, and the computer's own app. A part whose files already passed is skipped; `--again` runs it anyway.

- **The pre-commit hook** refuses a commit that changes a part this computer can test and hasn't. It never runs the tests itself. Turn it on once in each clone:

  ```
  git config core.hooksPath Scripts/hooks
  ```

- **The release** reads the records on both computers, and refuses unless every part has one for the commit it builds. For a commit made on Ivy, pull it on Clu and run `Scripts/build-and-test.sh` there. `TRESTLE_LINUX_CHECKOUT` says where Clu's checkout is, when it isn't `~/git/trestle`.

The version numbers a release writes into the project are left out of the hash, so the release commit needs no new test run. A new version of Xcode, Go, or Qt doesn't change the hash either, so run `--again` after one.

## License notices

The licenses of what Trestle includes ask to go with every copy. `Scripts/write-third-party-notices.py` writes them, after a dependency or the Claude adapter's version changes, and `Scripts/build-and-test.sh` fails when they're out of date.

- **The `trestle` command's** are built into it, and `trestle licenses` prints them.
- **The Claude adapter's** go beside it, in `lines/claude/ThirdPartyNotices.txt`.
- **The Mac app** shows both in its About panel, with its own.
- **The Linux app's** are in `Linux/packaging/ThirdPartyNotices.txt`. The Arch package installs them in `/usr/share/licenses/trestle/LICENSE`, after Trestle's own. The AppImage has them in `usr/share/trestle/`, with `QtNotices.txt`, which `Linux/bin/qt-notices` makes from what Qt says is in the copy being bundled, and `BundledLibraries.txt`, for the system libraries.

## The Mac app

### How an update reaches the runner

Sparkle replaces `Trestle.app` and relaunches it. The runner launchd runs is still the old copy's, so the relaunched app asks it to restart with `runner/restart` (`Protocol/spec.md` §6), without asking you, since you chose to update. The runner lets the turns under way finish, for up to 10 minutes, starts no new ones meanwhile, then exits, and launchd starts the new build from the same path.

A copy replaced by hand, such as by dragging a download into Applications, leaves the old runner running too. The app notices when it connects, since the runner's build is older than its own, or the runner was registered from another copy of the app, and asks before restarting it or registering it again from this copy.

### Trying an update before releasing it

```
Scripts/release.sh --rehearsal 2026.0.2
Scripts/release.sh --rehearsal 2026.0.3
```

A rehearsal builds everything a release does, for every platform, but from the working tree: no git checks, no change to the project or `docs/`, no notarization, and feeds in `build/rehearsal/`. It says which parts have no test record, and goes on. It prints how to install the build, how to point the installed app at the rehearsal feed with `defaults write <bundle ID> SUFeedURL`, which Sparkle prefers over the feed built into the app, and how to serve `build/rehearsal/` on this Mac's loopback address. The server holds its terminal, so set the feed first. Sparkle refuses `file://` URLs and allows plain HTTP to the loopback address; every update is still checked against the Sparkle signing key. Install the first, point the app at the rehearsal feed, then let it update to the second. Afterward, `defaults delete <bundle ID> SUFeedURL` puts it back on the published feed.

For an AppImage on Clu, it prints how to reach the same server through SSH, and to start the AppImage with `TRESTLE_UPDATES_FEED_URL` naming the feed there. That download is checked against the update key too.

A build from this Mac carries no quarantine flag, so Gatekeeper never checks it, and skipping notarization makes no difference to the rehearsal.

Installing a build replaces the runner sessions run under. A session started by this Mac's runner (`TRESTLE_LINE` is set) ends its own turn by doing so, so it builds the rehearsal and leaves installing to you.

## Linux

A release builds these for x86_64 and aarch64:

- **The AppImages,** in Ubuntu 22.04 on Clu and Ubuntu 24.04 on Ivy. Each is started once, with no display, and has to load a transcript page in the whole sandbox (`Linux/bin/check-appimage`). The x86_64 one is also started on Clu itself, whose libraries are newer than the container’s, and has to read a throwaway keyring (`Linux/bin/check-appimage-keyring`).
- **The Arch package's tarballs,** in a container pinned to a day of the Arch Linux Archive on Clu and in Arch Linux ARM on Ivy.
- **The runner's tarballs,** holding `trestle` and its lines, for computers that only run sessions.

QCoro, qtkeychain, and ZXing are already built in the images the release uses, `trestle-release-arch` and `trestle-release-appimage`, which it makes again when `Linux/cmake/Dependencies.cmake` or the image under them changes. It starts OrbStack on Ivy if it isn't running, and stops it again.

`Scripts/release.sh --rebuild 2026.9` rebuilds only the Arch tarballs of the latest release with a new `pkgrel`, for when Arch moves to a new Qt minor, and prints the commands for a commit of its own. Move `ARCHIVE_DATE` in `Linux/packaging/arch/Dockerfile` to a day that has it, and commit and push that first.

### How an update reaches Linux

- **The AppImage** checks its feed at launch and once a day. An update waits until you install it, from Help > Check for Updates…, which replaces the AppImage beside itself and restarts it. Its runner runs from a copy in `~/.local/share/trestle/runner`, since an AppImage's files are gone once it quits, so the restarted app copies the new runner there and asks it to restart once the turns under way finish.
- **The AppImage in a launcher** keeps working through an update, since the new file takes the old one's place, and the restarted app brings the entry and icons it added up to its own version's.
- **The runner's tarball** updates with `trestle update`, which replaces `trestle` and its lines where they are and restarts the runner the same way.
- **The Arch package** updates with pacman. Neither it nor a copy built from source updates itself.

## iPhone and iPad

```
Scripts/release.sh --testflight 2026.9
Scripts/release.sh --testflight
```

Given a version, archives Trestle for iPhone and iPad from that release's tag and uploads it to TestFlight for internal testers. Once Apple has processed it, the release notes become its What to Test. Run it after each release, and again before that build expires. Without a version, it builds the working tree, uncommitted changes and all, for trying a change on a device.

- **The version** is the project's, which is the last release's, so the iPhone and iPad app never claims a version the Mac app and the runner don't have.
- **The build number** is a count that goes up by one with each upload, whatever the version, read from App Store Connect. A build about to expire is replaced by uploading the same version again, which the Mac's version-as-build scheme can't do.
- **The build date** is stamped into `Info.plist` as `TrestleBuildDate`, an ISO 8601 UTC time, and is empty in every other build. TestFlight builds stop opening 90 days after upload, and the app works out its expiry from it (F5).

The archive is saved where Xcode's Organizer lists it. The script asks before uploading, since an upload can't be undone, and prints the date the build stops opening. Internal-only builds can never be sent to App Review, and the iPhone and iPad app never is: anyone else builds their own.

## Copies you build yourself

The update feed and Sparkle's public key come from `UPDATES_SITE` and `UPDATES_PUBLIC_KEY` in `Apple/Configuration/Signing.local.xcconfig`. Left empty, the app never updates itself, so a copy built and signed by someone else is never replaced by one of the published builds. Debug builds never update.

## One-time setup

### Developer ID certificate

Xcode → Settings → Accounts → your Apple ID → Manage Certificates → **+** → **Developer ID Application**. Only the account holder can create it. `security find-identity -v -p codesigning` lists it once it's in the keychain.

### App Store Connect API key

Notarizing and uploading to TestFlight use the team's App Store Connect API key, the same one the other apps' scripts use, read from the login Keychain under the service **App Store Connect API Key**. `security` reads those items without asking, so a release runs over SSH, once the Keychain is unlocked there with `security unlock-keychain`. The key is written to a private temporary folder for the run, since `notarytool` and `xcodebuild` only take a file, and deleted when the run ends, however it ends.

If the key isn't in the Keychain yet, make one at App Store Connect → Users and Access → Integrations → Team Keys → **+**, with the **Admin** role, download the `.p8` (Apple only lets you download it once), and run:

```
Scripts/release.sh store-key ~/Downloads/AuthKey_<Key ID>.p8 <Issuer ID>
```

then delete the `.p8`. Running it again replaces the key. To keep it under another service name, set `TRESTLE_ASC_KEYCHAIN_SERVICE`.

The key needs the **Admin** role: uploading to TestFlight from the command line creates and updates provisioning profiles.

### App Store Connect app record

For TestFlight. App Store Connect → Apps → **+** → New App, with only iOS ticked, the app's bundle ID (`<prefix>.Trestle`, the same as the Mac app's), and a name of your choosing. App Store names are unique across all apps, so "Trestle" alone may be taken; the name only shows in TestFlight. The script looks the app up by bundle ID and stops if it isn't there.

Then, under TestFlight → Internal Testing, add a group with yourself in it and turn on automatic distribution, so each upload reaches your devices once Apple has processed it. Install the TestFlight app on each iPhone and iPad and sign in with the same Apple Account.

The app only uses the encryption built into iOS, its TLS and CryptoKit, so `ITSAppUsesNonExemptEncryption` is `NO` and TestFlight doesn't ask about export compliance for each build.

### Push notifications key

For notifications on iPhone and iPad, which each runner sends through Apple's push service with a key from your account. No script uses it.

Go to developer.apple.com/account → Certificates, Identifiers & Profiles → Keys → **+**, name it, tick **Apple Push Notifications service (APNs)**, and under **Configure** choose the **Sandbox & Production** environment and the **Team Scoped (All Topics)** restriction. TestFlight builds use production and Debug builds the sandbox. Download the `.p8` (Apple only lets you download it once) and back it up somewhere safe.

Then give it to each runner, in Trestle's Settings: choose the runner, and under iPhone and iPad Notifications choose the file. A paired runner, such as one on Linux, gets it over the same connection. The runner keeps its own copy, in the Keychain on a Mac and a file only your account can read on Linux, so the download can be deleted once every runner has it.

### Clu

The release needs SSH to Clu without a password, as `clu-omarchy` (`TRESTLE_LINUX_HOST` picks another), with Docker there. The images it builds in are made the first time.

### Sparkle signing key

Every update, for the Mac and Linux alike, is signed on Ivy. Sparkle signs each update with the EdDSA key in your login keychain, the one `Scripts/sparkle-tools.sh generate_keys -p` prints the public half of. Put that public half in `UPDATES_PUBLIC_KEY`. The release script checks that the app carries it. `sparkle-tools.sh` downloads Sparkle's command line tools into `build/tools/` the first time, checked against a pinned checksum.

**Back the private key up somewhere safe.** Losing it means no installed copy can ever update again, short of everyone downloading the next release by hand.

```
Scripts/sparkle-tools.sh generate_keys -x sparkle-private-key.txt
```

Keep that file out of the repository.

### GitHub Pages

Repository Settings → Pages → deploy from branch `main`, folder `/docs`. That serves the appcast at `https://<owner>.github.io/trestle/appcast.xml`, the feed built into every release through `UPDATES_SITE`. Confirm it loads after the first release is pushed.

If the feed ever moves to a custom domain, add it to the same Pages site rather than changing `UPDATES_SITE`. GitHub redirects the old address, so installed copies keep updating.
