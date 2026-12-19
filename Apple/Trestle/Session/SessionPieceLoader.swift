import Foundation
import os
import TrestleKit

/// Fetches what sessions opened at their end don't have yet, over one connection (spec §9, In
/// pieces). It asks for one thing at a time, so a prompt or another session waits behind one piece
/// at most, even on a slow link.
@MainActor
final class SessionPieceLoader {
    /// How much of a session's end to open it with. About a second on a 70 kB/s link.
    static let tail = 64 * 1024
    private static let piece = 128 * 1024
    /// Less for a place someone waits to see.
    private static let jump = 64 * 1024
    /// Base64 makes it a piece's size again.
    private static let imagePart = 96 * 1024

    private enum Step {
        case jump(SessionFollower, SessionTranscript.Target, before: String)
        case earlier(SessionFollower, SessionTranscript.Place, before: String, after: String?)
        case image(SessionFollower, String)
    }

    private let connection: RunnerConnection
    private let followers: () -> [SessionFollower]
    private var task: Task<Void, Never>?
    private var isStopped = false
    /// What has arrived of images still loading, since something more urgent can come between two
    /// parts of one.
    private var images: [String: Data] = [:]
    private static let logger = Logger(subsystem: AppLog.subsystem, category: "Pieces")

    init(connection: RunnerConnection, followers: @escaping () -> [SessionFollower]) {
        self.connection = connection
        self.followers = followers
    }

    func stop() {
        isStopped = true
        task?.cancel()
    }

    /// Looks again for something to fetch, unless it's already fetching.
    func wake() {
        guard task == nil, !isStopped else { return }
        task = Task {
            while !isStopped, let step = next() { await perform(step) }
            task = nil
        }
    }

    /// A jump, then a piece someone scrolled up to, then images about to show, then whatever is left
    /// of each session, with the ones a person is looking at first.
    private func next() -> Step? {
        let ready = followers().filter { $0.onTranscriptChange != nil && $0.isCaughtUp && $0.runnerReads != nil && !$0.refusedPieces }
        let ordered = ready.filter(\.reads) + ready.filter { !$0.reads }
        return first(jump, of: ordered) ?? first(scrolledUpTo, of: ordered)
            ?? first({ follower in follower.wants.images.first.map { .image(follower, $0) } }, of: ordered)
            ?? first({ self.earlier($0, .newest) ?? self.earlier($0, .jumpedTo) }, of: ordered)
    }

    private func first(_ step: (SessionFollower) -> Step?, of followers: [SessionFollower]) -> Step? {
        followers.lazy.compactMap(step).first
    }

    private func jump(_ follower: SessionFollower) -> Step? {
        guard let target = follower.wants.jump, let before = follower.transcript.newest.earlier else { return nil }
        return .jump(follower, target, before: before)
    }

    private func scrolledUpTo(_ follower: SessionFollower) -> Step? {
        switch follower.wants.loadingRow {
        case .top: earlier(follower, follower.transcript.jumpedTo == nil ? .newest : .jumpedTo)
        case .gap: earlier(follower, .newest)
        case nil: nil
        }
    }

    private func earlier(_ follower: SessionFollower, _ place: SessionTranscript.Place) -> Step? {
        follower.transcript.request(before: place).map { .earlier(follower, place, before: $0.before, after: $0.after) }
    }

    private func perform(_ step: Step) async {
        switch step {
        case let .jump(follower, target, before):
            let messageId: String? = if case .message(let id) = target { id } else { nil }
            let piece = await ask(follower) {
                try await self.connection.part(of: follower.sessionId, around: messageId, before: before, limit: Self.jump)
            }
            if let piece, follower.wants.jump == target { follower.receiveJump(piece) }
        case let .earlier(follower, place, before, after):
            let piece = await ask(follower) {
                try await self.connection.earlierPiece(of: follower.sessionId, before: before, after: after, limit: Self.piece)
            }
            if let piece { follower.receive(piece, for: place) }
        case let .image(follower, imageId):
            await loadImage(imageId, for: follower)
        }
    }

    /// The runner's answer, or nil when it has none or the session was rearranged while it came.
    private func ask(_ follower: SessionFollower, _ request: () async throws -> SessionPiece) async -> SessionPiece? {
        let arrangement = follower.transcript.arrangement
        do {
            let piece = try await request()
            return follower.transcript.arrangement == arrangement ? piece : nil
        } catch let error as ProtocolError {
            guard follower.transcript.arrangement == arrangement else { return nil }
            if error.data?["kind"] == .string("message") {
                follower.jumpFailed()
            } else {
                Self.logger.notice("A runner refused a piece of a session: \(error.code, privacy: .public)")
                follower.piecesRefused()
            }
        } catch {
            connectionFailed(error)
        }
        return nil
    }

    private func loadImage(_ imageId: String, for follower: SessionFollower) async {
        let key = "\(follower.sessionId) \(imageId)"
        do {
            let part = try await connection.imagePart(
                of: follower.sessionId, imageId: imageId, offset: images[key]?.count ?? 0, limit: Self.imagePart
            )
            let data = (images[key] ?? Data()) + part.data
            images[key] = data
            if data.count >= part.size {
                images[key] = nil
                follower.receiveImage(imageId, data)
            }
        } catch is ProtocolError {
            images[key] = nil
            follower.receiveImage(imageId, nil)
        } catch {
            connectionFailed(error)
        }
    }

    /// Nothing more can come over this connection. The next one gets its own loader.
    private func connectionFailed(_ error: any Error) {
        isStopped = true
        Self.logger.info("Stopped loading pieces: \(String(describing: type(of: error)), privacy: .public)")
    }
}
