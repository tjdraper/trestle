# Releasing

## The Mac app

```
Scripts/release.sh 2026.1
```

The script sets the version, archives, exports a Developer ID build of `Trestle.app` with the runner and the Claude adapter inside, notarizes and staples it, zips it, checks the zip the way a downloader's Mac does, and adds the release to `docs/appcast.xml`. It publishes nothing: it prints the `git` and `gh release create` commands, in the order that puts the download live before the appcast points at it.

The version is `YYYY.N`, or `YYYY.N.P` for a fix. `CFBundleVersion` is the same value, and so is the runner's build, which the app compares with its own to tell when this Mac's runner was left behind. Sparkle compares `CFBundleVersion` too, so a version that has shipped can never be rebuilt under the same name: ship a new version. The script refuses a version that's already tagged, and refuses to run unless the branch is clean, has an upstream, and is in step with it, since the tag has to land on the commit the build came from.

Release notes are required, in `docs/release-notes/<version>.md`. If they're missing, the script checks everything else first, then creates the empty file and stops. They're embedded in the appcast, where Sparkle shows them as Markdown, and become the GitHub release's description. They don't need committing first; they go in with the release commit.

If a release stops partway, undo the version and the appcast entry with `git checkout -- Apple/Trestle.xcodeproj/project.pbxproj docs`.

### How an update reaches the runner

Sparkle replaces `Trestle.app` and relaunches it. The runner launchd runs is still the old copy's, so the relaunched app asks it to restart with `runner/restart` (`Protocol/spec.md` §6), without asking you, since you chose to update. The runner lets the turns under way finish, for up to 10 minutes, starts no new ones meanwhile, then exits, and launchd starts the new build from the same path.

A copy replaced by hand, such as by dragging a download into Applications, leaves the old runner running too. The app notices when it connects, since the runner's build is older than its own, or the runner was registered from another copy of the app, and asks before restarting it or registering it again from this copy.

### Trying an update before releasing it

```
Scripts/release.sh --rehearsal 2026.0.2
Scripts/release.sh --rehearsal 2026.0.3
```

A rehearsal builds everything a release does, but on this Mac only: no git checks, no change to the project or `docs/`, no notarization, and an appcast in `build/rehearsal/`. It prints how to install the build, how to point the installed app at the rehearsal feed with `defaults write <bundle ID> SUFeedURL`, which Sparkle prefers over the feed built into the app, and how to serve `build/rehearsal/` on this Mac's loopback address. The server holds its terminal, so set the feed first. Sparkle refuses `file://` URLs and allows plain HTTP to the loopback address; every update is still checked against the Sparkle signing key. Install the first, point the app at the rehearsal feed, then let it update to the second. Afterward, `defaults delete <bundle ID> SUFeedURL` puts it back on the published feed.

A build from this Mac carries no quarantine flag, so Gatekeeper never checks it, and skipping notarization makes no difference to the rehearsal.

Installing a build replaces the runner sessions run under. A session started by this Mac's runner (`TRESTLE_LINE` is set) ends its own turn by doing so, so it builds the rehearsal and leaves installing to you.

## Linux

```
Scripts/release-linux.sh 2026.1
```

Run on Clu after the Mac release of the same version is pushed, since Linux shares its tag and its GitHub release: one version names the same code everywhere, and the apps compare a runner's version with their own. It builds from the tag, not the working tree: the AppImages, in Ubuntu 22.04 on Clu and Ubuntu 24.04 on Ivy; the Arch package's tarballs, in a container pinned to a day of the Arch Linux Archive on Clu and in Arch Linux ARM on Ivy; and the runner's tarballs, holding `trestle` and its lines, for computers that only run sessions. It signs the AppImages and the runner's tarballs with the update key, adds them to `docs/linux-appcast.xml` and `docs/linux-runner-appcast.xml`, and writes the version and checksums into `Linux/packaging/arch/PKGBUILD`. It publishes nothing: it prints the `gh release upload` and `git` commands, in the order that puts the downloads live before the feeds and the PKGBUILD point at them.

`Scripts/release-linux.sh --rebuild 2026.1` rebuilds only the Arch tarballs with a new `pkgrel`, for when Arch moves to a new Qt minor. Move `ARCHIVE_DATE` in `Linux/packaging/arch/Dockerfile` to a day that has it, and commit that first.

### How an update reaches Linux

- **The AppImage** checks its feed at launch and once a day. An update waits until you install it, from Help > Check for Updates…, which replaces the AppImage beside itself and restarts it. Its runner runs from a copy in `~/.local/share/trestle/runner`, since an AppImage's files are gone once it quits, so the restarted app copies the new runner there and asks it to restart once the turns under way finish.
- **The runner's tarball** updates with `trestle update`, which replaces `trestle` and its lines where they are and restarts the runner the same way.
- **The Arch package** updates with pacman. Neither it nor a copy built from source updates itself.

To try an AppImage update before publishing it, serve the staged feed and downloads on this computer's loopback address and start the AppImage with `TRESTLE_UPDATES_FEED_URL=http://127.0.0.1:<port>/linux-appcast.xml`. The download is still checked against the update key.

### One-time setup

Copy `Linux/packaging/Updates.template.env` to `Linux/packaging/Updates.local.env`, with the same `UPDATES_SITE` and `UPDATES_PUBLIC_KEY` as the Mac's. Linux uses the Mac's Sparkle key: export it on the Mac with `Scripts/sparkle-tools.sh generate_keys -x <file>`, store it on Clu, and delete the file:

```
secret-tool store --label='Trestle update key' application trestle key update < <file>
```

The script checks that the stored key's public half is `UPDATES_PUBLIC_KEY`. It also needs Docker, npm, makepkg, and `secret-tool` on Clu, and SSH to Ivy, whose OrbStack it starts and stops again if it wasn't running.

## iPhone and iPad

```
Scripts/release.sh --testflight
```

Archives Trestle for iPhone and iPad from the working tree and uploads it to TestFlight for internal testers. It's separate from a Mac release, since TestFlight is also how work in progress reaches a real device, and uncommitted changes go into the build. After a Mac release, run it from the release commit, so your devices have the released version.

- **The version** is the project's, which is the last Mac release's, so the iPhone and iPad app never claims a version the Mac app and the runner don't have.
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

### Sparkle signing key

Sparkle signs each update with the EdDSA key in your login keychain, the one `Scripts/sparkle-tools.sh generate_keys -p` prints the public half of. Put that public half in `UPDATES_PUBLIC_KEY`. The release script checks that the app carries it. `sparkle-tools.sh` downloads Sparkle's command line tools into `build/tools/` the first time, checked against a pinned checksum.

**Back the private key up somewhere safe.** Losing it means no installed copy can ever update again, short of everyone downloading the next release by hand.

```
Scripts/sparkle-tools.sh generate_keys -x sparkle-private-key.txt
```

Keep that file out of the repository.

### GitHub Pages

Repository Settings → Pages → deploy from branch `main`, folder `/docs`. That serves the appcast at `https://<owner>.github.io/trestle/appcast.xml`, the feed built into every release through `UPDATES_SITE`. Confirm it loads after the first release is pushed.

If the feed ever moves to a custom domain, add it to the same Pages site rather than changing `UPDATES_SITE`. GitHub redirects the old address, so installed copies keep updating.
