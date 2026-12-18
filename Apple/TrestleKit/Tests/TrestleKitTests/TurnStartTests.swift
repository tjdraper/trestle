import Foundation
import Testing
@testable import TrestleKit

struct TurnStartTests {
    @Test func everyDeviceReadsTheSameStartForATurnUntilItEnds() throws {
        // Arrange
        let steps = try Fixture.load("03-permission-answered-by-one-of-two-devices.json").exchange

        // Act
        let changes = steps.compactMap { step -> (device: String, change: SessionStateChange)? in
            guard case .string("session/state") = step.message["method"], let params = step.message["params"],
                  case .sessionState(let change) = RunnerNotification(method: "session/state", params: params) else { return nil }
            return (step.connection, change)
        }

        // Assert
        let inTurn = changes.filter { [.running, .waitingOnPerson].contains($0.change.status) }
        #expect(Set(inTurn.map(\.device)) == ["mac", "phone"])
        #expect(Set(inTurn.map(\.change.turnStartedAt)) == [try Date("2026-12-11T15:12:00Z", strategy: .iso8601)])
        let ended = changes.filter { $0.change.status == .idle }
        #expect(!ended.isEmpty)
        #expect(ended.allSatisfy { $0.change.turnStartedAt == nil })
    }
}

struct BackgroundWorkTests {
    @Test func anIdleSessionCarriesWhatItWaitsOn() throws {
        // Arrange
        let params = try JSONDecoder().decode(JSONValue.self, from: Data("""
            {"sessionId": "claude:s1", "state": "idle",
             "background": [{"name": "Run the tests", "taskType": "shell"}, {"name": "Claude is working", "taskType": "turn"}]}
            """.utf8))

        // Act
        guard case .sessionState(let change) = RunnerNotification(method: "session/state", params: params) else {
            Issue.record("session/state didn't decode")
            return
        }

        // Assert
        #expect(change.status == .idle)
        #expect(change.background?.map(\.name) == ["Run the tests", "Claude is working"])
        #expect(change.background?.map(\.isOwnTurn) == [false, true])
    }
}
