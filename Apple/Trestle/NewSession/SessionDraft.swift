import Foundation
import Observation
import TrestleKit

/// Where a new session starts: its runner and, from the dashboard, the project it points at.
struct DraftPlace {
    var runnerID: String?
    var path: String?
}

/// A session not started yet, in its tab: the runner, agent, and folder chosen above the composer.
/// A harness keeps a session only once it has a prompt, so the first send starts it, and the tab
/// becomes the session's.
@MainActor
@Observable
final class SessionDraft {
    var runnerID: String
    var lineId: String?
    var cwd: String?
    /// The session the first send started, kept when the rest of that send failed, such as an
    /// attachment the runner refused, so sending again goes to it.
    private(set) var started: SessionFollower?
    /// Set once the first prompt is sent, for the tab to show the session.
    private(set) var reference: SessionReference?

    init(_ place: DraftPlace?) {
        runnerID = place?.runnerID ?? "local"
        cwd = place?.path
    }

    var canStart: Bool { lineId != nil && cwd != nil }

    /// A connected runner when the chosen one is gone or has stopped trying, and its first agent that
    /// can start a session. Tabs restored at launch come before any runner connects, so this runs
    /// again whenever the runners change, until the first send.
    func pickDefaults(in runners: [DraftRunner]) {
        guard started == nil else { return }
        let chosen = runners.first { $0.id == runnerID }
        if chosen?.isConnected != true, chosen?.isConnecting != true,
           let connected = runners.first(where: \.isConnected) {
            runnerID = connected.id
            lineId = nil
            cwd = nil
        }
        lineId = lineId ?? runners.first { $0.id == runnerID }?.usableLineIds.first
    }

    /// Another runner has other agents and folders, so both start over.
    func runnerChanged(in runners: [DraftRunner]) {
        guard started == nil else { return }
        lineId = nil
        cwd = nil
        pickDefaults(in: runners)
    }

    /// The session to send the first prompt to, starting it the first time.
    func session(on link: RunnerLink) async throws -> SessionFollower {
        if let started { return started }
        guard let lineId, let cwd else { throw CancellationError() }
        let follower = try await link.startSession(lineId: lineId, cwd: cwd)
        started = follower
        return follower
    }

    func sent(on link: RunnerLink) {
        guard let started else { return }
        reference = SessionReference(runnerID: link.id, sessionId: started.sessionId)
    }
}

/// What a draft needs to know about a runner to choose it and its agent.
struct DraftRunner: Equatable {
    let id: String
    let isConnected: Bool
    let isConnecting: Bool
    /// The agents that can start a session now, in the runner's order.
    let usableLineIds: [String]
}

extension DraftRunner {
    init(_ link: RunnerLink) {
        id = link.id
        isConnected = link.status == .connected
        isConnecting = link.status == .connecting
        usableLineIds = link.lines.filter { $0.status == .running && !$0.needsLogin }.map(\.lineId)
    }
}
