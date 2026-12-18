import Foundation

/// What an editor's text storage changed since it last highlighted, so it can highlight only that.
struct TextEdits {
    private enum Edits {
        case none
        case one(NSRange)
        /// A later edit can move an earlier one's text, so only a lone edit's range is kept.
        case several
    }

    private var edits = Edits.none

    /// An edit's range, in the text as the storage left it.
    mutating func add(_ range: NSRange) {
        if case .none = edits { edits = .one(range) } else { edits = .several }
    }

    /// The one edit since the last call, or nil when there were none or several.
    mutating func take() -> NSRange? {
        defer { edits = .none }
        if case .one(let range) = edits { return range }
        return nil
    }
}
