import Foundation
import Observation
import TrestleKit

/// The notices across every runner and the app, the latest first, for the toolbar's notices panel
/// in the dashboard and session windows. A single session's news, such as a permission request,
/// belongs to the dashboard's Needs You and the tab badges instead.
@MainActor
@Observable
final class NoticesStore {
    #if os(macOS)
    let leftBehind = RunnerLeftBehind()
    let registration = LocalRunnerRegistration()
    #endif
    private var dismissedPairingFailures: [String: Date]
    /// When each notice first showed, for ordering, kept only while it shows.
    @ObservationIgnored private var firstSeen: [String: Date] = [:]
    @ObservationIgnored private var isStarted = false

    private static let dismissedPairingKey = "DismissedPairingFailures"

    init() {
        let stored = UserDefaults.standard.dictionary(forKey: Self.dismissedPairingKey) as? [String: Double] ?? [:]
        dismissedPairingFailures = stored.mapValues(Date.init(timeIntervalSinceReferenceDate:))
    }

    /// Keeps whether the runner is registered at login current. SMAppService doesn't announce it,
    /// and it changes in System Settings.
    func start() {
        guard !isStarted else { return }
        isStarted = true
        #if os(macOS)
        Task {
            while !Task.isCancelled {
                registration.refresh()
                try? await Task.sleep(for: .seconds(15))
            }
        }
        #endif
    }

    func notices(runners: RunnersStore, app: AppNotices, now: Date = .now) -> [Notice] {
        var notices = app.all
        for link in runners.links {
            #if os(macOS)
            // The registration notice already says why this Mac's runner isn't running.
            if link.isLocal, app.isRegistrationMissing, link.status == .unreachable { continue }
            #endif
            notices += RunnerNotices(link: link, dismissedPairingFailure: dismissedPairingFailures[link.id], now: now).all
        }
        let shown = Set(notices.map(\.id))
        firstSeen = firstSeen.filter { shown.contains($0.key) }
        for notice in notices where firstSeen[notice.id] == nil {
            firstSeen[notice.id] = now
        }
        return notices.enumerated()
            .sorted { lhs, rhs in
                let left = firstSeen[lhs.element.id] ?? now
                let right = firstSeen[rhs.element.id] ?? now
                return left != right ? left > right : lhs.offset < rhs.offset
            }
            .map(\.element)
    }

    func dismissPairingFailures(on link: RunnerLink, through failures: PairingFailures) {
        dismissedPairingFailures[link.id] = failures.latest
        UserDefaults.standard.set(
            dismissedPairingFailures.mapValues(\.timeIntervalSinceReferenceDate), forKey: Self.dismissedPairingKey
        )
    }
}
