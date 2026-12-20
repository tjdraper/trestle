import Foundation
import Testing
@testable import Trestle
#if os(macOS)
import AppKit
#else
import UIKit
#endif

/// Highlighting only the lines an edit touched has to leave the text exactly as highlighting all of
/// it would, or the colors drift as a person types.
struct MarkdownHighlighterTests {
    private static let pieces = [
        "```", "~~~", "```swift", "\n", "\n```\n", "a", "*b*", "**c**", "`d`", "# ", "> ", "- ", " ", "@x", "/cmd ",
        "[l](u)", "____", "``",
    ]

    @Test func highlightingAroundEachEditMatchesHighlightingEverything() {
        // Arrange
        var random = SeededRandom(seed: 17)
        var mismatches: [String] = []

        // Act
        for _ in 0 ..< 200 {
            let storage = NSTextStorage(string: "")
            var highlighter = MarkdownHighlighter(fontSize: 13, mentions: ["x"])
            highlighter.highlight(storage)
            for _ in 0 ..< 60 {
                let edited = Self.randomEdit(to: storage, using: &random)
                highlighter.highlight(storage, around: edited)
                var everything = MarkdownHighlighter(fontSize: 13, mentions: ["x"])
                let fresh = NSTextStorage(attributedString: storage)
                everything.highlight(fresh)
                if !fresh.isEqual(to: storage) {
                    mismatches.append(storage.string)
                    break
                }
            }
        }

        // Assert
        #expect(mismatches.isEmpty, "first mismatch: \(mismatches.first.debugDescription)")
    }

    @Test func aLineBreakTypedAtALinesEndHighlightsTheLineItStarts() {
        // Arrange
        let storage = NSTextStorage(string: "a# Title")
        var highlighter = MarkdownHighlighter(fontSize: 13)
        highlighter.highlight(storage)

        // Act
        storage.replaceCharacters(in: NSRange(location: 1, length: 0), with: "\n")
        highlighter.highlight(storage, around: NSRange(location: 1, length: 1))

        // Assert
        let font = storage.attribute(.font, at: 4, effectiveRange: nil) as? PlatformFont
        #expect(font?.fontDescriptor.symbolicTraits.contains(.bold) == true)
    }

    @Test func closingAFenceStylesTheWholeBlock() {
        // Arrange
        let storage = NSTextStorage(string: "```\nlet x = 1\n")
        var highlighter = MarkdownHighlighter(fontSize: 13)
        highlighter.highlight(storage)
        #expect(storage.attribute(.codeBlock, at: 5, effectiveRange: nil) == nil)

        // Act
        let end = storage.length
        storage.replaceCharacters(in: NSRange(location: end, length: 0), with: "```")
        highlighter.highlight(storage, around: NSRange(location: end, length: 3))

        // Assert
        #expect(storage.attribute(.codeBlock, at: 5, effectiveRange: nil) != nil)
    }

    @Test func quotedLinesAfterAnotherAreOneQuoteOutsideCode() {
        // Arrange
        let quote = "> one\n  > two\n"
        let storage = NSTextStorage(string: "a > b\n" + quote + "    > too deep\n```\n> code\n```\n> three")
        var highlighter = MarkdownHighlighter(fontSize: 13)

        // Act
        highlighter.highlight(storage)

        // Assert
        var quotes: [NSRange] = []
        storage.enumerateAttribute(.quote, in: NSRange(location: 0, length: storage.length)) { value, range, _ in
            if value != nil { quotes.append(range) }
        }
        #expect(quotes == [NSRange(location: 6, length: (quote as NSString).length), NSRange(location: storage.length - 7, length: 7)])
    }

    @Test func onlyALoneEditIsKept() {
        // Arrange
        var edits = TextEdits()

        // Act
        edits.add(NSRange(location: 2, length: 1))
        let one = edits.take()
        edits.add(NSRange(location: 2, length: 1))
        edits.add(NSRange(location: 8, length: 1))
        let several = edits.take()
        let none = edits.take()

        // Assert
        #expect(one == NSRange(location: 2, length: 1))
        #expect(several == nil)
        #expect(none == nil)
    }

    /// Inserts a random piece of Markdown, or deletes a few characters, answering the edited range in
    /// the text as it's left, as the text storage reports it.
    private static func randomEdit(to storage: NSTextStorage, using random: inout SeededRandom) -> NSRange {
        let length = storage.length
        if length > 0, Int.random(in: 0 ..< 4, using: &random) == 0 {
            let location = Int.random(in: 0 ..< length, using: &random)
            let count = min(Int.random(in: 1 ... 5, using: &random), length - location)
            storage.replaceCharacters(in: NSRange(location: location, length: count), with: "")
            return NSRange(location: location, length: 0)
        }
        let location = Int.random(in: 0 ... length, using: &random)
        let piece = pieces[Int.random(in: 0 ..< pieces.count, using: &random)]
        storage.replaceCharacters(in: NSRange(location: location, length: 0), with: piece)
        return NSRange(location: location, length: (piece as NSString).length)
    }
}

/// SplitMix64, so a failure repeats on the next run.
struct SeededRandom: RandomNumberGenerator {
    private var state: UInt64

    init(seed: UInt64) {
        state = seed
    }

    mutating func next() -> UInt64 {
        state &+= 0x9E37_79B9_7F4A_7C15
        var value = state
        value = (value ^ (value >> 30)) &* 0xBF58_476D_1CE4_E5B9
        value = (value ^ (value >> 27)) &* 0x94D0_49BB_1331_11EB
        return value ^ (value >> 31)
    }
}
