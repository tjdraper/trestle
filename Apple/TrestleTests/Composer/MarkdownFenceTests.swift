import Foundation
import Testing
@testable import Trestle

/// Where Return adds a line rather than sending, and where a smart quote stays straight.
struct MarkdownFenceTests {
    @Test func theOpeningLineIsInsideAFenceAndTheClosingLineOutside() {
        // Arrange
        let text = "before\n```swift\ncode\n```\nafter"
        let string = text as NSString

        // Act
        let opener = MarkdownFence.isInFence(text, at: string.range(of: "swift").location)
        let code = MarkdownFence.isInFence(text, at: string.range(of: "code").location)
        let closer = MarkdownFence.isInFence(text, at: string.range(of: "```", options: .backwards).location)
        let before = MarkdownFence.isInFence(text, at: 2)
        let after = MarkdownFence.isInFence(text, at: string.length)

        // Assert
        #expect(opener && code)
        #expect(!closer && !before && !after)
    }

    @Test func anUnclosedFenceRunsToTheEnd() {
        // Arrange
        let text = "```\nstill code"

        // Act
        let atEnd = MarkdownFence.isInFence(text, at: (text as NSString).length)

        // Assert
        #expect(atEnd)
    }

    @Test func aClosingFenceNeedsAsManyOfTheSameCharacter() {
        // Arrange
        let text = "````\n```\n~~~~\ncode"

        // Act
        let fences = MarkdownFence.all(in: text as NSString)

        // Assert
        #expect(fences.count == 1)
        #expect(fences.first?.closer == nil)
    }

    @Test func anOpenBacktickOnTheLineCountsAsCode() {
        // Arrange
        let text = "run `ls -la and then"

        // Act
        let inSpan = MarkdownFence.isInCode(text, at: (text as NSString).length)
        let beforeSpan = MarkdownFence.isInCode(text, at: 2)

        // Assert
        #expect(inSpan)
        #expect(!beforeSpan)
    }
}
