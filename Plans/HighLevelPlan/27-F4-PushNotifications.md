# F4. Push notifications

**Phase F: iPad and iPhone** · Mixed, 1–2 sessions, TestFlight, needs you

References like §12 point to [00-Info.md](00-Info.md).

- **An APNs key** from your Apple Developer account, which you create, given to each runner as a secret, never in the repository (§12, §15).
- **Devices register** their push token with each runner they're paired with, with its environment: production for TestFlight builds and the sandbox for Debug builds.
- **The runner sends** when a session needs you or finishes, straight to Apple's push service, with nothing from the session's content beyond its title.
- **Per-device settings** for which notifications each device gets (§12), kept by the runner so the Linux app (G4) uses them too.
- **Opening a notification** opens the session, or the permission request.
- **Local notifications** in the Mac app while it runs.

**Done when:** your iPhone is notified when a session on Ivy asks for permission while the app is closed, opening the notification takes you to it, and turning that notification off for the iPhone stops it.
