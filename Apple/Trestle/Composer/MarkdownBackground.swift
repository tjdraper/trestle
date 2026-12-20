#if os(macOS)
import AppKit

private typealias PlatformBezierPath = NSBezierPath
#else
import UIKit

private typealias PlatformBezierPath = UIBezierPath
#endif

/// What the editor draws behind a prompt's text: each complete fenced code block as one rounded
/// block across its width, as the transcript draws one, and each run of quoted lines as a fill with
/// a bar beside it.
nonisolated struct MarkdownBackground {
    let storage: NSTextStorage
    let layoutManager: NSLayoutManager
    let container: NSTextContainer
    let origin: CGPoint

    /// Draws only what reaches into `shown`, since finding where a block sits lays it out.
    func draw(in shown: NSRange) {
        for (range, lines) in blocks(.codeBlock, in: shown) {
            drawCode(range, lines)
        }
        for (_, lines) in blocks(.quote, in: shown) {
            drawQuote(lines)
        }
    }

    private func drawCode(_ range: NSRange, _ lines: CGRect) {
        let padding = MarkdownHighlighter.codeBlockPadding
        // The last line's used rect includes the spacing after the closing fence, which belongs
        // outside the block.
        let style = storage.attribute(.paragraphStyle, at: NSMaxRange(range) - 1, effectiveRange: nil) as? NSParagraphStyle
        let height = lines.height - (style?.paragraphSpacing ?? 0)
        let block = CGRect(x: lines.minX, y: lines.minY - padding, width: lines.width, height: height + padding * 2)
            .insetBy(dx: 0.5, dy: 0.5)
        #if os(macOS)
        let path = PlatformBezierPath(roundedRect: block, xRadius: 6, yRadius: 6)
        #else
        let path = PlatformBezierPath(roundedRect: block, cornerRadius: 6)
        #endif
        MarkdownColors.blockFill.setFill()
        path.fill()
        MarkdownColors.codeStroke.setStroke()
        path.stroke()
    }

    private func drawQuote(_ lines: CGRect) {
        let block = lines.insetBy(dx: 0, dy: -2)
        MarkdownColors.blockFill.setFill()
        PlatformBezierPath(rect: block).fill()
        MarkdownColors.accent.setFill()
        PlatformBezierPath(rect: CGRect(x: block.minX, y: block.minY, width: 3, height: block.height)).fill()
    }

    /// Each run of text marked with `key`, and where its lines are across the editor's width.
    private func blocks(_ key: NSAttributedString.Key, in shown: NSRange) -> [(range: NSRange, lines: CGRect)] {
        var blocks: [(range: NSRange, lines: CGRect)] = []
        storage.enumerateAttribute(key, in: NSRange(location: 0, length: storage.length)) { value, range, _ in
            guard value != nil, NSIntersectionRange(range, shown).length > 0 else { return }
            let glyphs = layoutManager.glyphRange(forCharacterRange: range, actualCharacterRange: nil)
            var used = CGRect.null
            layoutManager.enumerateLineFragments(forGlyphRange: glyphs) { _, usedRect, _, _, _ in
                used = used.union(usedRect)
            }
            guard !used.isNull else { return }
            let lines = CGRect(x: origin.x, y: origin.y + used.minY, width: container.size.width, height: used.height)
            blocks.append((range, lines))
        }
        return blocks
    }
}
