# F5. Build expiry warnings

**Phase F: iPad and iPhone** · Engine, 1 session, TestFlight

References like §12 point to [00-Info.md](00-Info.md).

Adapted from Hive's H4 (`../hive/Plans/HighLevelPlan/29-H4-BuildExpiryWarnings.md`).

- **The app works out its own expiry:** the build date F1 stamps into `Info.plist`, plus 90 days for TestFlight.
- **It reports its build details** to each runner when it signs in: platform, version, build, and when it expires.
- **The runner warns** 14 days and 3 days before, once per build, with a push notification to every device that wants it (F4). A new build resets the warnings. Expired builds are marked in the device list.
- **A setting on each runner** turns these off, so only one runner needs to send them.

**Done when:** a test build reporting an expiry 13 days away gets the 14-day warning once, and a newer build clears it.

## Decisions

- **The build is reported in `auth/signIn` and `auth/token`,** as `app` with its version, build, and expiry, rather than in `hello`, so nothing more is read before a device signs in (`Protocol/spec.md` §4). A build the runner can't read is left out, and the sign-in goes ahead. A sign-in with no build clears the stored one, since it no longer says what the device runs.
- **Warnings are per build, not per device,** since a TestFlight build expires for every device at once. An iPhone and an iPad on one build get one warning each, not one about each other. Each device that wants it gets it, saying either "this build" or naming the devices running it.
- **Which devices get them** is a third notification choice, `buildExpiry`, beside "needs you" and "finished", shown only on iPhone and iPad, since the Mac gets no pushes.
- **Recorded before sending,** with the build and the warning as the key, so a restart or a check running alongside can't send one twice. A warning waits, unrecorded, while the runner has no push key or no device wants it. Once no device signs in with a build, its warnings are forgotten.
- **Checked each hour,** and whenever a device reports its build or the setting is turned on, rather than once a day. A build first reported with under 3 days left gets only the last warning, and an expired one gets none.
- **A newer build clears the old warning** on the device: the push carries the build when it's about the device's own, and the app takes away delivered warnings for a build other than the one it runs. A build's 3-day warning replaces its 14-day one.
- **The setting is under a runner's iPhone and iPad Notifications,** beside its push key, and shows only for a runner new enough to have it.
- **The device list** shows each device's build and when it expires, in orange within 14 days and red once expired. `trestle devices` shows the same.
