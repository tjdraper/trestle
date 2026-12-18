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

struct LoginKindTests {
    @Test func aSubscriptionLoginIsToldFromAnAPIKey() throws {
        // Arrange
        let subscription = Data("""
            {"state": "authenticated", "accounts": [{"label": "Claude Max", "active": true,
             "_meta": {"claudeCode": {"kind": "account", "plan": "max"}}}]}
            """.utf8)
        let apiKey = Data("""
            {"state": "authenticated", "accounts": [{"label": "Anthropic API key", "active": true,
             "_meta": {"claudeCode": {"kind": "api_key", "detail": "ANTHROPIC_API_KEY"}}}]}
            """.utf8)
        let unsaid = Data("""
            {"state": "authenticated", "accounts": [{"label": "Claude Max", "active": true}]}
            """.utf8)

        // Act
        let decoder = JSONDecoder()
        let logins = try [subscription, apiKey, unsaid].map { try decoder.decode(Line.Login.self, from: $0) }

        // Assert
        #expect(logins.map(\.isSubscription) == [true, false, false])
        #expect(logins[1].accounts?.first?.kind == .apiKey)
        #expect(logins[2].accounts?.first?.kind == nil)
    }
}
