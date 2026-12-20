#if os(macOS)
import AppKit

typealias PlatformFont = NSFont
#else
import UIKit

typealias PlatformFont = UIFont
#endif

extension NSAttributedString.Key {
    /// Marks the text of a complete fenced code block, which the editor draws as one block.
    nonisolated static let codeBlock = NSAttributedString.Key("trestle.codeBlock")
    /// Marks quoted lines, line breaks included, so ones after another are drawn as one quote.
    nonisolated static let quote = NSAttributedString.Key("trestle.quote")
}

/// Colors a prompt's Markdown as it's typed: headings, emphasis, code, lists, quotes, and links,
/// with their markup in a fainter color. Only attributes change, never the text, so what's sent is
/// what was typed. Every color is a semantic one, so it follows light and dark mode as drawn.
@MainActor
struct MarkdownHighlighter {
    var fontSize: CGFloat
    /// The project paths chosen from the composer's list. Only these color as mentions, since only
    /// these send as links to the files.
    var mentions: Set<String> = []

    var baseFont: PlatformFont { .systemFont(ofSize: fontSize) }

    var baseAttributes: [NSAttributedString.Key: Any] {
        [.font: baseFont, .foregroundColor: MarkdownColors.text]
    }

    /// The fence lines last highlighted, to tell whether an edit can change more than its own lines.
    private var lastFences: [String]?

    /// Highlights the lines around `edited`, the only text changed since the last highlighting,
    /// and all of it when the edit may reach further, such as by opening or closing a code block.
    /// Highlighting only the edited lines keeps the rest of a long text from being laid out again.
    mutating func highlight(_ storage: NSTextStorage, around edited: NSRange?) {
        let string = storage.string as NSString
        let fences = MarkdownFence.all(in: string)
        let fenceLines = fences.flatMap(\.lines)
        let signature = fenceLines.map(string.substring(with:))
        defer { lastFences = signature }
        guard let edited, signature == lastFences, NSMaxRange(edited) <= string.length else {
            return highlight(storage, fences: fences)
        }
        // One character further, so a line break typed at a line's end takes in the line it starts.
        let lines = string.lineRange(
            for: NSRange(location: edited.location, length: min(edited.length + 1, string.length - edited.location))
        )
        // An edit to a fence's own line can turn it into another fence with the same text.
        guard !fenceLines.contains(where: { NSIntersectionRange($0, lines).length > 0 || lines.contains($0.location) }) else {
            return highlight(storage, fences: fences)
        }
        storage.beginEditing()
        defer { storage.endEditing() }
        let blocks = fences.compactMap(\.block)
        if let block = blocks.first(where: { NSIntersectionRange($0, lines).length > 0 }) {
            storage.setAttributes(baseAttributes, range: block)
            styleBlock(storage, string, block)
        } else {
            storage.setAttributes(baseAttributes, range: lines)
            highlightLines(storage, string, in: lines)
            highlightTokens(storage, in: lines)
        }
    }

    /// Highlights all of the text, as when it's replaced or the font changes.
    mutating func highlight(_ storage: NSTextStorage) {
        let string = storage.string as NSString
        let fences = MarkdownFence.all(in: string)
        lastFences = fences.flatMap(\.lines).map(string.substring(with:))
        highlight(storage, fences: fences)
    }

    private func highlight(_ storage: NSTextStorage, fences: [MarkdownFence]) {
        // One edit to the storage rather than one per attribute, each of which would lay out the
        // text again.
        storage.beginEditing()
        defer { storage.endEditing() }
        let string = storage.string as NSString
        let full = NSRange(location: 0, length: string.length)
        storage.setAttributes(baseAttributes, range: full)
        var lineStart = 0
        for block in fences.compactMap(\.block) {
            highlightLines(storage, string, in: NSRange(location: lineStart, length: block.location - lineStart))
            styleBlock(storage, string, block)
            lineStart = NSMaxRange(block)
        }
        highlightLines(storage, string, in: NSRange(location: lineStart, length: string.length - lineStart))
        highlightTokens(storage, in: full)
    }

    /// Lines outside complete code blocks. A fence without its closing line yet stays plain text
    /// until it's complete.
    private func highlightLines(_ storage: NSTextStorage, _ string: NSString, in range: NSRange) {
        var lineStart = range.location
        while lineStart < NSMaxRange(range) {
            let lineRange = string.lineRange(for: NSRange(location: lineStart, length: 0))
            highlightLine(storage, string, lineRange)
            lineStart = NSMaxRange(lineRange)
        }
    }

    /// A slash command at the start of the prompt and chosen @-mentions, outside code, in the accent color.
    private func highlightTokens(_ storage: NSTextStorage, in range: NSRange) {
        let string = storage.string
        // Without anchoring bounds, `\A` matches only at the start of the text, not of the range.
        let matches = Self.command.matches(in: string, options: .withoutAnchoringBounds, range: range)
            + Self.mention.matches(in: string, range: range)
        for match in matches {
            let inCode = storage.attribute(.codeBlock, at: match.range.location, effectiveRange: nil) != nil
                || storage.attribute(.backgroundColor, at: match.range.location, effectiveRange: nil) != nil
            guard !inCode else { continue }
            let text = (string as NSString).substring(with: match.range)
            if text.hasPrefix("@"), MentionedPrompt.chosenPath(text.dropFirst(), in: mentions) == nil { continue }
            storage.addAttribute(.foregroundColor, value: MarkdownColors.accent, range: match.range)
        }
    }

    /// A complete fenced block: monospaced, its fences faint, and marked for the editor to draw it
    /// as one block across its width, with room around the text inside.
    private func styleBlock(_ storage: NSTextStorage, _ string: NSString, _ block: NSRange) {
        let opener = MarkdownFence.contentRange(string, string.lineRange(for: NSRange(location: block.location, length: 0)))
        let closer = MarkdownFence.contentRange(string, string.lineRange(for: NSRange(location: NSMaxRange(block) - 1, length: 0)))
        storage.addAttributes([
            .font: PlatformFont.monospacedSystemFont(ofSize: fontSize * 0.92, weight: .regular),
            .codeBlock: true,
        ], range: block)
        markup(storage, opener)
        markup(storage, closer)
        // The spacing before the first line and after the last leaves room for the block's edge.
        let spacing = Self.codeBlockPadding * 2
        for (range, before, after) in [(block, 0, 0), (opener, spacing, 0), (closer, 0, spacing)] {
            let style = NSMutableParagraphStyle()
            style.firstLineHeadIndent = spacing
            style.headIndent = spacing
            style.tailIndent = -spacing
            style.paragraphSpacingBefore = before
            style.paragraphSpacing = after
            storage.addAttribute(.paragraphStyle, value: style, range: range)
        }
    }

    /// The room between a code block's edge and its text.
    nonisolated static let codeBlockPadding: CGFloat = 5

    /// Room for the bar beside a quote, and as far in as the text of a code block.
    private static let quoteStyle: NSParagraphStyle = {
        let style = NSMutableParagraphStyle()
        style.firstLineHeadIndent = codeBlockPadding * 2
        style.headIndent = codeBlockPadding * 2
        style.tailIndent = -codeBlockPadding * 2
        return style
    }()

    /// `lineRange` includes the line's break.
    private func highlightLine(_ storage: NSTextStorage, _ nsString: NSString, _ lineRange: NSRange) {
        let string = nsString as String
        let line = MarkdownFence.contentRange(nsString, lineRange)
        var inline = line
        if let match = Self.heading.firstMatch(in: string, range: line) {
            addTrait(.bold, storage, line)
            markup(storage, match.range(at: 1))
            inline = NSRange(location: NSMaxRange(match.range), length: NSMaxRange(line) - NSMaxRange(match.range))
        } else if let match = Self.quote.firstMatch(in: string, range: line) {
            storage.addAttribute(.foregroundColor, value: MarkdownColors.secondary, range: line)
            storage.addAttributes([.quote: true, .paragraphStyle: Self.quoteStyle], range: lineRange)
            markup(storage, match.range(at: 1))
        } else if let match = Self.listItem.firstMatch(in: string, range: line) {
            storage.addAttribute(.foregroundColor, value: MarkdownColors.secondary, range: match.range(at: 1))
        }
        highlightInline(storage, string, inline)
    }

    private func highlightInline(_ storage: NSTextStorage, _ string: String, _ line: NSRange) {
        // Code spans first, since nothing inside one is Markdown.
        var code: [NSRange] = []
        for match in Self.codeSpan.matches(in: string, range: line) {
            code.append(match.range)
            styleCode(storage, match.range(at: 2))
            markup(storage, match.range(at: 1))
            markup(storage, match.range(at: 3))
        }
        func outsideCode(_ range: NSRange) -> Bool {
            !code.contains { NSIntersectionRange($0, range).length > 0 }
        }
        for match in Self.link.matches(in: string, range: line) where outsideCode(match.range) {
            storage.addAttribute(.foregroundColor, value: MarkdownColors.link, range: match.range(at: 1))
            let textEnd = NSMaxRange(match.range(at: 1))
            markup(storage, NSRange(location: match.range.location, length: 1))
            markup(storage, NSRange(location: textEnd, length: NSMaxRange(match.range) - textEnd))
        }
        let emphasis: [(NSRegularExpression, FontTrait)] = [
            (Self.strong, .bold), (Self.emphasis, .italic), (Self.underscoreEmphasis, .italic),
        ]
        for (pattern, trait) in emphasis {
            for match in pattern.matches(in: string, range: line) where outsideCode(match.range) {
                addTrait(trait, storage, match.range(at: 2))
                markup(storage, match.range(at: 1))
                markup(storage, match.range(at: 3))
            }
        }
        for match in Self.strikethrough.matches(in: string, range: line) where outsideCode(match.range) {
            storage.addAttribute(.strikethroughStyle, value: NSUnderlineStyle.single.rawValue, range: match.range(at: 2))
            markup(storage, match.range(at: 1))
            markup(storage, match.range(at: 3))
        }
    }

    private func styleCode(_ storage: NSTextStorage, _ range: NSRange) {
        guard range.length > 0 else { return }
        storage.addAttributes([
            .font: PlatformFont.monospacedSystemFont(ofSize: fontSize * 0.92, weight: .regular),
            .backgroundColor: MarkdownColors.blockFill,
        ], range: range)
    }

    private func markup(_ storage: NSTextStorage, _ range: NSRange) {
        guard range.location != NSNotFound, range.length > 0 else { return }
        storage.addAttribute(.foregroundColor, value: MarkdownColors.markup, range: range)
    }

    private enum FontTrait {
        case bold, italic
    }

    /// Adds bold or italic to whatever fonts the range already has, so the two combine.
    private func addTrait(_ trait: FontTrait, _ storage: NSTextStorage, _ range: NSRange) {
        storage.enumerateAttribute(.font, in: range) { value, part, _ in
            guard let font = value as? PlatformFont else { return }
            #if os(macOS)
            let converted = NSFontManager.shared.convert(font, toHaveTrait: trait == .bold ? .boldFontMask : .italicFontMask)
            #else
            let traits = font.fontDescriptor.symbolicTraits.union(trait == .bold ? .traitBold : .traitItalic)
            let converted = font.fontDescriptor.withSymbolicTraits(traits).map { UIFont(descriptor: $0, size: 0) } ?? font
            #endif
            storage.addAttribute(.font, value: converted, range: part)
        }
    }

    // swiftlint:disable force_try
    private static let heading = try! NSRegularExpression(pattern: "^ {0,3}(#{1,6})(?:[ \\t]|$)")
    private static let quote = try! NSRegularExpression(pattern: "^ {0,3}(>(?: ?>)*)")
    private static let listItem = try! NSRegularExpression(pattern: "^\\s*([-*+]|\\d{1,9}[.)])[ \\t]")
    private static let codeSpan = try! NSRegularExpression(pattern: "(?<!`)(`+)(?!`)(.+?)(?<!`)(\\1)(?!`)")
    private static let link = try! NSRegularExpression(pattern: "\\[([^\\]\\n]+)\\]\\(([^)\\s]+)\\)")
    private static let strong = try! NSRegularExpression(pattern: "(\\*\\*|__)(?=\\S)(.+?)(?<=\\S)(\\1)")
    private static let emphasis = try! NSRegularExpression(pattern: "(?<![*\\w])(\\*)(?![*\\s])(.+?)(?<![*\\s])(\\*)(?![*\\w])")
    private static let underscoreEmphasis = try! NSRegularExpression(pattern: "(?<![_\\w])(_)(?![_\\s])(.+?)(?<![_\\s])(_)(?![_\\w])")
    private static let command = try! NSRegularExpression(pattern: "\\A/[^\\s]+")
    private static let mention = try! NSRegularExpression(pattern: "(?<!\\S)@[^\\s]+")
    private static let strikethrough = try! NSRegularExpression(pattern: "(~~)(?=\\S)(.+?)(?<=\\S)(~~)")
    // swiftlint:enable force_try
}

/// The highlighter's colors, all semantic ones, under each platform's names.
nonisolated enum MarkdownColors {
    #if os(macOS)
    static var text: NSColor { .labelColor }
    static var secondary: NSColor { .secondaryLabelColor }
    static var markup: NSColor { .tertiaryLabelColor }
    static var accent: NSColor { .controlAccentColor }
    static var link: NSColor { .linkColor }
    static var blockFill: NSColor { .quaternarySystemFill }
    static var codeStroke: NSColor { .separatorColor }
    #else
    static var text: UIColor { .label }
    static var secondary: UIColor { .secondaryLabel }
    static var markup: UIColor { .tertiaryLabel }
    static var accent: UIColor { .tintColor }
    static var link: UIColor { .link }
    static var blockFill: UIColor { .quaternarySystemFill }
    static var codeStroke: UIColor { .separator }
    #endif
}
