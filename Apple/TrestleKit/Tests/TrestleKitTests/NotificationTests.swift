import Foundation
import Testing
@testable import TrestleKit

struct NotificationTests {
    private let hello = ClientHello(name: "Trestle", version: "0.1.0", platform: "iOS")

    @Test func phoneRegistersTestsAndTurnsOneKindOff() async throws {
        // Arrange
        let transport = FixtureTransport(try Fixture.load("22-notifications.json"), connection: "phone")
        let connection = try await RunnerConnection.open(transport, hello: hello)
        _ = try? await connection.notifications()
        _ = try await connection.call("auth/token", ["deviceId": "d_2kq7", "token": "t_exampleToken0001"])
        let registration = PushRegistration(deviceToken: Data([0x00, 0xaa, 0x0f]), environment: .production, topic: "com.example.Trestle")

        // Act
        try await connection.registerForPush(registration)
        let before = try await connection.notifications()
        let withoutKey = await #expect(throws: ProtocolError.self) { try await connection.testNotification() }
        try await connection.testNotification()
        var choices = before.notifications
        choices.finished = false
        choices.buildExpiry = false
        let after = try await connection.chooseNotifications(choices, from: before.notifications)

        // Assert
        #expect(transport.mismatch == nil)
        #expect(transport.sent[3]["params"] == .object([
            "token": .string("00aa0f"), "environment": .string("production"), "topic": .string("com.example.Trestle"),
        ]))
        #expect(before.push.keyId == nil)
        #expect(before.push.registered)
        #expect(withoutKey?.code == ProtocolError.pushFailed)
        #expect(transport.sent.last?["params"] == .object(["finished": .bool(false), "buildExpiry": .bool(false)]))
        #expect(after.notifications == NotificationChoices(needsYou: true, finished: false, buildExpiry: false))
        #expect(after.push.keyId == "ABC123DEFG")
    }

    @Test func macGivesTheRunnerItsKeyAndTakesItBack() async throws {
        // Arrange
        let transport = FixtureTransport(try Fixture.load("22-notifications.json"), connection: "mac")
        let connection = try await RunnerConnection.open(transport, hello: hello)

        // Act
        let refusal = await #expect(throws: ProtocolError.self) {
            _ = try await connection.setPushKey("key", keyId: "ABC123DEFG", teamId: "nope")
        }
        let given = try await connection.setPushKey("key", keyId: "ABC123DEFG", teamId: "TEAM123456")
        _ = try await connection.notifications()
        let removed = try await connection.removePushKey()

        // Assert
        #expect(transport.mismatch == nil)
        #expect(refusal?.code == ProtocolError.invalidParams)
        #expect(given.push.keyId == "ABC123DEFG")
        #expect(removed.push.keyId == nil)
    }

    @Test func macSaysWhetherSomeoneIsAtIt() async throws {
        // Arrange
        let transport = FixtureTransport(try Fixture.load("22-notifications.json"), connection: "mac")
        let connection = try await RunnerConnection.open(transport, hello: hello)
        _ = try? await connection.setPushKey("key", keyId: "ABC123DEFG", teamId: "nope")
        _ = try await connection.setPushKey("key", keyId: "ABC123DEFG", teamId: "TEAM123456")
        _ = try await connection.notifications()
        _ = try await connection.removePushKey()

        // Act
        try await connection.setAtComputer(true)
        try await connection.setAtComputer(false)

        // Assert
        #expect(transport.mismatch == nil)
        #expect(transport.sent.suffix(2).map { $0["params"] } == [
            .object(["atComputer": .bool(true)]), .object(["atComputer": .bool(false)]),
        ])
    }

    @Test func macAsksWhetherToShowAnAlertATerminalMayShow() async throws {
        // Arrange
        let transport = FixtureTransport(try Fixture.load("22-notifications.json"), connection: "mac")
        let connection = try await RunnerConnection.open(transport, hello: hello)
        _ = try? await connection.setPushKey("key", keyId: "ABC123DEFG", teamId: "nope")
        _ = try await connection.setPushKey("key", keyId: "ABC123DEFG", teamId: "TEAM123456")
        _ = try await connection.notifications()
        _ = try await connection.removePushKey()
        try await connection.setAtComputer(true)
        try await connection.setAtComputer(false)

        // Act
        let shows = try await connection.shouldShowAlert(needsYou: false, sessionId: "claude:4f9d2c1e")

        // Assert
        #expect(transport.mismatch == nil)
        #expect(!shows)
        #expect(transport.sent.last?["params"] == .object(["kind": .string("finished"), "sessionId": .string("claude:4f9d2c1e")]))
    }

    @Test func signingInReportsTheBuildAndWhenItExpires() async throws {
        // Arrange
        let transport = FixtureTransport(try Fixture.load("12-versions-tokens-and-presence.json"), connection: "phone")
        let connection = try await RunnerConnection.open(transport, hello: hello)
        let runner = PairedRunner(name: "Ivy", addresses: [], pin: Data(repeating: 7, count: 32), deviceId: "d_2kq7")
        let app = AppBuild(version: "2026.3", build: "11", expiresAt: try Date("2027-03-11T17:00:00Z", strategy: .iso8601))

        // Act
        try await connection.signIn(runner, key: SoftwareSigner(), app: app)

        // Assert
        #expect(transport.mismatch == nil)
        let signIn = try #require(transport.sent.first { $0["method"] == .string("auth/signIn") })
        #expect(signIn["params"]?["app"] == .object([
            "version": .string("2026.3"), "build": .string("11"), "expiresAt": .string("2027-03-11T17:00:00Z"),
        ]))
        await connection.close()
    }

    @Test func aRunnerOlderThanBuildWarningsLeavesThemOn() throws {
        // Act
        let choices = try JSONDecoder().decode(NotificationChoices.self, from: Data(#"{"needsYou": false, "finished": true}"#.utf8))

        // Assert
        #expect(choices == NotificationChoices(needsYou: false, finished: true, buildExpiry: true))
    }

    @Test func aBuildWarningNamesTheBuildOnlyWhenItWasThisDevices() {
        // Act
        let own = BuildExpiryWarning(userInfo: ["trestle": ["deviceId": "d_2kq7", "kind": "buildExpiry", "build": "11"]])
        let another = BuildExpiryWarning(userInfo: ["trestle": ["deviceId": "d_2kq7", "kind": "buildExpiry"]])
        let session = BuildExpiryWarning(userInfo: ["trestle": ["deviceId": "d_2kq7", "kind": "finished", "sessionId": "claude:1"]])

        // Assert
        #expect(own?.build == "11")
        #expect(another != nil && another?.build == nil)
        #expect(session == nil)
    }

    @Test func aPushNamesItsSessionOrFormAndATestNamesNeither() {
        // Act
        let session = PushedNotification(userInfo: [
            "aps": [:], "trestle": ["deviceId": "d_2kq7", "sessionId": "claude:1", "kind": "needsYou"],
        ])
        let form = PushedNotification(userInfo: [
            "aps": [:], "trestle": ["deviceId": "d_2kq7", "lineId": "claude", "formId": "fm_7", "kind": "needsYou"],
        ])
        let test = PushedNotification(userInfo: ["aps": [:], "trestle": ["deviceId": "d_2kq7", "kind": "test"]])

        // Assert
        #expect(session?.deviceId == "d_2kq7")
        #expect(session?.subject == .session("claude:1"))
        #expect(form?.subject == .form(lineId: "claude", formId: "fm_7"))
        #expect(test == nil)
    }

    @Test func phoneListsAFormAskedOutsideAnySessionAndAnswersIt() async throws {
        // Arrange
        let transport = FixtureTransport(try Fixture.load("22-notifications.json"), connection: "phone")
        let connection = try await RunnerConnection.open(transport, hello: hello)
        _ = try? await connection.notifications()
        _ = try await connection.call("auth/token", ["deviceId": "d_2kq7", "token": "t_exampleToken0001"])
        let registration = PushRegistration(deviceToken: Data([0x00, 0xaa, 0x0f]), environment: .production, topic: "com.example.Trestle")
        try await connection.registerForPush(registration)
        let before = try await connection.notifications()
        _ = try? await connection.testNotification()
        try await connection.testNotification()
        var choices = before.notifications
        choices.finished = false
        choices.buildExpiry = false
        _ = try await connection.chooseNotifications(choices, from: before.notifications)

        // Act
        let forms = try await connection.lineForms()
        try await connection.answerForm("fm_7", action: "decline")

        // Assert
        #expect(transport.mismatch == nil)
        #expect(forms.map(\.formId) == ["fm_7"])
        #expect(forms.first?.lineId == "claude")
        #expect(forms.first?.sessionId == nil)
        #expect(forms.first?.request["mode"] == .string("url"))
    }
}
