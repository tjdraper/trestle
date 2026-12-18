import Foundation
import Testing
import TrestleKit

/// The examples every client's tests share (spec §17).
private struct Examples: Decodable {
    struct Example: Decodable {
        let link: String
        let keyHash: String
        let sessionId: String
    }

    let valid: [Example]
    let validWithExtras: [Example]
    let invalid: [String]

    static func load() throws -> Self {
        let url = URL(filePath: #filePath)
            .deletingLastPathComponent()
            .appending(path: "../../../../Protocol/session-links.json")
            .standardizedFileURL
        return try JSONDecoder().decode(Self.self, from: Data(contentsOf: url))
    }
}

struct SessionLinkTests {
    @Test func validLinksNameTheirRunnerAndSession() throws {
        // Arrange
        let examples = try Examples.load()

        for example in examples.valid + examples.validWithExtras {
            let url = try #require(URL(string: example.link))

            // Act
            let link = try #require(SessionLink(url), "\(example.link)")

            // Assert
            #expect(link.pin == Data(base64Encoded: example.keyHash))
            #expect(link.sessionId == example.sessionId)
        }
    }

    @Test func linksMadeFromAKeyAndSessionMatchTheCLIs() throws {
        // Arrange
        let examples = try Examples.load()

        for example in examples.valid {
            let pin = try #require(Data(base64Encoded: example.keyHash))

            // Act
            let link = try #require(SessionLink(pin: pin, sessionId: example.sessionId))

            // Assert
            #expect(link.text == example.link)
        }
    }

    @Test func otherLinksOpenNothing() throws {
        // Arrange
        let examples = try Examples.load()

        for text in examples.invalid {
            // Act
            let link = URL(string: text).flatMap(SessionLink.init)

            // Assert
            #expect(link == nil, "\(text)")
        }
    }
}
