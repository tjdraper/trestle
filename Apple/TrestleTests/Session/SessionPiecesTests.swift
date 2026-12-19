import Foundation
import Testing
@testable import Trestle
@testable import TrestleKit

/// A session opened at its end, whose rest comes in pieces (spec §9).
@MainActor
struct SessionPiecesTests {
    private let hello = ClientHello(name: "Trestle", version: "0.1.0", platform: "macOS")

    @Test func theRestOfASessionLoadsByItselfNearestFirstAndOnePieceAtATime() async throws {
        // Arrange
        let runner = PiecesRunner()
        runner.hold()

        // Act
        let (link, follower) = try await open(runner)
        try await waitUntil { runner.asked.count == 1 }
        try await Task.sleep(for: .milliseconds(50))
        let askedWhileWaiting = runner.asked.count
        let atFirst = numbers(follower)
        runner.release()
        try await waitUntil { follower.transcript.newest.earlier == nil }

        // Assert
        #expect(askedWhileWaiting == 1)
        #expect(atFirst == Array(91...100))
        #expect(numbers(follower) == Array(1...100))
        #expect(runner.opens.first?["params"]?["tail"] == .number(65536))
        #expect(runner.asked.compactMap { $0["params"]?["before"] } == [91, 71, 51, 31, 11].map { .string("s1:\($0)") })
        #expect(follower.lastPosition == "s1:100")
        link.stop()
    }

    @Test func whatStandsFromBeforeTheEndShowsAtOnceAndIsntDrawn() async throws {
        // Arrange
        let runner = PiecesRunner()
        runner.hold()

        // Act
        let (link, follower) = try await open(runner)

        // Assert
        #expect(follower.waiting.map(\.id) == ["pm_1"])
        #expect(follower.info.usage?.used == 52000)
        #expect(follower.lastPosition == "s1:100")
        #expect(follower.transcript.newest.events.count == 10)
        link.stop()
    }

    @Test func aJumpGoesAheadOfTheRestAndTheGapFillsInAfterwards() async throws {
        // Arrange
        let runner = PiecesRunner()
        runner.hold()
        let (link, follower) = try await open(runner)
        try await waitUntil { runner.asked.count == 1 }
        var jumped: (gap: Bool, more: Bool)?
        var atJump: [Int] = []
        follower.onTranscriptChange = { change in
            guard case let .jumped(_, more, gap) = change else { return }
            jumped = (gap, more)
            atJump = numbers(follower, in: follower.transcript.jumpedTo)
        }

        // Act
        follower.wants.jump = .message("m_20")
        runner.release()
        try await waitUntil { follower.transcript.newest.earlier == nil }

        // Assert
        #expect(runner.asked[1].method == "session/part")
        #expect(jumped?.gap == true)
        #expect(jumped?.more == true)
        #expect(atJump == Array(18...37))
        #expect(runner.asked[2]["params"]?["after"] == .string("s1:37"))
        #expect(numbers(follower) == Array(1...100))
        #expect(follower.transcript.jumpedTo == nil)
        link.stop()
    }

    @Test func aJumpToAMessageInAPieceAlreadyOnItsWayIsFoundThere() async throws {
        // Arrange
        let runner = PiecesRunner()
        runner.hold()
        let (link, follower) = try await open(runner)
        try await waitUntil { runner.asked.count == 1 }
        var failed = false
        follower.onTranscriptChange = { if case .jumpFailed = $0 { failed = true } }

        // Act
        follower.wants.jump = .message("m_80")
        runner.release()
        try await waitUntil { follower.transcript.newest.earlier == nil }

        // Assert
        #expect(!failed)
        #expect(follower.wants.jump == nil)
        #expect(!runner.asked.contains { $0.method == "session/part" })
        link.stop()
    }

    @Test func aMessageTheSessionDoesntHaveEndsTheJumpAndTheRestStillLoads() async throws {
        // Arrange
        let runner = PiecesRunner()
        runner.hold()
        let (link, follower) = try await open(runner)
        var failed = false
        follower.onTranscriptChange = { if case .jumpFailed = $0 { failed = true } }

        // Act
        follower.wants.jump = .message("m_1000")
        runner.release()
        try await waitUntil { follower.transcript.newest.earlier == nil }

        // Assert
        #expect(failed)
        #expect(follower.wants.jump == nil)
        link.stop()
    }

    @Test func anImageLoadsInPartsAheadOfTheRestOfTheSession() async throws {
        // Arrange
        let runner = PiecesRunner()
        runner.hold()
        let (link, follower) = try await open(runner)
        try await waitUntil { runner.asked.count == 1 }
        var images: [String: Data?] = [:]
        follower.onImage = { images[$0] = $1 }

        // Act
        follower.wants.images = ["s1:4:0", "s1:5:0"]
        runner.release()
        try await waitUntil { follower.transcript.newest.earlier == nil }

        // Assert
        #expect(images["s1:4:0"] == PiecesRunner.image)
        #expect(images["s1:5:0"] == .some(nil))
        #expect(runner.asked.map(\.method)[1...4] == ["session/image", "session/image", "session/image", "session/image"])
        #expect(follower.wants.images.isEmpty)
        link.stop()
    }

    @Test func aPieceAskedForBeforeTheSessionCameAgainIsThrownAway() async throws {
        // Arrange
        let runner = PiecesRunner()
        runner.hold()
        let (link, follower) = try await open(runner)
        try await waitUntil { runner.asked.count == 1 }

        // Act
        runner.reset()
        try await waitUntil { follower.lastPosition == "s2:100" }
        runner.release()
        // The positions of the session sent again are ones this runner refuses.
        try await waitUntil { follower.refusedPieces }
        try await Task.sleep(for: .milliseconds(50))

        // Assert
        #expect(numbers(follower) == Array(91...100))
        #expect(runner.asked.count == 2)
        link.stop()
    }

    @Test func aRunnerWithoutPiecesSendsTheWholeSession() async throws {
        // Arrange
        let runner = PiecesRunner(sendsPieces: false)

        // Act
        let (link, follower) = try await open(runner)

        // Assert
        #expect(numbers(follower) == Array(1...100))
        #expect(runner.opens.first?["params"]?["tail"] == nil)
        #expect(runner.asked.isEmpty)
        link.stop()
    }

    @Test func anythingArrivingCountsAsAnAnswerAndSilenceDoesnt() async throws {
        // Arrange
        let runner = PiecesRunner()
        let connection = try await RunnerConnection.open(runner, hello: hello)
        let silent = SilentRunner()
        let silentConnection = try await RunnerConnection.open(silent, hello: hello)
        let busy = SilentRunner()
        let busyConnection = try await RunnerConnection.open(busy, hello: hello)
        let sending = Task {
            for _ in 0..<15 {
                busy.sendPartOfAMessage()
                try await Task.sleep(for: .milliseconds(40))
            }
            busy.close()
        }

        // Act
        let answers = await RunnerLink.isAnswering(connection, wait: .milliseconds(200))
        let staysSilent = await RunnerLink.isAnswering(silentConnection, wait: .milliseconds(200))
        let start = ContinuousClock.now
        let closes = await RunnerLink.isAnswering(busyConnection, wait: .milliseconds(200))
        let busyFor = ContinuousClock.now - start
        sending.cancel()

        // Assert
        #expect(answers)
        #expect(!staysSilent)
        // It only gave up once the connection closed, after three waits with no answer.
        #expect(!closes)
        #expect(busyFor >= .milliseconds(300))
    }

    private func open(_ runner: PiecesRunner) async throws -> (RunnerLink, SessionFollower) {
        let link = RunnerLink(local: "Studio")
        link.start(adopting: try await RunnerConnection.open(runner, hello: hello))
        try await waitUntil { link.status == .connected }
        let follower = link.follow(PiecesRunner.sessionId, for: UUID())
        follower.onTranscriptChange = { _ in /* Only a follower with a page gets its pieces. */ }
        try await waitUntil { follower.isCaughtUp && follower.runnerReads != nil }
        return (link, follower)
    }

    private func numbers(_ follower: SessionFollower) -> [Int] {
        numbers(follower, in: follower.transcript.newest)
    }

    private func numbers(_: SessionFollower, in part: SessionTranscript.Part?) -> [Int] {
        (part?.events ?? []).compactMap { event in
            guard case .string(let position) = event["params"]?["position"] else { return nil }
            return Int(position.split(separator: ":").last ?? "")
        }
    }
}

/// Answers `hello` and nothing else.
private final class SilentRunner: MessageTransport {
    let messages: AsyncThrowingStream<[Data], any Error>
    private let continuation: AsyncThrowingStream<[Data], any Error>.Continuation

    init() {
        (messages, continuation) = AsyncThrowingStream.makeStream()
    }

    func send(_ message: Data) async throws {
        let request = try JSONValue(parsing: message)
        guard request.method == "hello" else { return }
        let answer = #"{"jsonrpc": "2.0", "id": 1, "result": {"protocolVersion": 1, "signedIn": true}}"#
        continuation.yield([Data(answer.utf8)])
    }

    func sendPartOfAMessage() { continuation.yield([]) }

    func close() { continuation.finish() }
}

@MainActor
func waitUntil(_ condition: () -> Bool) async throws {
    let deadline = ContinuousClock.now + .seconds(5)
    while !condition() {
        guard ContinuousClock.now < deadline else { throw ConnectionError.closed }
        try await Task.sleep(for: .milliseconds(5))
    }
}
