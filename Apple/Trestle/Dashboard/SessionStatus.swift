import SwiftUI
import TrestleKit

/// The one status a session shows. Whether the runner holds the harness's process isn't one,
/// since it's the runner's business.
enum SessionStatus: Equatable {
    case working
    /// A permission request or a form.
    case needsYou
    case inTerminal
    /// A failed turn, a login, or a turn stopped by a limit, in a word or two. A turn you cancelled
    /// isn't one.
    case problem(String)
    case unread
    case none

    /// `state` is the session's state as a window following it last heard, which can be newer than
    /// its summary's.
    init(_ summary: SessionSummary, state: SessionState? = nil) {
        switch state ?? summary.status {
        case .running: self = .working
        case .waitingOnPerson: self = .needsYou
        case .heldByTerminal: self = .inTerminal
        case .idle, .closed, .unknown:
            if let problem = Self.problem(summary) {
                self = .problem(problem)
            } else {
                self = summary.unread == true ? .unread : .none
            }
        }
    }

    private static func problem(_ summary: SessionSummary) -> String? {
        if let error = summary.error {
            return error.code == ProtocolError.loginRequired ? "Needs Login" : "Failed"
        }
        return switch summary.stopReason {
        case "max_tokens": "Token Limit"
        case "max_turn_requests": "Turn Limit"
        default: nil
        }
    }

    /// Whether it belongs in Needs You: a request, a form, a problem, or unread messages.
    var needsYou: Bool {
        switch self {
        case .needsYou, .problem, .unread: true
        case .working, .inTerminal, .none: false
        }
    }
}

/// A session's status as a short label, or nothing when it has none.
struct SessionStatusLabel: View {
    let status: SessionStatus
    /// Increased on a selected row, whose accent background would hide a colored label.
    @Environment(\.backgroundProminence) private var prominence

    var body: some View {
        Group {
            switch status {
            case .working:
                Label("Working", systemImage: "ellipsis.circle").foregroundStyle(colored(.blue))
            case .needsYou:
                Label("Needs You", systemImage: "hand.raised.fill").foregroundStyle(colored(.orange))
            case .inTerminal:
                Label("In Terminal", systemImage: "terminal").foregroundStyle(.secondary)
            case .problem(let problem):
                Label(problem, systemImage: "exclamationmark.triangle.fill").foregroundStyle(colored(.red))
            case .unread:
                Label("Unread", systemImage: "circle.fill").foregroundStyle(colored(.tint))
            case .none:
                EmptyView()
            }
        }
        .font(.caption)
        .labelStyle(.titleAndIcon)
    }

    private func colored(_ style: some ShapeStyle) -> AnyShapeStyle {
        prominence == .increased ? AnyShapeStyle(.primary) : AnyShapeStyle(style)
    }
}
