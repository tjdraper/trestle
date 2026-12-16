import Foundation
import Testing
@testable import TrestleKit

struct LineTests {
    @Test func missingHarnessCarriesTheLoginShellItWasSearchedFor() throws {
        // Arrange
        let json = Data("""
            {"lineId": "claude", "name": "Claude", "state": "harnessMissing",
             "harness": {"minimum": "2.1.328", "loginShell": "zsh", "loginShellFailed": true},
             "login": {"state": "unknown"}}
            """.utf8)

        // Act
        let line = try JSONDecoder().decode(Line.self, from: json)

        // Assert
        #expect(line.status == .harnessMissing)
        #expect(line.harness?.loginShell == "zsh")
        #expect(line.harness?.loginShellFailed == true)
    }
}
