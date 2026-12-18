#if os(iOS)
import GameController
import SwiftUI
import UIKit

/// The composer's text on iPad and iPhone: a `UITextView`, so the system's keyboard, dictation,
/// autocorrection, and text selection work as in any text field, with the prompt's Markdown
/// highlighted as it's typed. It grows with its text from `minLines` up to `maxLines`, then
/// scrolls.
///
/// With a hardware keyboard, Return sends and Shift-Return adds a line, as on the Mac. The
/// software keyboard's Return adds a line, and the send button sends.
struct MarkdownEditor: UIViewRepresentable {
    /// A key from a hardware keyboard the composer may handle before the editor does.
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
    /// Takes an image pasted into the text, which would otherwise not paste at all, and a long paste
    /// of text.
    var onAttach: (([PromptAttachment]) -> Void)?
    /// Answers whether the composer handled the key, so the editor leaves it alone.
    var onKey: (Key) -> Bool = { _ in false }

    func makeCoordinator() -> Coordinator { Coordinator(self) }

    func makeUIView(context: Context) -> ComposerTextView {
        // TextKit 1, built by hand, so the layout manager can draw code blocks behind the text.
        let storage = NSTextStorage()
        let layoutManager = CodeBlockLayoutManager()
        storage.addLayoutManager(layoutManager)
        let container = NSTextContainer(size: CGSize(width: 0, height: CGFloat.greatestFiniteMagnitude))
        container.widthTracksTextView = true
        container.lineFragmentPadding = 0
        layoutManager.addTextContainer(container)

        let textView = ComposerTextView(frame: .zero, textContainer: container)
        textView.takeOnlyTextDrops()
        textView.delegate = context.coordinator
        textView.backgroundColor = .clear
        textView.textContainerInset = .zero
        textView.alwaysBounceVertical = false
        textView.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)
        textView.text = prompt.text
        context.coordinator.typed = prompt.text
        textView.addKeyboardDismissButton()
        context.coordinator.attach(textView)
        proxy?.textView = textView
        context.coordinator.apply(fontSize: fontSize)
        return textView
    }

    func updateUIView(_ textView: ComposerTextView, context: Context) {
        let coordinator = context.coordinator
        coordinator.parent = self
        textView.isEditable = isEditable
        textView.onAttach = onAttach
        textView.onKey = onKey
        if coordinator.fontSize != fontSize { coordinator.apply(fontSize: fontSize) }
        coordinator.apply(mentions: mentions)
        // Typing already set the binding. Only a change from outside, such as clearing it after a
        // send, replaces the text, and never in the middle of composing a character.
        let text = prompt.text
        if text != coordinator.typed, textView.markedTextRange == nil {
            coordinator.replaceText(text)
        }
    }

    /// As tall as the text, from `minLines` up to `maxLines` and the composer's height limit, or
    /// all the height it's offered while the iPhone's composer fills the screen. The text view
    /// scrolls the rest.
    func sizeThatFits(_ proposal: ProposedViewSize, uiView: ComposerTextView, context: Context) -> CGSize? {
        let proposed = proposal.width.flatMap { $0.isFinite ? $0 : nil }
        let width = proposed ?? (uiView.bounds.width > 0 ? uiView.bounds.width : 400)
        let environment = context.environment
        if environment.composerFillsHeight, let offered = proposal.height, offered.isFinite {
            return CGSize(width: width, height: offered)
        }
        let lines = context.coordinator.measure(width: width, lines: minLines ... maxLines)
        return CGSize(width: width, height: min(lines, environment.composerTextMaxHeight ?? .infinity))
    }

    @MainActor
    final class Coordinator: NSObject, UITextViewDelegate, NSTextStorageDelegate {
        var parent: MarkdownEditor
        weak var textView: ComposerTextView?
        private(set) var fontSize: CGFloat = 0
        private var highlighter = MarkdownHighlighter(fontSize: 17)
        private var edits = TextEdits()
        /// The text as typing last set it, quick to compare with the binding, being the same string.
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
            textView.textStorage.addLayoutManager(measuringLayout)
            textView.textStorage.delegate = self
        }

        func measure(width: CGFloat, lines: ClosedRange<Int>) -> CGFloat {
            measuringContainer.size = CGSize(width: width, height: .greatestFiniteMagnitude)
            let lineHeight = highlighter.baseFont.lineHeight
            // Only as far as the tallest the editor grows, since a long text scrolls past that.
            let tallest = CGRect(x: 0, y: 0, width: width, height: lineHeight * CGFloat(lines.upperBound + 1))
            measuringLayout.ensureLayout(forBoundingRect: tallest, in: measuringContainer)
            let least = lineHeight * CGFloat(lines.lowerBound)
            let used = max(measuringLayout.usedRect(for: measuringContainer).height, least)
            return ceil(min(used, lineHeight * CGFloat(lines.upperBound)))
        }

        func apply(mentions: Set<String>) {
            guard highlighter.mentions != mentions, let textView else { return }
            highlighter.mentions = mentions
            highlight(textView, all: true)
        }

        func apply(fontSize: CGFloat) {
            self.fontSize = fontSize
            highlighter.fontSize = fontSize
            guard let textView else { return }
            textView.font = highlighter.baseFont
            highlight(textView, all: true)
        }

        /// Attributes change after the text does, outside the edit, so highlighting leaves undo and
        /// the insertion point as they were.
        private func highlight(_ textView: ComposerTextView, all: Bool = false) {
            // Changing attributes while a character is being composed ends the composing. The edits
            // add up until it ends.
            guard textView.markedTextRange == nil else { return }
            let selection = textView.selectedRange
            let edited = edits.take()
            if all {
                highlighter.highlight(textView.textStorage)
            } else {
                highlighter.highlight(textView.textStorage, around: edited)
            }
            textView.typingAttributes = highlighter.baseAttributes
            textView.selectedRange = selection
            // A code block's background spans more than the edit.
            textView.setNeedsDisplay()
        }

        func textViewDidChange(_ textView: UITextView) {
            guard let textView = textView as? ComposerTextView else { return }
            highlight(textView)
            typed = textView.text
            parent.prompt.text = typed
        }

        nonisolated func textStorage(
            _: NSTextStorage, didProcessEditing mask: NSTextStorage.EditActions, range: NSRange, changeInLength _: Int
        ) {
            guard mask.contains(.editedCharacters) else { return }
            MainActor.assumeIsolated { edits.add(range) }
        }

        func textViewDidChangeSelection(_ textView: UITextView) {
            // Replacing the text from `updateUIView` moves the selection while SwiftUI updates.
            let location = textView.selectedRange.location, onCaret = parent.onCaret
            Task { onCaret?(location) }
        }

        /// Smart quotes and dashes follow the person's settings, except in code, where a curly
        /// quote would change the code the agent receives.
        func textView(_ textView: UITextView, shouldChangeTextIn range: NSRange, replacementText text: String) -> Bool {
            guard let straight = Self.straightened[text], MarkdownFence.isInCode(textView.text, at: range.location),
                  let start = textView.position(from: textView.beginningOfDocument, offset: range.location),
                  let end = textView.position(from: start, offset: range.length),
                  let textRange = textView.textRange(from: start, to: end) else { return true }
            textView.replace(textRange, withText: straight)
            return false
        }

        private static let straightened = ["“": "\"", "”": "\"", "‘": "'", "’": "'", "—": "--", "–": "-"]

        func replaceText(_ text: String) {
            guard let textView else { return }
            typed = text
            textView.text = text
            highlight(textView, all: true)
            textView.selectedRange = NSRange(location: (text as NSString).length, length: 0)
        }
    }
}

extension View {
    /// Calls `action` when the person puts the keyboard away, such as by swiping down the transcript.
    /// The editor also loses it to something shown over the screen, such as the photo picker, which
    /// comes back to it.
    func onKeyboardPutAway(from proxy: EditorProxy, perform action: @escaping () -> Void) -> some View {
        onReceive(NotificationCenter.default.publisher(for: UITextView.textDidEndEditingNotification)) { note in
            guard let textView = note.object as? UITextView, textView === proxy.textView,
                  let root = textView.window?.rootViewController, root.presentedViewController == nil else { return }
            action()
        }
    }
}

/// The composer's way into the editor, for edits that start outside the text, such as completing
/// a command or a mention.
@MainActor
final class EditorProxy {
    weak var textView: UITextView?

    /// Replaces `range` as if typed, so Undo takes it back, and leaves the insertion point after it.
    func replace(_ range: NSRange, with replacement: String) {
        guard let textView,
              let start = textView.position(from: textView.beginningOfDocument, offset: range.location),
              let end = textView.position(from: start, offset: range.length),
              let textRange = textView.textRange(from: start, to: end) else { return }
        textView.becomeFirstResponder()
        textView.replace(textRange, withText: replacement)
        textView.delegate?.textViewDidChange?(textView)
    }

    /// Puts `text` in place of the selection, as if typed.
    func insert(_ text: String) {
        guard let textView else { return }
        replace(textView.selectedRange, with: text)
    }

    /// A formatting button's edit, made as typing would be, so Undo takes it back.
    func format(_ style: MarkdownStyle) {
        guard let textView else { return }
        let edit = MarkdownFormatting.edit(style, in: textView.text, selection: textView.selectedRange)
        replace(edit.range, with: edit.replacement)
        textView.selectedRange = edit.selection
    }
}

/// Takes a hardware keyboard's keys for the composer before the text does, pastes an image as an
/// attachment, and takes the keyboard when it first shows, but only when the iPad has a hardware
/// keyboard, since the software one would cover the transcript.
final class ComposerTextView: UITextView {
    var onAttach: (([PromptAttachment]) -> Void)?
    var onKey: (MarkdownEditor.Key) -> Bool = { _ in false }
    private var hasFocused = false
    /// Presses the composer handled, whose ends the text mustn't see either.
    private var handled: Set<UIPress> = []
    let textDrops = ComposerTextDrops()

    /// A floating keyboard, and one with a hardware keyboard attached, has no key to put it away,
    /// so the bar above the keys gets one.
    func addKeyboardDismissButton() {
        let dismiss = UIBarButtonItem(
            title: "Hide Keyboard", image: UIImage(systemName: "keyboard.chevron.compact.down"),
            primaryAction: UIAction { [weak self] _ in self?.resignFirstResponder() }
        )
        inputAssistantItem.trailingBarButtonGroups += [UIBarButtonItemGroup(barButtonItems: [dismiss], representativeItem: nil)]
    }

    override func didMoveToWindow() {
        super.didMoveToWindow()
        guard window != nil, !hasFocused, GCKeyboard.coalesced != nil else { return }
        hasFocused = true
        becomeFirstResponder()
    }

    override func pressesBegan(_ presses: Set<UIPress>, with event: UIPressesEvent?) {
        guard presses.count == 1, let press = presses.first, let key = press.key, handle(key) else {
            return super.pressesBegan(presses, with: event)
        }
        handled.insert(press)
    }

    override func pressesEnded(_ presses: Set<UIPress>, with event: UIPressesEvent?) {
        let unhandled = presses.subtracting(handled)
        handled.subtract(presses)
        if !unhandled.isEmpty { super.pressesEnded(unhandled, with: event) }
    }

    override func pressesCancelled(_ presses: Set<UIPress>, with event: UIPressesEvent?) {
        let unhandled = presses.subtracting(handled)
        handled.subtract(presses)
        if !unhandled.isEmpty { super.pressesCancelled(unhandled, with: event) }
    }

    private func handle(_ key: UIKey) -> Bool {
        // Return finishes a character being composed, such as in Japanese.
        guard markedTextRange == nil else { return false }
        let modifiers = key.modifierFlags.intersection([.shift, .alternate, .command, .control])
        switch key.keyCode {
        case .keyboardReturnOrEnter:
            return handleReturn(modifiers)
        case .keyboardEscape:
            return onKey(.escape)
        case .keyboardUpArrow where modifiers.isEmpty:
            return onKey(.upArrow)
        case .keyboardDownArrow where modifiers.isEmpty:
            return onKey(.downArrow)
        case .keyboardRightArrow where modifiers.isEmpty:
            return onKey(.rightArrow)
        case .keyboardTab where modifiers.isEmpty:
            return onKey(.tab)
        default:
            return false
        }
    }

    private func handleReturn(_ modifiers: UIKeyModifierFlags) -> Bool {
        if modifiers.contains(.shift) || MarkdownFence.isInFence(text, at: selectedRange.location) { return false }
        if modifiers == .alternate {
            if !onKey(.optionReturn) { insertText("\n") }
            return true
        }
        guard modifiers.isEmpty else { return false }
        _ = onKey(.send)
        return true
    }

    override func paste(_ sender: Any?) {
        let pasteboard = UIPasteboard.general
        guard let onAttach else { return super.paste(sender) }
        if !Self.hasText(besidesImageAddress: pasteboard), let png = pasteboard.image?.pngData() {
            onAttach([PromptAttachment(pastedPNG: png)])
        } else if let text = pasteboard.string, let long = PromptAttachment.longPaste(text) {
            onAttach([long])
        } else {
            super.paste(sender)
        }
    }

    /// An image copied from a web page, such as the transcript, carries its address as text beside
    /// it, which isn't what a person copying the image means to paste.
    private static func hasText(besidesImageAddress pasteboard: UIPasteboard) -> Bool {
        guard pasteboard.hasStrings else { return false }
        return (pasteboard.strings ?? []).contains { string in
            let trimmed = string.trimmingCharacters(in: .whitespacesAndNewlines)
            return trimmed.contains(where: \.isWhitespace) || URL(string: trimmed)?.scheme == nil
        }
    }

    /// A text view leaves Paste off for a copied image.
    override func canPerformAction(_ action: Selector, withSender sender: Any?) -> Bool {
        if action == #selector(paste(_:)), onAttach != nil, UIPasteboard.general.hasImages { return true }
        return super.canPerformAction(action, withSender: sender)
    }
}

/// Draws each complete fenced code block as one rounded block across the editor's width, behind
/// the text, as the transcript draws one.
private nonisolated final class CodeBlockLayoutManager: NSLayoutManager {
    override func drawBackground(forGlyphRange glyphsToShow: NSRange, at origin: CGPoint) {
        super.drawBackground(forGlyphRange: glyphsToShow, at: origin)
        guard let storage = textStorage, let container = textContainers.first else { return }
        let padding = MarkdownHighlighter.codeBlockPadding
        let shown = characterRange(forGlyphRange: glyphsToShow, actualGlyphRange: nil)
        storage.enumerateAttribute(.codeBlock, in: NSRange(location: 0, length: storage.length)) { value, range, _ in
            guard value != nil, NSIntersectionRange(range, shown).length > 0 else { return }
            let glyphs = glyphRange(forCharacterRange: range, actualCharacterRange: nil)
            var used = CGRect.null
            enumerateLineFragments(forGlyphRange: glyphs) { _, usedRect, _, _, _ in
                used = used.union(usedRect)
            }
            guard !used.isNull else { return }
            // The last line's used rect includes the spacing after the closing fence, which belongs
            // outside the block.
            let style = storage.attribute(.paragraphStyle, at: NSMaxRange(range) - 1, effectiveRange: nil) as? NSParagraphStyle
            let height = used.height - (style?.paragraphSpacing ?? 0)
            let block = CGRect(
                x: origin.x, y: origin.y + used.minY - padding, width: container.size.width, height: height + padding * 2
            )
            let path = UIBezierPath(roundedRect: block.insetBy(dx: 0.5, dy: 0.5), cornerRadius: 6)
            MarkdownColors.codeFill.setFill()
            path.fill()
            MarkdownColors.codeStroke.setStroke()
            path.stroke()
        }
    }
}
#endif
