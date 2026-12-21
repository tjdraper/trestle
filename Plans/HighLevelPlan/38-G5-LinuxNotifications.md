# G5. Linux notifications

**Phase G: The Linux app** · Mixed, 1 session

References like §12 point to [00-Info.md](00-Info.md). Done on Clu.

- **Desktop notifications** through the freedesktop notification service while the app runs, which Omarchy's shell shows (§12).
- **Per-device settings** from F4, kept by the runner.
- **Clicking a notification** opens the session, or the permission request.
- **A form outside any session,** such as an MCP server's login, which the runner sends to every connection and no tab shows (E4, G3).
- **The APNs key and build expiry warnings** in each runner's settings, as the Mac app has them, which G1 left out.

## Settled

- **The freedesktop service, over D-Bus,** in `Notifications/DesktopNotifications`, with Qt's own D-Bus and no new dependency. Each notification has an `Open` action as its default, which the desktop runs on a click, and the service's `ActivationToken` comes with it, so the window comes forward on Wayland. A session's newest notification replaces the one before it, and one that no longer holds, such as a request answered on another device or a turn read, is taken away, as on the Mac.
- **What shows:** the session's title, and "Needs you", "Finished", or the problem, with the runner's name. A service that takes markup in a notification's body gets it escaped, since a title can hold anything an agent wrote.
- **When:** `Notifications/SessionAlerts` follows the Mac's `SessionAlerts`: a change of a session's status, while its tab isn't the selected one of the window in front, and only for what this device chose on that runner. Nothing that changed while a runner was away arrives at once when it connects again. The Linux app has no Dock, so there's no badge.
- **The choices** are in a Notifications page of Settings, as on the Mac, one section per runner. On the local socket they're those of every app on the runner's computer, which share one set (spec §12).
- **A form outside any session** shows on its runner's page in Settings, above its agents, as a line's login does, and notifies as a session needing you does. Choosing the notification opens that page. The runner sends one only to the connections open as it's asked, so the app keeps it across a reconnect, and drops it once answered, or when the runner says it's gone. The Mac, iPad, and iPhone apps get them in F9.
- **The APNs key** is on each runner's page, as on the Mac, with the TestFlight warnings' setting. The Mac reads the team ID from its own build, which the Linux app doesn't have, so the Linux app asks for it beside the key ID.

## Checked on Clu

With the Debug build, against sessions in a scratch folder on Ivy (`~/Scratch/trestle-g5`) that asked to run `touch`: each request showed a notification from Omarchy's shell, which serves `org.freedesktop.Notifications` on Clu now in place of mako, with the session's title and "Needs you · Ivy". Clicking one opened the session in a tab, in front, with its permission bar. With "When a session needs you" turned off for Ivy in Settings › Notifications, a new request showed none, and turning it on again kept it on. Ivy's page showed the runner's push key and the TestFlight warnings' setting. A form outside any session wasn't tried by hand, since none of Ivy's MCP servers asks one; `RunnerLinkTests` and `NotificationsTests` cover it against the fake runner.

**Done when:** the Linux app on Clu is notified when a session on Ivy asks for permission, clicking it takes you there, and turning that notification off for Clu stops it.
