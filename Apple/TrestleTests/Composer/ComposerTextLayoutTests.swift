#if os(macOS)
import AppKit
import Testing
@testable import Trestle

/// Text laid out while the editor draws makes the editor taller, and the part it grows by stays
/// blank, so nothing may be left to lay out by then.
struct ComposerTextLayoutTests {
    private static let codeBlock = "```\n"
        + String(repeating: "A line of code long enough to wrap in a narrow editor.\n\n", count: 80) + "```"

    @Test func aPasteIsLaidOutBeforeTheEditorScrollsToItsEnd() throws {
        // Arrange
        let coordinator = MarkdownEditor(prompt: PromptDraft(), fontSize: 16).makeCoordinator()
        let textView = Self.textView()
        coordinator.attach(textView)
        coordinator.apply(fontSize: 16)
        textView.string = Self.codeBlock

        // Act
        coordinator.textDidChange(Notification(name: NSText.didChangeNotification))

        // Assert
        let layoutManager = try #require(textView.layoutManager)
        #expect(layoutManager.firstUnlaidCharacterIndex() == textView.string.utf16.count)
    }

    @Test func drawingLeavesTheEditorAsTallAsItWas() throws {
        // Arrange
        let textView = Self.textView()
        let storage = try #require(textView.textStorage)
        textView.string = Self.codeBlock
        var highlighter = MarkdownHighlighter(fontSize: 16)
        highlighter.highlight(storage)
        let bitmap = try #require(NSBitmapImageRep(
            bitmapDataPlanes: nil, pixelsWide: 300, pixelsHigh: 200, bitsPerSample: 8, samplesPerPixel: 4,
            hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0
        ))
        let context = try #require(NSGraphicsContext(bitmapImageRep: bitmap))

        // Act
        textView.viewWillDraw()
        let height = textView.frame.height
        NSGraphicsContext.saveGraphicsState()
        NSGraphicsContext.current = context
        textView.drawBackground(in: NSRect(x: 0, y: 0, width: 300, height: 200))
        NSGraphicsContext.restoreGraphicsState()

        // Assert
        #expect(textView.frame.height == height)
    }

    private static func textView() -> ComposerTextView {
        let textView = ComposerTextView(usingTextLayoutManager: false)
        textView.frame = NSRect(x: 0, y: 0, width: 300, height: 40)
        textView.isVerticallyResizable = true
        textView.maxSize = NSSize(width: CGFloat.greatestFiniteMagnitude, height: .greatestFiniteMagnitude)
        textView.layoutManager?.allowsNonContiguousLayout = true
        return textView
    }
}
#endif
