import Foundation
import TrestleKit

/// The title and status of each session a transcript links to (spec §17), for the transcript to
/// draw its link as a card, sent again whenever they change.
@MainActor
final class LinkedSessionCards {
    private let runners: RunnersStore
    private let send: (JSONValue) -> Void
    private var watched: Set<String> = []
    private var sent: [String: Card] = [:]
    private var watching: Task<Void, Never>?

    deinit { watching?.cancel() }

    struct Card: Equatable {
        let title: String
        let status: String
        let tone: String
    }

    init(runners: RunnersStore, send: @escaping (JSONValue) -> Void) {
        self.runners = runners
        self.send = send
    }

    /// Sends the link's card now, since a page loaded again asks afresh, then whenever it changes.
    func watch(_ url: String) {
        watched.insert(url)
        sent[url] = nil
        sendChanges()
        guard watching == nil else { return }
        let changes = Observations { [runners] in runners.links.map(\.cardSnapshot) }
        watching = Task { [weak self] in
            for await _ in changes {
                guard let self else { return }
                self.sendChanges()
            }
        }
    }

    private func sendChanges() {
        for url in watched {
            let card = URL(string: url).flatMap(SessionLink.init).map { Self.card(for: $0, among: runners.links) }
                ?? Card(title: "Session", status: "Not a session link", tone: "missing")
            guard sent[url] != card else { continue }
            sent[url] = card
            send(.object([
                "type": .string("sessionLink"), "url": .string(url),
                "title": .string(card.title), "status": .string(card.status), "tone": .string(card.tone),
            ]))
        }
    }

    static func card(for link: SessionLink, among links: [RunnerLink]) -> Card {
        guard let runner = links.first(where: { $0.pin == link.pin }) else {
            return Card(title: "Session", status: "On a runner this device hasn't paired with", tone: "missing")
        }
        guard let summary = runner.sessions.byID[link.sessionId] else {
            return runner.status == .connected
                ? Card(title: "Session", status: "\(runner.name) · Not found", tone: "missing")
                : Card(title: "Session", status: "\(runner.name) · Connecting…", tone: "idle")
        }
        let item = SessionItem(link: runner, summary: summary)
        let status = item.status
        let tone = switch status {
        case .working: "working"
        case .needsYou: "needsYou"
        case .problem: "problem"
        case .unread: "unread"
        case .inTerminal, .none: "idle"
        }
        return Card(title: item.title, status: "\(runner.name) · \(status.name?.title ?? "Idle")", tone: tone)
    }
}

private extension RunnerLink {
    /// What a card reads of a runner, so a change to anything else sends nothing.
    var cardSnapshot: [String] {
        [name, pin?.base64EncodedString() ?? "", status == .connected ? "connected" : "not"]
            + sessions.byID.values.map { "\($0.sessionId)|\($0.title ?? "")|\(SessionStatus($0))" }
    }
}
