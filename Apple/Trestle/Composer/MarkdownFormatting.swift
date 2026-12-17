import Foundation

/// The composer's formatting buttons as edits to the prompt's Markdown: markers wrapped around the
/// selection, or taken off when they're there already, and prefixes on each selected line. Ranges are
/// in UTF-16 units, as the text views' are.
enum MarkdownStyle: CaseIterable {
    case bold, italic, code, codeBlock, bulletList, numberedList, quote, link

    var title: String {
        switch self {
        case .bold: "Bold"
        case .italic: "Italic"
        case .code: "Code"
        case .codeBlock: "Code Block"
        case .bulletList: "Bulleted List"
        case .numberedList: "Numbered List"
        case .quote: "Quote"
        case .link: "Link"
        }
    }

    var systemImage: String {
        switch self {
        case .bold: "bold"
        case .italic: "italic"
        case .code: "chevron.left.forwardslash.chevron.right"
        case .codeBlock: "curlybraces.square"
        case .bulletList: "list.bullet"
        case .numberedList: "list.number"
        case .quote: "text.quote"
        case .link: "link"
        }
    }
}

/// One edit: the text in `range` becomes `replacement`, and `selection` is selected after it.
struct MarkdownEdit: Equatable {
    let range: NSRange
    let replacement: String
    let selection: NSRange
}

enum MarkdownFormatting {
    static func edit(_ style: MarkdownStyle, in text: String, selection: NSRange) -> MarkdownEdit {
        let text = text as NSString
        switch style {
        case .bold: return wrap("**", in: text, selection: selection)
        case .italic: return wrap("_", in: text, selection: selection)
        case .code: return wrap("`", in: text, selection: selection)
        case .link: return link(in: text, selection: selection)
        case .codeBlock: return codeBlock(in: text, selection: selection)
        case .bulletList: return prefixLines(in: text, selection: selection) { _ in "- " }
        case .numberedList: return prefixLines(in: text, selection: selection) { "\($0 + 1). " }
        case .quote: return prefixLines(in: text, selection: selection) { _ in "> " }
        }
    }

    /// Takes the markers off when the selection has them, inside or just outside it, and puts them
    /// on otherwise, with nothing selected leaving the cursor between them.
    private static func wrap(_ marker: String, in text: NSString, selection: NSRange) -> MarkdownEdit {
        let length = (marker as NSString).length
        let selected = text.substring(with: selection)
        let inner = selected.utf16.count >= 2 * length && selected.hasPrefix(marker) && selected.hasSuffix(marker)
            && !isLongerMarker(selected, marker)
        if inner {
            let unwrapped = (selected as NSString).substring(with: NSRange(location: length, length: selection.length - 2 * length))
            return MarkdownEdit(range: selection, replacement: unwrapped,
                                selection: NSRange(location: selection.location, length: (unwrapped as NSString).length))
        }
        let outside = NSRange(location: selection.location - length, length: selection.length + 2 * length)
        if outside.location >= 0, NSMaxRange(outside) <= text.length,
           text.substring(with: NSRange(location: outside.location, length: length)) == marker,
           text.substring(with: NSRange(location: NSMaxRange(selection), length: length)) == marker,
           !isInsideBold(outside, of: text, marker: marker) {
            return MarkdownEdit(range: outside, replacement: selected,
                                selection: NSRange(location: outside.location, length: selection.length))
        }
        return MarkdownEdit(range: selection, replacement: marker + selected + marker,
                            selection: NSRange(location: selection.location + length, length: selection.length))
    }

    /// `_text_` inside `__text__` is bold, not italic, so italic leaves it alone.
    private static func isLongerMarker(_ wrapped: String, _ marker: String) -> Bool {
        marker == "_" && wrapped.hasPrefix("__") && wrapped.hasSuffix("__")
    }

    /// Whether the underscores around the selection are bold's, with another beside each.
    private static func isInsideBold(_ outside: NSRange, of text: NSString, marker: String) -> Bool {
        guard marker == "_", outside.location > 0, NSMaxRange(outside) < text.length else { return false }
        return text.substring(with: NSRange(location: outside.location - 1, length: 1)) == "_"
            && text.substring(with: NSRange(location: NSMaxRange(outside), length: 1)) == "_"
    }

    /// The selection as a link's text, with the cursor where the address goes.
    private static func link(in text: NSString, selection: NSRange) -> MarkdownEdit {
        let selected = text.substring(with: selection)
        let replacement = "[\(selected)]()"
        let cursor = selected.isEmpty ? selection.location + 1 : selection.location + (replacement as NSString).length - 1
        return MarkdownEdit(range: selection, replacement: replacement, selection: NSRange(location: cursor, length: 0))
    }

    /// Fences on lines of their own around the selected lines, or taken off when they're fenced.
    private static func codeBlock(in text: NSString, selection: NSRange) -> MarkdownEdit {
        let lines = text.lineRange(for: selection)
        let block = text.substring(with: lines)
        let ending = block.hasSuffix("\n") ? "\n" : ""
        var body = String(block.dropLast(ending.count))
        var rows = body.components(separatedBy: "\n")
        if rows.count >= 2, rows.first?.hasPrefix("```") == true, rows.last == "```" {
            rows.removeFirst()
            rows.removeLast()
            body = rows.joined(separator: "\n")
            let replacement = body + ending
            return MarkdownEdit(range: lines, replacement: replacement,
                                selection: NSRange(location: lines.location, length: (body as NSString).length))
        }
        let replacement = "```\n" + body + "\n```" + ending
        return MarkdownEdit(range: lines, replacement: replacement,
                            selection: NSRange(location: lines.location + 4, length: (body as NSString).length))
    }

    /// A prefix on each selected line, or taken off when every line with text has one already.
    private static func prefixLines(in text: NSString, selection: NSRange, prefix: (Int) -> String) -> MarkdownEdit {
        let lines = text.lineRange(for: selection)
        let block = text.substring(with: lines)
        let ending = block.hasSuffix("\n") ? "\n" : ""
        let rows = String(block.dropLast(ending.count)).components(separatedBy: "\n")
        let marker = prefix(0).trimmingCharacters(in: .whitespaces)
        let pattern = marker.hasSuffix(".") ? #"^\d+\. "# : "^" + NSRegularExpression.escapedPattern(for: prefix(0))
        let prefixed = rows.map { $0.range(of: pattern, options: .regularExpression) }
        let removes = rows.indices.allSatisfy { rows[$0].isEmpty || prefixed[$0] != nil }
            && rows.contains { !$0.isEmpty }
        var number = 0
        let changed = rows.indices.map { index -> String in
            let row = rows[index]
            if removes {
                guard let found = prefixed[index] else { return row }
                return String(row[found.upperBound...])
            }
            guard !row.isEmpty || rows.count == 1 else { return row }
            defer { number += 1 }
            return prefix(number) + row
        }
        let body = changed.joined(separator: "\n")
        let replacement = body + ending
        let bodyLength = (body as NSString).length
        // A single empty line gets the prefix with the cursor after it, to type the first item.
        let newSelection = rows == [""] ? NSRange(location: lines.location + bodyLength, length: 0)
            : NSRange(location: lines.location, length: bodyLength)
        return MarkdownEdit(range: lines, replacement: replacement, selection: newSelection)
    }
}
