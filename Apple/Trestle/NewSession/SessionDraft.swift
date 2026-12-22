import Foundation
import Observation
import TrestleKit

/// A session not started yet, in its tab: the runner, agent, and folder chosen above the composer.
/// A harness keeps a session only once it has a prompt, so the first send starts it, and the tab
/// becomes the session's.
@MainActor
@Observable
final class SessionDraft {
    var runnerID: String
    var lineId: String? {
        didSet {
            // Another agent has other models and modes, even one of the same name on another runner,
            // which goes through nil.
            guard lineId != oldValue else { return }
            inherited = nil
            held = []
        }
    }
    var cwd: String?
    /// The model, effort, and mode chosen here or taken from the session this one was opened from,
    /// which the first send applies.
    var held: [OptionChange]
    /// The options of the session this one was opened from, whose efforts are its own model's.
    private var inherited: SessionOptions?
    /// The session the first send started, kept when the rest of that send failed, such as an
    /// attachment the runner refused, so sending again goes to it.
    private(set) var started: SessionFollower?
    /// Set once the first prompt is sent, for the tab to show the session.
    private(set) var reference: SessionReference?

    init(_ place: DraftPlace?) {
        runnerID = place?.runnerID ?? "local"
        cwd = place?.path
        lineId = place?.lineId
        inherited = place?.options
        held = place?.options?.inheritedChanges ?? []
    }

    var canStart: Bool { lineId != nil && cwd != nil }

    /// What the composer shows before the session starts: what the line offers a new session, with what
    /// the first send will change.
    func options(offeredBy line: Line?) -> SessionOptions {
        var options = line?.offered?.options ?? SessionOptions()
        if let inherited, !options.isEmpty { options.takeModelAndEffort(from: inherited) }
        return options.applying(held.filter { options.takes($0, oversight: line?.oversight) })
    }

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
