# F1. iOS release script and first TestFlight build

**Phase F: iPad and iPhone** · Engine, 1 session, needs you

References like §2 point to [00-Info.md](00-Info.md).

Adapted from Locus Calendar's (`Scripts/release.sh` and `Plans/HighLevelPlan/05-A5-ReleaseScriptAndFirstTestFlightBuild.md`) and Hive's H1.

- **The app record** in App Store Connect, which you create, and an internal TestFlight group with your devices (§2).
- **`Scripts/release.sh`** gains an iOS option: an archive with the next build number and its build date stamped into `Info.plist` for F5, uploaded to App Store Connect, with export compliance answered.
- **`NSLocalNetworkUsageDescription`** in `Info.plist`, for runners on the LAN.
- **`TestFlightChecks.md`,** started from Hive's.

**Done when:** a TestFlight build installs on your iPhone and iPad, opens, and pairs with Ivy's runner over Tailscale.
