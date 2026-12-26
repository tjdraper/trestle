#if os(macOS)
import AppKit
import os
import SwiftUI
import TrestleKit
import UserNotifications

/// The Dock badge, counting the sessions in the dashboard's Needs You and the forms outside any
/// session, and a notification when a session needs a person or finishes a turn while its window
/// isn't the one a person is looking at, or a line asks a form outside any session (§12 of the
/// plan), unless this device turned that kind off or the terminal app shows it instead. Choosing a notification opens the session, or
/// the runner's page in Settings for a form.
@MainActor
final class SessionAlerts: NSObject {
    private var runners: RunnersStore?
    private var tabs: SessionTabs?
    private var openWindow: OpenWindowAction?
    /// Each connected runner's sessions as last seen, to notify on a change. A runner that
    /// reconnects starts over, so whatever changed while it was away doesn't arrive all at once.
    private var known: [String: [String: SessionSnapshot]] = [:]
    /// Each connected runner's forms outside any session as last seen, in the same way.
    private var knownForms: [String: Set<String>] = [:]
    private var watching: Task<Void, Never>?
    private static let logger = Logger(subsystem: AppLog.subsystem, category: "Alerts")

    /// Starts watching every runner's sessions, once, and keeps the latest window's way of opening
    /// a session for a notification a person chooses.
    func start(runners: RunnersStore, tabs: SessionTabs, openWindow: OpenWindowAction) {
        self.runners = runners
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
        let waiting = runners.reduce(0) { count, runner in
            count + runner.sessions.values.count(where: \.needsYou) + runner.forms.count
        }
        let badge = waiting > 0 ? waiting.formatted() : nil
        if NSApp.dockTile.badgeLabel != badge {
            NSApp.dockTile.badgeLabel = badge
            Self.logger.info("Sessions and forms waiting on a person, for the Dock badge: \(waiting, privacy: .public)")
        }

        var cleared: [String] = []
        for runner in runners where runner.isConnected {
            for session in runner.sessions.values {
                guard let old = known[runner.id]?[session.sessionId], old.status != session.status else { continue }
                if !session.needsYou { cleared.append(session.notificationID) }
                guard !session.isRead, let news = Self.news(from: old.status, to: session.status, wanting: runner.choices) else { continue }
                notify(news, about: session, on: runner)
            }
            let forms = Set(runner.forms.map(\.formId))
            guard let formsBefore = knownForms[runner.id] else {
                withdrawForms(of: runner.id, except: forms)
                continue
            }
            cleared += formsBefore.subtracting(forms).map { Self.formNotificationID(runnerID: runner.id, formId: $0) }
            for form in runner.forms where !formsBefore.contains(form.formId) && runner.choices.needsYou {
                notify(form, on: runner)
            }
        }
        known = Dictionary(uniqueKeysWithValues: runners.filter(\.isConnected).map { ($0.id, $0.sessions) })
        knownForms = Dictionary(uniqueKeysWithValues: runners.filter(\.isConnected).map { ($0.id, Set($0.forms.map(\.formId))) })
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

    private func shouldShow(needsYou: Bool, sessionId: String?, on runner: RunnerSnapshot) async -> Bool {
        guard let link = runners?.links.first(where: { $0.id == runner.id }) else { return false }
        return await link.shouldShowAlert(needsYou: needsYou, sessionId: sessionId)
    }

    private func notify(_ news: String, about session: SessionSnapshot, on runner: RunnerSnapshot) {
        Task {
            guard await shouldShow(needsYou: session.status == .needsYou, sessionId: session.sessionId, on: runner),
                  // Someone can have dealt with it while the runner answered.
                  known[runner.id]?[session.sessionId]?.status == session.status
            else { return }
            show(news, about: session, on: runner)
        }
    }

    private func show(_ news: String, about session: SessionSnapshot, on runner: RunnerSnapshot) {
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

    private func notify(_ form: FormSnapshot, on runner: RunnerSnapshot) {
        Task {
            guard await shouldShow(needsYou: true, sessionId: nil, on: runner), knownForms[runner.id]?.contains(form.formId) == true
            else { return }
            show(form, on: runner)
        }
    }

    private func show(_ form: FormSnapshot, on runner: RunnerSnapshot) {
        let content = UNMutableNotificationContent()
        content.title = form.lineName
        content.subtitle = runner.name
        content.body = "Needs you"
        content.sound = .default
        content.userInfo = ["runnerID": runner.id, "formId": form.formId]
        let identifier = Self.formNotificationID(runnerID: runner.id, formId: form.formId)
        UNUserNotificationCenter.current().add(UNNotificationRequest(identifier: identifier, content: content, trigger: nil))
        Self.logger.info("Notified about a form outside any session")
    }

    private static func formNotificationID(runnerID: String, formId: String) -> String { "form|\(runnerID)|\(formId)" }

    /// A runner that connects again sends only the forms still waiting, so those answered while it
    /// was away are taken away here.
    private func withdrawForms(of runnerID: String, except waiting: Set<String>) {
        Task {
            let center = UNUserNotificationCenter.current()
            let stale = await center.deliveredNotifications().filter { delivered in
                let info = delivered.request.content.userInfo
                guard info["runnerID"] as? String == runnerID, let formId = info["formId"] as? String else { return false }
                return !waiting.contains(formId)
            }
            center.removeDeliveredNotifications(withIdentifiers: stale.map(\.request.identifier))
        }
    }

    private func open(runnerID: String, sessionId: String) {
        guard let tabs, let openWindow else { return }
        NSApp.activate()
        tabs.open(SessionReference(runnerID: runnerID, sessionId: sessionId), with: openWindow)
    }

    private func openSettings(runnerID: String) {
        guard let runners, let openWindow else { return }
        NSApp.activate()
        runners.settingsRunnerID = runnerID
        openWindow(id: RunnersWindow.id)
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
        guard let runnerID = info["runnerID"] as? String else { return }
        if let sessionId = info["sessionId"] as? String {
            await open(runnerID: runnerID, sessionId: sessionId)
        } else if info["formId"] is String {
            await openSettings(runnerID: runnerID)
        }
    }
}

/// What alerts need of one runner's sessions, read together so a change shows as one.
private struct RunnerSnapshot: Equatable {
    let id: String
    let name: String
    let isConnected: Bool
    let choices: NotificationChoices
    let sessions: [String: SessionSnapshot]
    let forms: [FormSnapshot]

    static func all(in runners: RunnersStore) -> [Self] {
        runners.links.map { link in
            let sessions = link.sessions.byID.values.map { summary in
                SessionSnapshot(
                    runnerID: link.id, sessionId: summary.sessionId, title: SessionItem(link: link, summary: summary).title,
                    status: SessionStatus(summary), isArchived: summary.archived == true, isRead: link.isRead(summary.sessionId)
                )
            }
            let forms = link.lineForms.forms.map { form in
                FormSnapshot(formId: form.formId, lineName: link.lines.first { $0.lineId == form.lineId }?.name ?? "An agent")
            }
            return Self(
                id: link.id, name: link.name, isConnected: link.status == .connected, choices: link.notifications.choices,
                sessions: Dictionary(sessions.map { ($0.sessionId, $0) }, uniquingKeysWith: { first, _ in first }), forms: forms
            )
        }
    }
}

private struct FormSnapshot: Equatable {
    let formId: String
    let lineName: String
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
