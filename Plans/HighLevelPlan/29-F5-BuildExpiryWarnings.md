# F5. Build expiry warnings

**Phase F: iPad and iPhone** · Engine, 1 session, TestFlight

References like §12 point to [00-Info.md](00-Info.md).

Adapted from Hive's H4 (`../hive/Plans/HighLevelPlan/29-H4-BuildExpiryWarnings.md`).

- **The app works out its own expiry:** the build date F1 stamps into `Info.plist`, plus 90 days for TestFlight.
- **It reports its build details** to each runner when it signs in: platform, version, build, and when it expires.
- **The runner warns** 14 days and 3 days before, once per build, with a push notification to every device that wants it (F4). A new build resets the warnings. Expired builds are marked in the device list.
- **A setting on each runner** turns these off, so only one runner needs to send them.

**Done when:** a test build reporting an expiry 13 days away gets the 14-day warning once, and a newer build clears it.
