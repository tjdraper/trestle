import Testing
@testable import Trestle
import TrestleKit

struct FailureTextTests {
    @Test func onlyAMissingFilesMessageNamesThePathTried() {
        // Arrange
        let missing = ProtocolError(
            code: ProtocolError.fileUnreadable, message: "There's no file at this path.", data: .object(["reason": .string("missing")])
        )
        let folder = ProtocolError(
            code: ProtocolError.fileUnreadable, message: "This is a folder, not a file.", data: .object(["reason": .string("folder")])
        )

        // Act
        let forMissing = FailureText.describe(missing, readingFileAt: "/p/shot.png")
        let forFolder = FailureText.describe(folder, readingFileAt: "/p/shot.png")

        // Assert
        #expect(forMissing == "There's no file at this path: /p/shot.png")
        #expect(forFolder == "This is a folder, not a file.")
    }
}
