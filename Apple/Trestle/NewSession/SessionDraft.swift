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

    /// A connected runner when the chosen one isn't, and its first agent that can start a session.
    func pickDefaults(in links: [RunnerLink]) {
        let link = links.first { $0.id == runnerID }
        if link?.status != .connected, let connected = links.first(where: { $0.status == .connected }) {
            runnerID = connected.id
        }
        let chosen = links.first { $0.id == runnerID }
        lineId = lineId ?? chosen?.lines.first { $0.status == .running && !$0.needsLogin }?.lineId
    }

    /// Another runner has other agents and folders, so both start over.
    func runnerChanged(in links: [RunnerLink]) {
        guard started == nil else { return }
        lineId = nil
        cwd = nil
        pickDefaults(in: links)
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
