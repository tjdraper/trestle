import Foundation
import Testing
@testable import Trestle

/// What a long paste and a dropped file turn into.
struct PromptDropAndPasteTests {
    @Test func textOverTheLimitAttachesAndTextAtItGoesInTheBox() throws {
        // Arrange
        let atLimit = String(repeating: "a", count: PromptAttachment.longPasteLength)
        let overLimit = atLimit + "é"

        // Act
        let small = PromptAttachment.longPaste(atLimit)
        let long = try #require(PromptAttachment.longPaste(overLimit))

        // Assert
        #expect(small == nil)
        #expect(long.name == "Pasted Text.txt")
        #expect(long.mimeType == "text/plain")
        #expect(long.pastedText == overLimit)
        #expect(long.size == Int64(overLimit.utf8.count))
    }

    @Test func aPastedImageHasNoTextToPaste() {
        // Arrange
        let image = PromptAttachment(pastedPNG: Data([0x89, 0x50, 0x4E, 0x47]))

        // Act
        let text = image.pastedText

        // Assert
        #expect(text == nil)
    }

    @Test func droppedPathsWithSpacesAreQuoted() {
        // Arrange
        let urls = [URL(filePath: "/tmp/plain.txt"), URL(filePath: "/tmp/with space.txt")]

        // Act
        let text = FileDropTarget.text(for: urls)

        // Assert
        #expect(text == "/tmp/plain.txt \"/tmp/with space.txt\" ")
    }

    @Test func aWideTabSplitsSideBySideAndATallOneTopToBottom() {
        // Arrange
        let wide = FileDropLayout.sideBySide(CGSize(width: 900, height: 600))
        let tall = FileDropLayout.stacked(CGSize(width: 400, height: 800))

        // Act
        let sides = [
            wide.target(at: CGPoint(x: 100, y: 300)), wide.target(at: CGPoint(x: 800, y: 300)),
            tall.target(at: CGPoint(x: 200, y: 100)), tall.target(at: CGPoint(x: 200, y: 700)),
        ]

        // Assert
        #expect(sides == [.attach, .insertPaths, .attach, .insertPaths])
        #expect(FileDropLayout.attachOnly.target(at: CGPoint(x: 800, y: 300)) == .attach)
    }
}
