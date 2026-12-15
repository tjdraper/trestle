import Foundation
import Observation
import TrestleKit

/// Which finished turns this device has seen, so the dashboard shows a session as finished until
/// someone opens it here. Kept on the device, since the runner holds only Trestle's own organizing,
/// such as pins (§6 of the plan).
@MainActor
@Observable
final class SeenSessions {
    /// Each session's `updatedAt` when this device last looked at it, keyed by runner and session.
    private var seen: [String: Date]
    /// Turns that ended before the app first ran count as seen, so an upgrade doesn't mark every
    /// past session finished.
    private let since: Date
    private let defaults: UserDefaults

    private static let seenKey = "SeenSessions.seen"
    private static let sinceKey = "SeenSessions.since"
    /// A session's `updatedAt` can move a moment after its turn ends, such as when the harness
    /// writes its transcript, and a new turn takes longer than this.
    private static let slack: TimeInterval = 10
    /// Enough for every session someone looks at in months, without the record growing forever.
    private static let limit = 2000

    init(defaults: UserDefaults = .standard) {
        self.defaults = defaults
        seen = defaults.dictionary(forKey: Self.seenKey) as? [String: Date] ?? [:]
        if let since = defaults.object(forKey: Self.sinceKey) as? Date {
            self.since = since
        } else {
            since = .now
            defaults.set(since, forKey: Self.sinceKey)
        }
    }

    /// True when the session's last turn ended after this device last looked at it. `stopped` says
    /// the app saw it stop.
    func isUnseenFinish(_ session: SessionSummary, on runnerID: String, stopped: Bool) -> Bool {
        guard session.stopReason != nil || stopped, [.idle, .closed].contains(session.status), let updatedAt = session.updatedAt else {
            return false
        }
        let seenAt = seen[Self.key(runnerID, session.sessionId)].map { $0 + Self.slack } ?? .distantPast
        return updatedAt > max(since, seenAt)
    }

    func markSeen(_ session: SessionSummary, on runnerID: String) {
        guard let updatedAt = session.updatedAt else { return }
        seen[Self.key(runnerID, session.sessionId)] = updatedAt
        if seen.count > Self.limit {
            for (key, _) in seen.sorted(by: { $0.value < $1.value }).prefix(seen.count - Self.limit) { seen[key] = nil }
        }
        defaults.set(seen, forKey: Self.seenKey)
    }

    private static func key(_ runnerID: String, _ sessionId: String) -> String {
        "\(runnerID)|\(sessionId)"
    }
}
