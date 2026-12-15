import Foundation

/// What the prompt box shows of a session: its modes and options, its slash commands, how full its
/// context is, and the prompt the harness predicts next. It starts from the answer to opening the
/// session, which is the state when the line opened it, and each later event brings it up to date.
public struct SessionInfo: Sendable, Equatable {
    public var options = SessionOptions()
    public var commands: [SessionCommand] = []
    /// Nil until the first `usage_update`.
    public var usage: ContextUsage?
    /// From ACP's unstable `prompt_suggestions_update`. Nil when the last turn predicted nothing.
    public var suggestion: String?

    public init() {}

    public init(opened: OpenedSession) {
        options = SessionOptions(acp: opened.acp)
    }

    /// Applies one event. A subagent's events describe the subagent, so they're left out.
    public mutating func apply(_ event: SessionEvent) {
        guard event.subagent == nil else { return }
        let update = event.update
        switch event.kind {
        case "current_mode_update":
            if case .string(let id) = update["currentModeId"] { options.modes?.currentModeId = id }
        case "config_option_update":
            options.configOptions = SessionOptions.configOptions(update["configOptions"])
        case "available_commands_update":
            commands = (try? update["availableCommands"]?.decode(as: [SessionCommand].self)) ?? []
        case "usage_update":
            usage = try? update.decode(as: ContextUsage.self)
        case "prompt_suggestions_update":
            suggestion = Self.firstSuggestion(update["suggestions"])
        default:
            break
        }
    }

    /// The text of the first suggestion, whose `prompt` is ACP content blocks.
    private static func firstSuggestion(_ suggestions: JSONValue?) -> String? {
        guard case .array(let all) = suggestions, case .array(let blocks) = all.first?["prompt"] else { return nil }
        let text = blocks.compactMap { block -> String? in
            guard block["type"] == .string("text"), case .string(let text) = block["text"] else { return nil }
            return text
        }.joined()
        return text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ? nil : text
    }
}
