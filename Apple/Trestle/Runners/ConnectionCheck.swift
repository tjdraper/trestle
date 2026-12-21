import Foundation
import TrestleKit

extension RunnerLink {
    /// Back in the foreground, where iOS may have closed the connection while the app was suspended
    /// without either end noticing, so it's checked at once rather than at the next attempt.
    func checkAfterBackground() {
        guard status == .connected, let connection else {
            if case .refused = status { return }
            reconnect()
            return
        }
        Task {
            if await !Self.isAnswering(connection, wait: .seconds(5)), self.connection === connection { reconnect() }
        }
    }

    /// Whether the runner answers, or keeps sending something until it does, since on a slow link the
    /// answer can be behind a piece of a session that takes longer than `wait`.
    static func isAnswering(_ connection: RunnerConnection, wait: Duration) async -> Bool {
        let (outcomes, outcome) = AsyncStream.makeStream(of: Bool.self)
        Task { outcome.yield((try? await connection.status()) != nil) }
        let silence = Task {
            while !Task.isCancelled {
                let start = ContinuousClock.now
                try? await Task.sleep(for: wait)
                if await connection.lastArrival <= start { outcome.yield(false) }
            }
        }
        defer { silence.cancel() }
        for await answered in outcomes { return answered }
        return false
    }
}
