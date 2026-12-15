import Foundation
import TrestleKit

/// What the person is completing at the insertion point: a slash command at the start of the
/// prompt, or an @-mention of a project file after a space or at the start of a line.
struct CompletionTrigger: Equatable {
    enum Kind: Equatable {
        case command, mention
    }

    let kind: Kind
    /// The `/` or `@` and what follows it up to the insertion point, in UTF-16 units.
    let range: NSRange
    /// What follows the `/` or `@`.
    let query: String

    init?(text: String, caret: Int) {
        let string = text as NSString
        guard caret > 0, caret <= string.length else { return nil }
        var start = caret
        while start > 0, !Self.isSpace(string.character(at: start - 1)) { start -= 1 }
        let word = string.substring(with: NSRange(location: start, length: caret - start))
        if word.hasPrefix("/"), start == 0 {
            kind = .command
        } else if word.hasPrefix("@") {
            kind = .mention
        } else {
            return nil
        }
        range = NSRange(location: start, length: caret - start)
        query = String(word.dropFirst())
    }

    private static func isSpace(_ unit: unichar) -> Bool {
        guard let scalar = Unicode.Scalar(unit) else { return false }
        return CharacterSet.whitespacesAndNewlines.contains(scalar)
    }
}

/// One choice in the list above the box.
enum CompletionItem: Identifiable, Equatable {
    case command(SessionCommand)
    case file(ProjectFile)

    var id: String {
        switch self {
        case .command(let command): "/" + command.name
        case .file(let file): "@" + file.path
        }
    }

    /// The text that replaces the trigger. A folder leaves the list open to go on into it.
    var replacement: String {
        switch self {
        case .command(let command): "/\(command.name) "
        case .file(let file): file.folder ? "@\(file.path)/" : "@\(file.path) "
        }
    }

    /// The session's commands whose names hold the query, those starting with it first.
    static func commands(_ commands: [SessionCommand], matching query: String) -> [CompletionItem] {
        let query = query.lowercased()
        let matching = commands.filter { query.isEmpty || $0.name.lowercased().contains(query) }
        let (starting, rest) = matching.reduce(into: ([SessionCommand](), [SessionCommand]())) { parts, command in
            if command.name.lowercased().hasPrefix(query) { parts.0.append(command) } else { parts.1.append(command) }
        }
        return (starting + rest).map(CompletionItem.command)
    }
}

/// The prompt as ACP content: each @-mention chosen from the list becomes a link to the file
/// between the text around it, which the Claude adapter passes to Claude as its own @-mention.
enum MentionedPrompt {
    static func blocks(_ text: String, mentions: Set<String>, folder: String) -> [PromptBlock] {
        guard !mentions.isEmpty, !folder.isEmpty else { return [.text(text)] }
        var blocks: [PromptBlock] = []
        var pending = ""
        var rest = Substring(text)
        while let sign = rest.firstIndex(of: "@") {
            let before = rest[..<sign]
            let atStart = sign == text.startIndex || text[text.index(before: sign)].isWhitespace
            let token = rest[rest.index(after: sign)...].prefix { !$0.isWhitespace }
            pending += before
            if atStart, let path = chosenPath(token, in: mentions) {
                if !pending.isEmpty { blocks.append(.text(pending)) }
                pending = ""
                let url = URL(fileURLWithPath: folder).appendingPathComponent(path)
                blocks.append(.resourceLink(uri: url.absoluteString, name: path))
            } else {
                pending += "@" + token
            }
            rest = rest[token.endIndex...]
        }
        pending += rest
        if !pending.isEmpty { blocks.append(.text(pending)) }
        return blocks
    }

    /// The chosen path an @-mention's text names, if any. A folder's mention may end in `/`.
    static func chosenPath(_ token: Substring, in mentions: Set<String>) -> String? {
        let path = String(token.hasSuffix("/") && token.count > 1 ? token.dropLast() : token)
        return mentions.contains(path) ? path : nil
    }
}
