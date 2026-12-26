import Foundation
import Testing
@testable import Trestle
@testable import TrestleKit

/// What the transcript's page is sent as its session arrives.
@MainActor
struct TranscriptUpdatesTests {
    private final class Page {
        var messages: [JSONValue] = []
        var types: [String] { messages.map { $0.text("type") ?? "" } }
        func last(_ type: String) -> JSONValue? { messages.last { $0.text("type") == type } }
    }

    private let page = Page()
    private let follower = SessionFollower(sessionId: PiecesRunner.sessionId)

    @Test func theLastTurnIsDrawnFirstThenWhatsAboveItOnceItsOnScreen() async throws {
        // Arrange
        let updates = updates()
        updates.pageLoaded()

        // Act
        try receive(events: 1...30, earlier: "s1:1")
        try await waitUntil { page.types.contains("caughtUp") }
        let opening = page.messages
        updates.painted()

        // Assert
        #expect(opening.map { $0.text("type") } == ["clear", "events", "caughtUp"])
        #expect(opening[0]["more"] == .bool(true))
        #expect(opening[0].text("title") == "Long")
        #expect(opening[1].numbers == Array(21...30))
        #expect(page.last("earlier")?.numbers == Array(1...20))
        #expect(page.last("earlier")?["more"] == .bool(true))
        #expect(!updates.isWaiting)
    }

    @Test func nothingIsDrawnUntilTheEndHasArrived() async throws {
        // Arrange
        let updates = updates()
        updates.pageLoaded()

        // Act
        try receive(events: 1...3, earlier: nil, caughtUp: false)
        try await Task.sleep(for: .milliseconds(50))

        // Assert
        #expect(page.messages.isEmpty)
        #expect(updates.isWaiting)
    }

    @Test func aSearchResultFurtherBackShowsOnceItsPartHasLoaded() async throws {
        // Arrange
        let updates = updates(target: .message("m_5"))
        updates.pageLoaded()
        try receive(events: 91...100, earlier: "s1:91")
        try await waitUntil { follower.wants.jump != nil }
        let drawnBefore = page.messages.count

        // Act
        follower.receiveJump(SessionPiece(events: (3...9).map(event), earlier: "s1:3", reachesBefore: false))
        try await waitUntil { page.types.contains("caughtUp") }

        // Assert
        #expect(drawnBefore == 0)
        #expect(page.types == ["clear", "events", "part", "caughtUp"])
        #expect(page.messages[1]["hold"] == .bool(true))
        #expect(page.messages[2].text("messageId") == "m_5")
        #expect(page.messages[2]["gap"] == .bool(true))
        #expect(!updates.isWaiting)
    }

    @Test func eventsAndPiecesReachThePageInTheOrderTheyCame() async throws {
        // Arrange
        let updates = updates()
        updates.pageLoaded()
        try receive(events: 91...100, earlier: "s1:91")
        try await waitUntil { page.types.contains("caughtUp") }
        updates.painted()
        page.messages = []

        // Act
        try receive(event: 101)
        try receive(event: 102)
        follower.receive(SessionPiece(events: (81...90).map(event), earlier: "s1:81"), for: .newest)
        try receive(event: 103)
        try await waitUntil { page.messages.count == 3 }

        // Assert
        #expect(page.types == ["events", "earlier", "events"])
        #expect(page.messages.map(\.numbers) == [[101, 102], Array(81...90), [103]])
    }

    @Test func thePageLoadedAgainGetsEverythingTheFollowerHas() async throws {
        // Arrange
        let updates = updates()
        updates.pageLoaded()
        try receive(events: 91...100, earlier: "s1:91")
        try await waitUntil { page.types.contains("caughtUp") }
        updates.painted()
        follower.receive(SessionPiece(events: (81...90).map(event), earlier: "s1:81"), for: .newest)
        page.messages = []

        // Act
        updates.pageEnded()
        updates.pageLoaded()

        // Assert
        #expect(page.types == ["clear", "events"])
        #expect(page.messages[0]["more"] == .bool(true))
        #expect(page.messages[1].numbers == Array(81...100))
    }

    @Test func scrollingToTheTopFetchesTheStartUnlessSomeoneGoesBackToTheEnd() async throws {
        // Arrange
        let updates = updates()
        updates.pageLoaded()
        try receive(events: 91...100, earlier: "s1:91")
        try await waitUntil { page.types.contains("caughtUp") }
        updates.painted()

        // Act and assert
        updates.go(to: .start)
        try await waitUntil { follower.wants.jump == .start }
        #expect(updates.isWaiting)
        updates.cancelJump()
        #expect(follower.wants.jump == nil)
        #expect(!updates.isWaiting)
    }

    @Test func goingToAMessageAlreadyThereWaitsOnlyUntilItsShown() async throws {
        // Arrange
        let updates = updates()
        updates.pageLoaded()
        try receive(events: 91...100, earlier: nil)
        try await waitUntil { page.types.contains("caughtUp") }
        updates.painted()

        // Act
        updates.go(to: .message("m_95"))
        let waitsAtFirst = updates.isWaiting
        try await waitUntil { !updates.isWaiting }

        // Assert
        #expect(waitsAtFirst)
        #expect(page.last("scrollTo")?.text("messageId") == "m_95")
    }

    private func updates(target: SessionTranscript.Target? = nil) -> TranscriptUpdates {
        TranscriptUpdates(follower: follower, target: target) { [page] in page.messages.append($0) }
    }

    private func receive(events: ClosedRange<Int>, earlier: String?, caughtUp: Bool = true) throws {
        let session = #"{"sessionId": "claude:long", "lineId": "claude", "cwd": "/me", "title": "Long", "state": "idle", "pinned": false}"#
        let summary = try JSONValue(parsing: Data(session.utf8)).decode(as: SessionSummary.self)
        follower.receive(.sessionOpened(OpenedSession(session: summary, replay: "full", acp: nil, earlier: earlier, standing: nil)))
        for number in events { try receive(event: number) }
        if caughtUp { follower.receive(.sessionCaughtUp(sessionId: PiecesRunner.sessionId)) }
    }

    private func receive(event number: Int) throws {
        follower.receive(RunnerNotification(method: "session/event", params: try #require(event(number)["params"])))
    }

    private func event(_ number: Int) -> JSONValue {
        .object(["method": .string("session/event"), "params": .object([
            "sessionId": .string(PiecesRunner.sessionId), "position": .string("s1:\(number)"),
            "update": .object([
                "sessionUpdate": .string(number % 10 == 1 ? "user_message_chunk" : "agent_message_chunk"),
                "messageId": .string("m_\(number)"),
            ]),
        ])])
    }
}

private extension JSONValue {
    func text(_ key: String) -> String? {
        if case .string(let text) = self[key] { text } else { nil }
    }

    /// The numbers of the events in a message to the page.
    var numbers: [Int] {
        guard case .array(let events) = self["messages"] else { return [] }
        return events.compactMap { event in
            event["params"]?.text("position").flatMap { $0.split(separator: ":").last }.flatMap { Int($0) }
        }
    }
}
