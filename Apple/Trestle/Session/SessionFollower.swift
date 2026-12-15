import Foundation
import Observation
import TrestleKit

/// What one window shows of a session it follows: its summary, its state, and the text of its
/// messages. E4's transcript takes over drawing the content.
@MainActor
@Observable
final class SessionFollower {
    enum Role { case user, agent, tool }

    struct Message: Identifiable, Equatable {
        /// The position of its first chunk, which is unique.
        let id: String
        /// ACP's ID, which every chunk of the message carries, when the line gives one.
        let messageId: String?
        let role: Role
        var text: String
    }

    let sessionId: String
    private(set) var summary: SessionSummary?
    private(set) var state = SessionState.unknown
    private(set) var messages: [Message] = []
    private(set) var isCaughtUp = false
    /// The position of the last event it has, to follow again from after reconnecting.
    private(set) var lastPosition: String?
    var failure: String?
    /// Deleted, or gone since the window last showed it, so the window closes.
    var isGone = false
    /// Whether a person looks at the session, as its window last said.
    var reads = false
    /// Whether the runner counts this connection as reading it, once it follows the session.
    var runnerReads: Bool?

    init(sessionId: String) {
        self.sessionId = sessionId
    }

    /// Starts again from what opening the session answered, since its content follows from the start.
    func begin(_ opened: OpenedSession) {
        summary = opened.session
        state = opened.session.status
        if opened.replay == "full" {
            messages = []
            lastPosition = nil
        }
        isCaughtUp = false
    }

    func receive(_ notification: RunnerNotification) {
        switch notification {
        case .sessionEvent(let event):
            add(event)
        case .sessionCaughtUp:
            isCaughtUp = true
        case .sessionState(let change):
            state = change.status
            if change.deleted == true { isGone = true }
        case .sessionReset(let opened):
            begin(opened)
        case let .sessionsChanged(changed, removed):
            if let mine = changed.first(where: { $0.sessionId == sessionId }) { summary = mine }
            if removed.contains(sessionId) { isGone = true }
        default:
            break
        }
    }

    private func add(_ event: SessionEvent) {
        lastPosition = event.position
        guard event.subagent == nil else { return }
        let update = event.update
        let messageId = if case .string(let id) = update["messageId"] { id } else { String?.none }
        switch event.kind {
        case "user_message_chunk": append(text(of: update["content"]), as: .user, event: event, messageId: messageId)
        case "agent_message_chunk": append(text(of: update["content"]), as: .agent, event: event, messageId: messageId)
        case "tool_call":
            if case .string(let title) = update["title"] {
                messages.append(Message(id: event.position, messageId: nil, role: .tool, text: title))
            }
        default: break
        }
    }

    /// Chunks of one message share its ID. A line that gives none sends one message's chunks in a row.
    private func append(_ text: String, as role: Role, event: SessionEvent, messageId: String?) {
        guard !text.isEmpty else { return }
        if let last = messages.last, last.role == role, last.messageId == messageId {
            messages[messages.count - 1].text += text
        } else {
            messages.append(Message(id: event.position, messageId: messageId, role: role, text: text))
        }
    }

    private func text(of content: JSONValue?) -> String {
        if case .string(let text) = content?["text"] { text } else { "" }
    }
}
