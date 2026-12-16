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

## Copies you build yourself

The update feed and Sparkle's public key come from `UPDATES_SITE` and `UPDATES_PUBLIC_KEY` in `Apple/Configuration/Signing.local.xcconfig`. Left empty, the app never updates itself, so a copy built and signed by someone else is never replaced by one of the published builds. Debug builds never update.

## One-time setup

### Developer ID certificate

Xcode → Settings → Accounts → your Apple ID → Manage Certificates → **+** → **Developer ID Application**. Only the account holder can create it. `security find-identity -v -p codesigning` lists it once it's in the keychain.

### Notarization credentials

Notarizing uses the team's App Store Connect API key, the same one the other apps' scripts use, read from the login Keychain under the service **App Store Connect API Key**. `security` reads those items without asking, so a release runs over SSH, once the Keychain is unlocked there with `security unlock-keychain`. The key is written to a private temporary folder for the run, since `notarytool` only takes a file, and deleted when the run ends, however it ends.

If the key isn't in the Keychain yet, make one at App Store Connect → Users and Access → Integrations → Team Keys → **+**, with the **Admin** role, download the `.p8` (Apple only lets you download it once), and run:

```
Scripts/release.sh store-key ~/Downloads/AuthKey_<Key ID>.p8 <Issuer ID>
```

then delete the `.p8`. Running it again replaces the key. To keep it under another service name, set `TRESTLE_ASC_KEYCHAIN_SERVICE`.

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
