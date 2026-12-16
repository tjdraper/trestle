import Foundation
import Observation
import TrestleKit

/// The list above the box while a slash command or an @-mention is typed: what it shows, which
/// row is selected, and the files chosen from it, which send as links.
@MainActor
@Observable
final class PromptCompleter {
    #if os(macOS)
    let proxy = EditorProxy()
    #endif
    var caret = 0
    var selected = 0
    private(set) var files: [ProjectFile] = []
    /// The project paths chosen from the list.
    private(set) var mentions: Set<String> = []
    /// Where the list was dismissed with Escape, so it stays closed for that command or mention.
    private var dismissedAt: Int?

    func trigger(in text: String) -> CompletionTrigger? {
        guard let trigger = CompletionTrigger(text: text, caret: caret), trigger.range.location != dismissedAt else { return nil }
        return trigger
    }

    /// What the list shows, or nil when it's closed.
    func items(in text: String, commands: [SessionCommand]) -> [CompletionItem]? {
        guard let trigger = trigger(in: text) else { return nil }
        let items = switch trigger.kind {
        case .command: CompletionItem.commands(commands, matching: trigger.query)
        case .mention: files.map(CompletionItem.file)
        }
        return items.isEmpty ? nil : items
    }

    func triggerChanged(_ trigger: CompletionTrigger?) {
        selected = 0
        if trigger == nil { dismissedAt = nil }
    }

    #if os(macOS)
    /// Handles a key while the list shows, answering whether it did.
    func handle(_ key: MarkdownEditor.Key, in items: [CompletionItem], text: String) -> Bool {
        switch key {
        case .upArrow:
            selected = (selected - 1 + items.count) % items.count
        case .downArrow:
            selected = (selected + 1) % items.count
        case .send, .tab:
            complete(items[min(selected, items.count - 1)], in: text)
        case .escape:
            dismissedAt = trigger(in: text)?.range.location
        case .optionReturn, .rightArrow:
            return false
        }
        return true
    }
    #endif

    func complete(_ item: CompletionItem, in text: String) {
        guard let trigger = trigger(in: text) else { return }
        if case .file(let file) = item { mentions.insert(file.path) }
        #if os(macOS)
        proxy.replace(trigger.range, with: item.replacement)
        #endif
    }

    /// Searches the folder for what follows the `@`, waiting a moment first, since each keystroke
    /// searches again.
    func searchFiles(for trigger: CompletionTrigger?, in folder: String?, on connection: RunnerConnection?) async {
        guard let trigger, trigger.kind == .mention, let folder, let connection else {
            files = []
            return
        }
        try? await Task.sleep(for: .milliseconds(60))
        guard !Task.isCancelled, let found = try? await connection.searchFiles(in: folder, matching: trigger.query) else { return }
        files = found
        selected = 0
    }

    /// What a completed command takes after it, in gray until something's typed there.
    static func commandHint(in text: String, commands: [SessionCommand]) -> String? {
        guard text.hasPrefix("/"), text.hasSuffix(" "), text.filter({ $0 == " " || $0 == "\n" }).count == 1 else { return nil }
        let name = text.dropFirst().dropLast()
        return commands.first { $0.name == name }?.input?.hint
    }

    func sent() {
        mentions = []
    }
}
