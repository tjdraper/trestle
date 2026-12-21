#if os(iOS)
import Observation
import os
import SwiftUI
import TrestleKit
import UserNotifications

/// Push notifications on iPhone and iPad (§12 of the plan): it has each runner push to this
/// device, opens the session of one a person taps, or the runner's page in Settings for a form
/// outside any session, and takes away those that are no longer true.
@MainActor
@Observable
final class PushNotifications: NSObject, UIApplicationDelegate {
    /// The notification a person tapped, until a window opens what it's about.
    private(set) var tapped: PushedNotification?
    private var registration: PushRegistration?
    @ObservationIgnored private var runners: RunnersStore?
    @ObservationIgnored private var watching: Task<Void, Never>?
    @ObservationIgnored private var asked = false
    /// The connection each runner was last sent the registration on, and what it was sent.
    @ObservationIgnored private var sent: [String: (connection: ObjectIdentifier, registration: PushRegistration)] = [:]
    private static let logger = Logger(subsystem: AppLog.subsystem, category: "Notifications")

    /// A tap that launches the app is delivered only to a delegate set by the time launching ends.
    func application(
        _: UIApplication, didFinishLaunchingWithOptions _: [UIApplication.LaunchOptionsKey: Any]? = nil
    ) -> Bool {
        UNUserNotificationCenter.current().delegate = self
        return true
    }

    /// Starts following the runners' connections, once.
    func start(runners: RunnersStore) {
        guard watching == nil else { return }
        self.runners = runners
        let snapshots = Observations { [weak self] in
            Snapshot(registration: self?.registration, runners: runners.links.compactMap(RunnerSnapshot.init))
        }
        watching = Task { [weak self] in
            for await snapshot in snapshots { self?.apply(snapshot) }
        }
    }

    private func apply(_ snapshot: Snapshot) {
        guard !snapshot.runners.isEmpty else { return }
        askOnce()
        if let registration = snapshot.registration {
            for runner in snapshot.runners { register(registration, with: runner) }
        }
        removeSettled(snapshot.runners)
    }

    /// Asks only once a runner is connected, when there's something to be notified of. Apple gives
    /// the token whatever the answer, so allowing it later in Settings needs nothing more.
    private func askOnce() {
        guard !asked else { return }
        asked = true
        Task {
            _ = try? await UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .sound])
        }
        UIApplication.shared.registerForRemoteNotifications()
    }

    private func register(_ registration: PushRegistration, with runner: RunnerSnapshot) {
        let connection = ObjectIdentifier(runner.connection)
        if let last = sent[runner.id], last.connection == connection, last.registration == registration { return }
        sent[runner.id] = (connection, registration)
        Task {
            do {
                try await runner.connection.registerForPush(registration)
                if let link = runners?.links.first(where: { $0.id == runner.id }) {
                    await link.notifications.load(from: runner.connection)
                }
                Self.logger.info("Registered for push with a runner")
            } catch {
                // Sent again on the next connection. A runner older than notifications refuses it.
                Self.logger.info("A runner didn't take the push registration")
            }
        }
    }

    /// Takes away the notifications of sessions and forms that no longer need anyone, such as a
    /// request answered on another device, and warnings about a build this device no longer runs.
    private func removeSettled(_ runners: [RunnerSnapshot]) {
        let needing = Dictionary(runners.map { ($0.deviceId, $0) }, uniquingKeysWith: { first, _ in first })
        let build = ThisDevice.build
        Task {
            let center = UNUserNotificationCenter.current()
            let settled = await center.deliveredNotifications().filter { delivered in
                if let warning = BuildExpiryWarning(userInfo: delivered.request.content.userInfo) {
                    return warning.build.map { $0 != build } ?? false
                }
                guard let push = PushedNotification(userInfo: delivered.request.content.userInfo),
                      let runner = needing[push.deviceId]
                else { return false }
                return switch push.subject {
                case .session(let sessionId): !runner.needingYou.contains(sessionId)
                case .form(_, let formId): !runner.waitingForms.contains(formId)
                }
            }
            guard !settled.isEmpty else { return }
            center.removeDeliveredNotifications(withIdentifiers: settled.map(\.request.identifier))
        }
    }

    func application(_: UIApplication, didRegisterForRemoteNotificationsWithDeviceToken deviceToken: Data) {
        guard let topic = Bundle.main.bundleIdentifier else { return }
        // Debug builds are signed for Apple's sandbox, and TestFlight's for production.
        #if DEBUG
        let environment = PushRegistration.Environment.sandbox
        #else
        let environment = PushRegistration.Environment.production
        #endif
        registration = PushRegistration(deviceToken: deviceToken, environment: environment, topic: topic)
    }

    func application(_: UIApplication, didFailToRegisterForRemoteNotificationsWithError error: any Error) {
        Self.logger.error("Apple gave no push token: \((error as NSError).code, privacy: .public)")
    }

    /// What to open for a tapped notification, once, or nil when the runner it came from isn't one
    /// this device uses anymore.
    func takeTapped(from runners: RunnersStore) -> TappedNotification? {
        guard let push = tapped else { return nil }
        tapped = nil
        guard let link = runners.links.first(where: { $0.deviceId == push.deviceId }) else {
            Self.logger.info("A tapped notification came from a runner this device doesn't use")
            return nil
        }
        return switch push.subject {
        case .session(let sessionId): .session(SessionReference(runnerID: link.id, sessionId: sessionId))
        case .form: .runnerSettings(runnerID: link.id)
        }
    }

    private func isOnScreen(_ push: PushedNotification) -> Bool {
        guard case .session(let sessionId) = push.subject else { return false }
        return runners?.links.first { $0.deviceId == push.deviceId }?.isRead(sessionId) == true
    }
}

/// With completion handlers rather than `async`, which calls UIKit back off the main thread, and
/// UIKit then aborts the app as a tap opens it.
extension PushNotifications: @MainActor UNUserNotificationCenterDelegate {
    /// With the app open, every session but the one a person is looking at still notifies.
    func userNotificationCenter(
        _: UNUserNotificationCenter, willPresent notification: UNNotification,
        withCompletionHandler completionHandler: @escaping (UNNotificationPresentationOptions) -> Void
    ) {
        let push = PushedNotification(userInfo: notification.request.content.userInfo)
        completionHandler(push.map(isOnScreen) == true ? [] : [.banner, .list, .sound])
    }

    func userNotificationCenter(
        _: UNUserNotificationCenter, didReceive response: UNNotificationResponse,
        withCompletionHandler completionHandler: @escaping () -> Void
    ) {
        if let push = PushedNotification(userInfo: response.notification.request.content.userInfo) { tapped = push }
        completionHandler()
    }
}

private struct Snapshot: Equatable {
    let registration: PushRegistration?
    let runners: [RunnerSnapshot]
}

/// What push notifications need of one connected runner.
private struct RunnerSnapshot: Equatable {
    let id: String
    let deviceId: String
    let connection: RunnerConnection
    let needingYou: Set<String>
    let waitingForms: Set<String>

    @MainActor
    init?(_ link: RunnerLink) {
        guard link.status == .connected, let connection = link.connection, let deviceId = link.deviceId else { return nil }
        id = link.id
        self.deviceId = deviceId
        self.connection = connection
        needingYou = Set(link.sessions.byID.values.filter { SessionStatus($0).needsYou }.map(\.sessionId))
        waitingForms = Set(link.lineForms.forms.map(\.formId))
    }

    static func == (one: Self, other: Self) -> Bool {
        one.id == other.id && one.connection === other.connection && one.needingYou == other.needingYou
            && one.waitingForms == other.waitingForms
    }
}

enum TappedNotification {
    case session(SessionReference)
    case runnerSettings(runnerID: String)
}

/// Opens what a tapped notification is about in the window in front.
struct OpensTappedNotifications: ViewModifier {
    let tabs: SessionTabs
    @Environment(PushNotifications.self) private var push
    @Environment(RunnersStore.self) private var runners
    @Environment(\.scenePhase) private var scenePhase
    @Environment(\.openWindow) private var openWindow

    func body(content: Content) -> some View {
        content
            .onChange(of: push.tapped, initial: true) { open() }
            .onChange(of: scenePhase) { open() }
    }

    private func open() {
        guard scenePhase == .active, push.tapped != nil else { return }
        // A tap that launches the app can arrive before the runners are read from the keychain.
        runners.start()
        switch push.takeTapped(from: runners) {
        case .session(let reference):
            tabs.isShowingSettings = false
            tabs.open(reference, with: openWindow)
        case .runnerSettings(let runnerID):
            runners.settingsRunnerID = runnerID
            tabs.isShowingSettings = true
        case nil:
            break
        }
    }
}
#endif
