#if os(macOS)
import AppKit
import SwiftUI

/// The composer's text: an `NSTextView`, so macOS's spelling, substitutions, and dictation work as
/// in any text field, with the prompt's Markdown highlighted as it's typed. It grows with its text
/// from `minLines` up to `maxLines`, then scrolls.
struct MarkdownEditor: NSViewRepresentable {
    /// A key the composer may handle before the editor does.
    enum Key {
        /// Return with no modifier, outside a code block.
        case send
        /// Option-Return. Unhandled, it adds a line.
        case optionReturn
        case escape
        case upArrow, downArrow, rightArrow, tab
    }

    /// The prompt being typed, read and set here rather than through a binding, since SwiftUI
    /// compares a view's inputs on every keystroke, and a long prompt is slow to compare.
    let prompt: PromptDraft
    let fontSize: CGFloat
    var mentions: Set<String> = []
    var isEditable = true
    var minLines = 1
    var maxLines = 12
    /// Lets the composer edit the text where the person is typing, such as to complete a command.
    var proxy: EditorProxy?
    /// The insertion point's location, in UTF-16 units, after each edit or move.
    var onCaret: ((Int) -> Void)?
    /// Takes files and images pasted or dropped into the text, which would otherwise go in as paths,
    /// and a long paste of text.
    var onAttach: (([PromptAttachment]) -> Void)?
    /// Answers whether the composer handled the key, so the editor leaves it alone.
    var onKey: (Key) -> Bool = { _ in false }

    func makeCoordinator() -> Coordinator { Coordinator(self) }

    func makeNSView(context: Context) -> NSScrollView {
        let textView = ComposerTextView(usingTextLayoutManager: false)
        textView.delegate = context.coordinator
        textView.isRichText = false
        textView.importsGraphics = false
        textView.allowsUndo = true
        // Each key typed in a long text would otherwise lay out all the text after it again.
        textView.layoutManager?.allowsNonContiguousLayout = true
        textView.drawsBackground = false
        textView.textContainerInset = .zero
        textView.textContainer?.lineFragmentPadding = 0
        textView.textContainer?.widthTracksTextView = true
        textView.minSize = .zero
        textView.maxSize = NSSize(width: CGFloat.greatestFiniteMagnitude, height: .greatestFiniteMagnitude)
        textView.isVerticallyResizable = true
        textView.isHorizontallyResizable = false
        textView.autoresizingMask = [.width]
        textView.string = prompt.text
        context.coordinator.typed = prompt.text
        context.coordinator.attach(textView)
        proxy?.textView = textView
        context.coordinator.apply(fontSize: fontSize)

        let scrollView = NSScrollView()
        scrollView.documentView = textView
        scrollView.drawsBackground = false
        scrollView.hasVerticalScroller = true
        scrollView.autohidesScrollers = true
        scrollView.borderType = .noBorder
        return scrollView
    }

    func updateNSView(_: NSScrollView, context: Context) {
        let coordinator = context.coordinator
        coordinator.parent = self
        guard let textView = coordinator.textView else { return }
        textView.isEditable = isEditable
        if coordinator.fontSize != fontSize { coordinator.apply(fontSize: fontSize) }
        coordinator.apply(mentions: mentions)
        textView.onAttach = onAttach
        // Typing already set the binding. Only a change from outside, such as clearing it after a
        // send, replaces the text, and never in the middle of composing a character. Comparing with
        // what typing set is quick, being the same string, where comparing with the text view's
        // copy would go character by character.
        let text = prompt.text
        if text != coordinator.typed, !textView.hasMarkedText() {
            coordinator.replaceText(text)
        }
    }

    func sizeThatFits(_ proposal: ProposedViewSize, nsView: NSScrollView, context: Context) -> CGSize? {
        // SwiftUI also asks for the size at an unlimited width, where the editor takes what it's given.
        let proposed = proposal.width.flatMap { $0.isFinite ? $0 : nil }
        let width = proposed ?? (nsView.frame.width > 0 ? nsView.frame.width : 400)
        let height = context.coordinator.measure(width: width, lines: minLines ... maxLines)
        return CGSize(width: width, height: height)
    }

    @MainActor
    final class Coordinator: NSObject, NSTextViewDelegate, NSTextStorageDelegate {
        var parent: MarkdownEditor
        weak var textView: ComposerTextView?
        private(set) var fontSize: CGFloat = 0
        private var highlighter = MarkdownHighlighter(fontSize: 13)
        private var edits = TextEdits()
        /// The text as typing last set it.
        var typed = ""
        /// Lays the text out at the widths SwiftUI asks about, without resizing the text view.
        private let measuringLayout = NSLayoutManager()
        private let measuringContainer = NSTextContainer()

        init(_ parent: MarkdownEditor) {
            self.parent = parent
        }

        func attach(_ textView: ComposerTextView) {
            self.textView = textView
            measuringContainer.lineFragmentPadding = 0
            measuringLayout.addTextContainer(measuringContainer)
            textView.textStorage?.addLayoutManager(measuringLayout)
            textView.textStorage?.delegate = self
        }

        func measure(width: CGFloat, lines: ClosedRange<Int>) -> CGFloat {
            measuringContainer.size = NSSize(width: width, height: .greatestFiniteMagnitude)
            let lineHeight = measuringLayout.defaultLineHeight(for: highlighter.baseFont)
            // Only as far as the tallest the editor grows, since a long text scrolls past that.
            let tallest = NSRect(x: 0, y: 0, width: width, height: lineHeight * CGFloat(lines.upperBound + 1))
            measuringLayout.ensureLayout(forBoundingRect: tallest, in: measuringContainer)
            let least = lineHeight * CGFloat(lines.lowerBound)
            let used = max(measuringLayout.usedRect(for: measuringContainer).height, least)
            return ceil(min(used, lineHeight * CGFloat(lines.upperBound)))
        }

        func apply(mentions: Set<String>) {
            guard highlighter.mentions != mentions, let textView, let storage = textView.textStorage else { return }
            highlighter.mentions = mentions
            highlighter.highlight(storage)
            textView.needsDisplay = true
        }

        func apply(fontSize: CGFloat) {
            self.fontSize = fontSize
            highlighter.fontSize = fontSize
            guard let textView, let storage = textView.textStorage else { return }
            textView.font = highlighter.baseFont
            textView.typingAttributes = highlighter.baseAttributes
            // The text view otherwise shrinks to its text, and a click on the empty lines below
            // lands outside it and leaves the box unfocused.
            let lineHeight = measuringLayout.defaultLineHeight(for: highlighter.baseFont)
            textView.minSize = NSSize(width: 0, height: ceil(lineHeight * CGFloat(parent.minLines)))
            highlighter.highlight(storage)
            textView.needsDisplay = true
            textView.scrollRangeToVisible(textView.selectedRange())
        }

        // Attributes change after the text does, outside the edit, so highlighting leaves undo and
        // the insertion point as they were.
        func textDidChange(_: Notification) {
            guard let textView, let storage = textView.textStorage else { return }
            highlighter.highlight(storage, around: edits.take())
            // Otherwise an empty line after a quote starts as far in as the quote.
            textView.typingAttributes = highlighter.baseAttributes
            // A paste scrolls to the insertion point next, which is only estimated until it's laid out.
            textView.layOutText()
            // A code block's background spans more than the edit, so the whole editor redraws.
            textView.needsDisplay = true
            typed = textView.string
            parent.prompt.text = typed
        }

        nonisolated func textStorage(
            _: NSTextStorage, didProcessEditing mask: NSTextStorageEditActions, range: NSRange, changeInLength _: Int
        ) {
            guard mask.contains(.editedCharacters) else { return }
            MainActor.assumeIsolated { edits.add(range) }
        }

        func textViewDidChangeSelection(_: Notification) {
            guard let textView else { return }
            // Replacing the text from `updateNSView` moves the selection while SwiftUI updates.
            let location = textView.selectedRange().location, onCaret = parent.onCaret
            Task { onCaret?(location) }
        }

        func replaceText(_ text: String) {
            guard let textView, let storage = textView.textStorage else { return }
            typed = text
            textView.string = text
            _ = edits.take()
            highlighter.highlight(storage)
            textView.needsDisplay = true
            textView.setSelectedRange(NSRange(location: (text as NSString).length, length: 0))
        }

        func textView(_ textView: NSTextView, doCommandBy selector: Selector) -> Bool {
            let modifiers = NSApp.currentEvent?.modifierFlags.intersection(.deviceIndependentFlagsMask) ?? []
            // The selection's own report waits a moment, and a key typed right after an edit can't.
            parent.onCaret?(textView.selectedRange().location)
            switch selector {
            case #selector(NSResponder.insertNewline(_:)):
                if modifiers.contains(.shift) || MarkdownFence.isInFence(textView.string, at: textView.selectedRange().location) {
                    return false
                }
                if modifiers.contains(.option) { return insertLineUnlessHandled(.optionReturn, in: textView) }
                _ = parent.onKey(.send)
                return true
            case #selector(NSResponder.insertNewlineIgnoringFieldEditor(_:)):
                return insertLineUnlessHandled(.optionReturn, in: textView)
            case #selector(NSResponder.cancelOperation(_:)):
                return parent.onKey(.escape)
            case #selector(NSResponder.moveUp(_:)):
                return parent.onKey(.upArrow)
            case #selector(NSResponder.moveDown(_:)):
                return parent.onKey(.downArrow)
            case #selector(NSResponder.moveRight(_:)):
                return parent.onKey(.rightArrow)
            case #selector(NSResponder.insertTab(_:)):
                return parent.onKey(.tab)
            default:
                return false
            }
        }

        private func insertLineUnlessHandled(_ key: Key, in textView: NSTextView) -> Bool {
            if !parent.onKey(key) { textView.insertNewlineIgnoringFieldEditor(nil) }
            return true
        }
    }
}

/// The composer's way into the editor, for edits that start outside the text, such as completing
/// a command or a mention.
@MainActor
final class EditorProxy {
    weak var textView: NSTextView?

    /// Replaces `range` as if typed, so Undo takes it back, and leaves the insertion point after it.
    func replace(_ range: NSRange, with replacement: String) {
        guard let textView else { return }
        textView.window?.makeFirstResponder(textView)
        textView.insertText(replacement, replacementRange: range)
    }

    /// Puts `text` in place of the selection, as it is, so Undo takes it back. Not as if typed,
    /// which would curl the quotes around a dropped path.
    func insert(_ text: String) {
        guard let textView else { return }
        let range = textView.selectedRange()
        textView.window?.makeFirstResponder(textView)
        guard textView.shouldChangeText(in: range, replacementString: text) else { return }
        textView.textStorage?.replaceCharacters(in: range, with: text)
        textView.didChangeText()
        textView.setSelectedRange(NSRange(location: range.location + (text as NSString).length, length: 0))
        textView.scrollRangeToVisible(textView.selectedRange())
    }

    /// A formatting button's edit, made as typing would be, so Undo takes it back.
    func format(_ style: MarkdownStyle) {
        guard let textView else { return }
        let edit = MarkdownFormatting.edit(style, in: textView.string, selection: textView.selectedRange())
        replace(edit.range, with: edit.replacement)
        textView.setSelectedRange(edit.selection)
    }
}

/// Takes the keyboard when its window first shows it, as the prompt field did.
final class ComposerTextView: NSTextView {
    private var hasFocused = false
    var onAttach: (([PromptAttachment]) -> Void)?

    override func paste(_ sender: Any?) {
        guard let onAttach else { return super.paste(sender) }
        if let found = PromptAttachment.reading(.general) {
            onAttach(found)
        } else if let text = NSPasteboard.general.string(forType: .string), let long = PromptAttachment.longPaste(text) {
            onAttach([long])
        } else {
            super.paste(sender)
        }
    }

    /// A text view that takes no graphics leaves Paste off for a copied image.
    override func validateUserInterfaceItem(_ item: any NSValidatedUserInterfaceItem) -> Bool {
        if item.action == #selector(paste(_:)), onAttach != nil, PromptAttachment.canRead(.general) { return true }
        return super.validateUserInterfaceItem(item)
    }

    /// Only text drops on the text, so files go to the tab, which offers to attach them or put in
    /// their paths. A Finder drag also carries the file as a URL, which the text view would insert.
    override var acceptableDragTypes: [NSPasteboard.PasteboardType] {
        super.acceptableDragTypes.filter(Self.textTypes.contains)
    }

    private static let textTypes: Set<NSPasteboard.PasteboardType> = [.string, NSPasteboard.PasteboardType("NSStringPboardType")]

    /// Smart quotes and dashes follow the person's settings, except in code, where a curly quote
    /// would change the code the agent receives.
    override func handleTextCheckingResults(
        _ results: [NSTextCheckingResult], forRange range: NSRange, types checkingTypes: NSTextCheckingTypes,
        options: [NSSpellChecker.OptionKey: Any] = [:], orthography: NSOrthography, wordCount: Int
    ) {
        // The results' ranges count from the start of the range checked, not of the text.
        let fences = MarkdownFence.all(in: string as NSString)
        let kept = results.filter { result in
            guard result.resultType == .quote || result.resultType == .dash else { return true }
            return !MarkdownFence.isInCode(string, at: range.location + result.range.location, fences: fences)
        }
        super.handleTextCheckingResults(
            kept, forRange: range, types: checkingTypes, options: options, orthography: orthography, wordCount: wordCount
        )
    }

    func layOutText() {
        guard let layoutManager, let textContainer else { return }
        layoutManager.ensureLayout(for: textContainer)
    }

    /// Drawing a code block lays all of it out. If that makes the text view taller while it draws,
    /// the part it grew by stays blank, so the layout has to be finished first.
    override func viewWillDraw() {
        layOutText()
        super.viewWillDraw()
    }

    override func drawBackground(in rect: NSRect) {
        super.drawBackground(in: rect)
        guard let layoutManager, let textContainer, let textStorage else { return }
        let origin = textContainerOrigin
        let shown = layoutManager.characterRange(
            forGlyphRange: layoutManager.glyphRange(
                forBoundingRect: rect.offsetBy(dx: -origin.x, dy: -origin.y).insetBy(dx: 0, dy: -MarkdownHighlighter.codeBlockPadding),
                in: textContainer
            ),
            actualGlyphRange: nil
        )
        MarkdownBackground(storage: textStorage, layoutManager: layoutManager, container: textContainer, origin: origin)
            .draw(in: shown)
    }

    override func viewDidMoveToWindow() {
        super.viewDidMoveToWindow()
        guard let window, !hasFocused else { return }
        hasFocused = true
        window.makeFirstResponder(self)
    }
}
#endif
