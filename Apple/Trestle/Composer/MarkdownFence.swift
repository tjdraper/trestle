import Foundation

/// A fenced code block in a prompt: its opening line, and its closing line once it's typed, each
/// without its line break.
nonisolated struct MarkdownFence {
    let opener: NSRange
    let closer: NSRange?

    var lines: [NSRange] { [opener] + (closer.map { [$0] } ?? []) }

    /// A complete block, from its opening fence to the end of its closing one.
    var block: NSRange? {
        closer.map { NSRange(location: opener.location, length: NSMaxRange($0) - opener.location) }
    }

    /// Every fence in the text, found by looking closely only at lines that start with a backtick
    /// or a tilde, so a long text is quick to scan.
    static func all(in string: NSString) -> [MarkdownFence] {
        var fences: [MarkdownFence] = []
        var open: (range: NSRange, marker: String)?
        var lineStart = 0
        while lineStart < string.length {
            let lineRange = string.lineRange(for: NSRange(location: lineStart, length: 0))
            lineStart = NSMaxRange(lineRange)
            guard startsLikeFence(string, at: lineRange.location, before: lineStart) else { continue }
            let range = contentRange(string, lineRange)
            let content = string.substring(with: range)
            if let current = open {
                if closesFence(content, opened: current.marker) {
                    fences.append(MarkdownFence(opener: current.range, closer: range))
                    open = nil
                }
            } else if let marker = fenceMarker(content) {
                open = (range, marker)
            }
        }
        if let open { fences.append(MarkdownFence(opener: open.range, closer: nil)) }
        return fences
    }

    /// Whether `location` is inside a fenced code block, where Return adds a line.
    /// The line that opens a fence counts as inside it, and the line that closes one as outside, so
    /// Return after typing ```` ```swift ```` adds a line, and Return after the closing fence sends.
    static func isInFence(_ text: String, at location: Int) -> Bool {
        let string = text as NSString
        return isInFence(location, fences: all(in: string), length: string.length)
    }

    /// The same, against fences already found, for checking many places in one text.
    static func isInFence(_ location: Int, fences: [MarkdownFence], length: Int) -> Bool {
        let location = min(location, length)
        return fences.contains { fence in
            guard location >= fence.opener.location else { return false }
            guard let closer = fence.closer else { return true }
            return location < closer.location
        }
    }

    /// Whether `location` is in a fence or after an unclosed backtick on its line, where a curly
    /// quote or a dash would change the code the agent receives.
    static func isInCode(_ text: String, at location: Int, fences known: [MarkdownFence]? = nil) -> Bool {
        let string = text as NSString
        if isInFence(location, fences: known ?? all(in: string), length: string.length) { return true }
        let line = string.lineRange(for: NSRange(location: min(location, string.length), length: 0))
        let before = string.substring(with: NSRange(location: line.location, length: min(location, string.length) - line.location))
        return before.filter { $0 == "`" }.count % 2 == 1
    }

    /// A line's range without its line break.
    static func contentRange(_ string: NSString, _ lineRange: NSRange) -> NSRange {
        var end = NSMaxRange(lineRange)
        while end > lineRange.location, CharacterSet.newlines.contains(UnicodeScalar(string.character(at: end - 1)) ?? " ") {
            end -= 1
        }
        return NSRange(location: lineRange.location, length: end - lineRange.location)
    }

    /// Whether the line's first character after its spaces is a backtick or a tilde, the only
    /// lines that can open or close a fence.
    private static func startsLikeFence(_ string: NSString, at start: Int, before end: Int) -> Bool {
        var index = start
        while index < end {
            switch string.character(at: index) {
            case 0x20, 0x09: index += 1
            case 0x60, 0x7E: return true
            default: return false
            }
        }
        return false
    }

    /// The fence's backticks or tildes when the line opens a fenced code block.
    private static func fenceMarker(_ line: String) -> String? {
        guard let match = marker.firstMatch(in: line, range: NSRange(location: 0, length: (line as NSString).length)) else {
            return nil
        }
        return (line as NSString).substring(with: match.range(at: 1))
    }

    /// CommonMark closes a fence with at least as many of the same character and nothing after.
    private static func closesFence(_ line: String, opened: String) -> Bool {
        let trimmed = line.trimmingCharacters(in: .whitespaces)
        guard let first = opened.first, trimmed.count >= opened.count else { return false }
        return trimmed.allSatisfy { $0 == first }
    }

    // swiftlint:disable:next force_try
    private static let marker = try! NSRegularExpression(pattern: "^ {0,3}(`{3,}|~{3,})")
}
