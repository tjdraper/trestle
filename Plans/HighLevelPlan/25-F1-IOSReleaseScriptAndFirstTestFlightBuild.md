# F1. iOS release script and first TestFlight build

**Phase F: iPad and iPhone** · Engine, 1 session, needs you

References like §2 point to [00-Info.md](00-Info.md).

Adapted from Locus Calendar's (`Scripts/release.sh` and `Plans/HighLevelPlan/05-A5-ReleaseScriptAndFirstTestFlightBuild.md`) and Hive's H1.

- **The app record** in App Store Connect, which you create, and an internal TestFlight group with your devices (§2).
- **`Scripts/release.sh`** gains an iOS option: an archive with the next build number and its build date stamped into `Info.plist` for F5, uploaded to App Store Connect, with export compliance answered.
- **`NSLocalNetworkUsageDescription`** in `Info.plist`, for runners on the LAN.
- **`TestFlightChecks.md`,** started from Hive's.

**Done when:** a TestFlight build installs on your iPhone and iPad, opens, and pairs with Ivy's runner over Tailscale.

## Decisions

- **TestFlight uploads are their own command,** `Scripts/release.sh --testflight`, apart from a Mac release, as in Hive. TestFlight is also how work in progress reaches a real device in F2 and F3, so it builds the working tree, uncommitted changes included. After a Mac release, it's run from the release commit.
- **The version is the project's,** the last Mac release's, so the iPhone and iPad app never claims a version the Mac app and the runner don't have.
- **Build numbers are a count,** one more than the highest in App Store Connect, whatever the version. A build about to expire is replaced by uploading the same version again, which the Mac's version-as-build scheme can't do. The Mac keeps its version as its build.
- **One bundle ID for the Mac and iOS,** `<prefix>.Trestle`, since the app is one multiplatform target. The App Store Connect record has only iOS ticked; the Mac app stays Developer ID.
- **The build date** is `TrestleBuildDate` in an iOS-only `Info.plist` (`Apple/Configuration/Trestle-iOS-Info.plist`), an ISO 8601 UTC time, set only by `--testflight` and empty in every other build (F5).
- **Internal TestFlight only,** since the iPhone and iPad app is never sent to App Review (§2).
- **`ITSAppUsesNonExemptEncryption` is `NO`.** Trestle only uses the encryption in iOS: the system's TLS and CryptoKit. TrestleKit links no crypto library.
- **The privacy manifest** declares no tracking and no collected data, UserDefaults (`CA92.1`) for the app's settings, and file timestamps (`C617.1`) for clearing old downloads in the app's own container.
- **`NSLocalNetworkUsageDescription` on iOS** leaves out the Mac's "runs sessions that reach it", since no runner runs on an iPhone or iPad.
- **Pairing on iOS until F2:** the runners window and first run are Mac-only, so with no runners the dashboard shows No Runners with Add a Runner…, which opens the Mac's pairing sheet. F2 and F3 give runners and pairing their real place on iPad and iPhone. The dashboard's minimum size and the sheet's fixed width are Mac-only, since both are wider than an iPhone.
