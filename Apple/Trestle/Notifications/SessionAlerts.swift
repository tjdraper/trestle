#if os(macOS)
import AppKit
import os
import SwiftUI
import TrestleKit
import UserNotifications

/// The Dock badge, counting the sessions in the dashboard's Needs You, and a notification when a
/// session needs a person or finishes a turn while its window isn't the one a person is looking at
/// (§12 of the plan), unless this device turned that kind off. Choosing a notification opens the
/// session.
@MainActor
final class SessionAlerts: NSObject {
    private var tabs: SessionTabs?
    private var openWindow: OpenWindowAction?
    /// Each connected runner's sessions as last seen, to notify on a change. A runner that
    /// reconnects starts over, so whatever changed while it was away doesn't arrive all at once.
    private var known: [String: [String: SessionSnapshot]] = [:]
    private var watching: Task<Void, Never>?
    private static let logger = Logger(subsystem: AppLog.subsystem, category: "Alerts")

    /// Starts watching every runner's sessions, once, and keeps the latest window's way of opening
    /// a session for a notification a person chooses.
    func start(runners: RunnersStore, tabs: SessionTabs, openWindow: OpenWindowAction) {
        self.tabs = tabs
        self.openWindow = openWindow
        guard watching == nil else { return }
        let center = UNUserNotificationCenter.current()
        center.delegate = self
        Task {
            _ = try? await center.requestAuthorization(options: [.alert, .sound, .badge])
        }
        let snapshots = Observations { RunnerSnapshot.all(in: runners) }
        watching = Task { [weak self] in
            for await snapshot in snapshots { self?.apply(snapshot) }
        }
    }

    private func apply(_ runners: [RunnerSnapshot]) {
        let waiting = runners.reduce(0) { count, runner in count + runner.sessions.values.count(where: \.needsYou) }
        let badge = waiting > 0 ? waiting.formatted() : nil
        if NSApp.dockTile.badgeLabel != badge {
            NSApp.dockTile.badgeLabel = badge
            Self.logger.info("Sessions waiting on a person, for the Dock badge: \(waiting, privacy: .public)")
        }

        var cleared: [String] = []
        for runner in runners where runner.isConnected {
            guard let before = known[runner.id] else { continue }
            for session in runner.sessions.values {
                guard let old = before[session.sessionId], old.status != session.status else { continue }
                if !session.needsYou { cleared.append(session.notificationID) }
                guard !session.isRead, let news = Self.news(from: old.status, to: session.status, wanting: runner.choices) else { continue }
                notify(news, about: session, on: runner)
            }
        }
        known = Dictionary(uniqueKeysWithValues: runners.filter(\.isConnected).map { ($0.id, $0.sessions) })
        if !cleared.isEmpty { UNUserNotificationCenter.current().removeDeliveredNotifications(withIdentifiers: cleared) }
    }

    /// What a change of status is worth a notification for: a request or a form, or a turn that
    /// ended. A turn that ended while someone read it, on any device, isn't unread, so it isn't news.
    private static func news(from old: SessionStatus, to new: SessionStatus, wanting choices: NotificationChoices) -> String? {
        switch (old, new) {
        case (_, .needsYou): choices.needsYou ? "Needs you" : nil
        case (.working, .unread), (.needsYou, .unread): choices.finished ? "Finished" : nil
        case (.working, .problem(let problem)), (.needsYou, .problem(let problem)): choices.finished ? problem : nil
        default: nil
        }
    }

    private func notify(_ news: String, about session: SessionSnapshot, on runner: RunnerSnapshot) {
        let content = UNMutableNotificationContent()
        content.title = session.title
        content.subtitle = runner.name
        content.body = news
        content.sound = .default
        content.userInfo = ["runnerID": runner.id, "sessionId": session.sessionId]
        let request = UNNotificationRequest(identifier: session.notificationID, content: content, trigger: nil)
        UNUserNotificationCenter.current().add(request)
        Self.logger.info("Notified about a session: \(news == "Needs you" ? "needs you" : "turn ended", privacy: .public)")
    }

    private func open(runnerID: String, sessionId: String) {
        guard let tabs, let openWindow else { return }
        NSApp.activate()
        tabs.open(SessionReference(runnerID: runnerID, sessionId: sessionId), with: openWindow)
    }
}

extension SessionAlerts: UNUserNotificationCenterDelegate {
    /// Shown while the app is active too, since only a session nobody is looking at notifies.
    nonisolated func userNotificationCenter(
        _: UNUserNotificationCenter, willPresent _: UNNotification
    ) async -> UNNotificationPresentationOptions {
        [.banner, .list, .sound]
    }

    nonisolated func userNotificationCenter(_: UNUserNotificationCenter, didReceive response: UNNotificationResponse) async {
        let info = response.notification.request.content.userInfo
        guard let runnerID = info["runnerID"] as? String, let sessionId = info["sessionId"] as? String else { return }
        await open(runnerID: runnerID, sessionId: sessionId)
    }
}

/// What alerts need of one runner's sessions, read together so a change shows as one.
private struct RunnerSnapshot: Equatable {
    let id: String
    let name: String
    let isConnected: Bool
    let choices: NotificationChoices
    let sessions: [String: SessionSnapshot]

    static func all(in runners: RunnersStore) -> [Self] {
        runners.links.map { link in
            let sessions = link.sessions.byID.values.map { summary in
                SessionSnapshot(
                    runnerID: link.id, sessionId: summary.sessionId, title: SessionItem(link: link, summary: summary).title,
                    status: SessionStatus(summary), isArchived: summary.archived == true, isRead: link.isRead(summary.sessionId)
                )
            }
            return Self(
                id: link.id, name: link.name, isConnected: link.status == .connected, choices: link.notifications.choices,
                sessions: Dictionary(sessions.map { ($0.sessionId, $0) }, uniquingKeysWith: { first, _ in first })
            )
        }
    }
}

private struct SessionSnapshot: Equatable {
    let runnerID: String
    let sessionId: String
    let title: String
    let status: SessionStatus
    let isArchived: Bool
    /// Its window here is the one a person is looking at.
    let isRead: Bool

    /// As the dashboard's Needs You counts it.
    var needsYou: Bool { !isArchived && status.needsYou }
    var notificationID: String { SessionItem.id(runnerID: runnerID, sessionId: sessionId) }
}

/// Starts the app's alerts from the first window to appear, with its way of opening a window.
struct StartsSessionAlerts: ViewModifier {
    let alerts: SessionAlerts
    @Environment(RunnersStore.self) private var runners
    @Environment(SessionTabs.self) private var tabs
    @Environment(\.openWindow) private var openWindow

    func body(content: Content) -> some View {
        content.task { alerts.start(runners: runners, tabs: tabs, openWindow: openWindow) }
    }
}
#endif
