import CryptoKit
import Foundation
import Testing
@testable import TrestleKit

struct FixtureTests {
    private let hello = ClientHello(name: "Trestle", version: "0.1.0", platform: "macOS")

    @Test func everyRunnerMessageInEveryFixtureDecodes() throws {
        // Arrange
        let decodedMethods = [
            "connection/closing", "line/changed", "settings/changed", "line/login/prompt", "line/login/finished", "pairing/completed",
        ]
        var checked = 0

        for (name, fixture) in try Fixture.all() {
            for step in fixture.exchange where step.from == "runner" {
                // Act
                guard case .string(let method) = step.message["method"] else { continue }
                let notification = RunnerNotification(method: method, params: step.message["params"] ?? .object([:]))

                // Assert
                if decodedMethods.contains(method), case .other = notification {
                    Issue.record("\(name): \(method) didn't decode as its type")
                }
                checked += 1
            }
        }
        #expect(checked > 0)
    }

    @Test func localConnectionOpensAPairingWindowAndRevokesTheDeviceThatPaired() async throws {
        // Arrange
        let transport = FixtureTransport(try Fixture.load("09-pairing.json"), connection: "mac")
        let connection = try await RunnerConnection.open(transport, hello: hello)

        // Act
        let window = try await connection.openPairingWindow(presence: .runner)
        var notifications = connection.notifications.makeAsyncIterator()
        let completed = await notifications.next()
        let second = try await connection.openPairingWindow(presence: .runner)
        try await connection.closePairingWindow(second.pairingId)
        try await connection.revokeDevice("d_7m3x")

        // Assert
        #expect(transport.mismatch == nil)
        #expect(await connection.isSignedIn)
        #expect(await connection.runner == RunnerIdentity(name: "Ivy", version: "0.1.0"))
        #expect(window.pairingId == "pw_1")
        guard case .pairingCompleted(let pairingId, let device) = completed else {
            Issue.record("expected pairing/completed, got \(String(describing: completed))")
            return
        }
        #expect(pairingId == "pw_1")
        #expect(device.deviceId == "d_7m3x")
        let open = transport.sent[1]
        #expect(open["params"]?["byPerson"] == .bool(true))
        #expect(open["params"]?["presence"] == .object(["kind": .string("runner")]))
    }

    @Test func settingsComeBackAsTheRunnerSendsThemAndARefusalKeepsItsCode() async throws {
        // Arrange
        let transport = FixtureTransport(try Fixture.load("14-settings.json"), connection: "mac")
        let connection = try await RunnerConnection.open(transport, hello: hello)
        let current = try await connection.settings()
        var tooShort = current
        tooShort.closeIdleSessionsAfter = 5
        var longer = current
        longer.closeIdleSessionsAfter = 1800

        // Act
        let refusal = await #expect(throws: ProtocolError.self) {
            _ = try await connection.updateSettings(tooShort, from: current)
        }
        let updated = try await connection.updateSettings(longer, from: current)

        // Assert
        #expect(transport.mismatch == nil)
        #expect(current.listenAddresses == ["100.64.0.2"])
        #expect(refusal?.code == ProtocolError.invalidParams)
        #expect(updated.closeIdleSessionsAfter == 1800)
        // Only what changed is sent, and a change that doesn't turn allowRunners on claims no person.
        #expect(transport.sent[3]["params"] == .object(["settings": .object(["closeIdleSessionsAfter": .number(1800)])]))
    }

    @Test func turningAllowRunnersOnSaysAPersonChoseIt() async throws {
        // Arrange
        let fixture = try Fixture.load("15-runners-driving-each-other.json")
        let connection = fixture.exchange.first { $0.message["method"] == .string("settings/update") }?.connection ?? ""
        let transport = FixtureTransport(fixture, connection: connection)
        let runner = try await RunnerConnection.open(transport, hello: hello)
        let off = RunnerSettings(allowRunners: false, closeIdleSessionsAfter: 600, listenAddresses: [], listenPort: 4485)
        var allowed = off
        allowed.allowRunners = true

        // Act
        _ = try? await runner.updateSettings(allowed, from: off)

        // Assert
        let update = transport.sent.first { $0["method"] == .string("settings/update") }
        #expect(update?["params"]?["byPerson"] == .bool(true))
        #expect(update?["params"]?["settings"] == .object(["allowRunners": .bool(true)]))
    }

    @Test func aRunnerThatSpeaksNoOlderVersionIsRefused() async throws {
        // Arrange
        let transport = FixtureTransport(try Fixture.load("12-versions-tokens-and-presence.json"), connection: "older")

        // Act
        let error = await #expect(throws: ProtocolError.self) {
            _ = try await RunnerConnection.open(transport, hello: hello)
        }

        // Assert
        #expect(error?.code == ProtocolError.unsupportedVersion)
    }

    @Test func signingInSignsTheStatementForThisRunnerAndDevice() async throws {
        // Arrange
        let transport = FixtureTransport(try Fixture.load("12-versions-tokens-and-presence.json"), connection: "phone")
        let connection = try await RunnerConnection.open(transport, hello: ClientHello(name: "Trestle", version: "0.1.0", platform: "iOS"))
        let key = SoftwareSigner()
        let pin = Data(SHA256.hash(data: Data("runner key".utf8)))
        let runner = PairedRunner(name: "Ivy", addresses: ["100.64.0.2:4485"], pin: pin, deviceId: "d_2kq7")
        #expect(await !connection.isSignedIn)

        // Act
        try await connection.signIn(runner, key: key)

        // Assert
        #expect(transport.mismatch == nil)
        #expect(await connection.isSignedIn)
        #expect(await connection.runner?.name == "Ivy")
        let signIn = try #require(transport.sent.first { $0["method"] == .string("auth/signIn") })
        guard case .string(let encoded) = signIn["params"]?["signature"], let der = Data(base64Encoded: encoded) else {
            Issue.record("auth/signIn carried no signature")
            return
        }
        // The fixture's nonce for this challenge, signed over the lines spec §4 lists.
        let statement = "trestle-sign-in-v1\n\(pin.base64EncodedString())\nd_2kq7\nZmlyc3Qgbm9uY2UgZXhhbXBsZQ=="
        let signature = try P256.Signing.ECDSASignature(derRepresentation: der)
        #expect(key.key.publicKey.isValidSignature(signature, for: Data(statement.utf8)))
        await connection.close()
    }

    @Test func aPresenceProofSignsForOpeningAPairingWindow() async throws {
        // Arrange
        let transport = FixtureTransport(try Fixture.load("12-versions-tokens-and-presence.json"), connection: "phone")
        let connection = try await RunnerConnection.open(transport, hello: hello)
        let key = SoftwareSigner()
        let presenceKey = SoftwareSigner()
        let pin = Data(repeating: 7, count: 32)
        let runner = PairedRunner(name: "Ivy", addresses: [], pin: pin, deviceId: "d_2kq7")
        try await connection.signIn(runner, key: key)
        _ = try await connection.call("auth/challenge", ["deviceId": "d_2kq7", "purpose": "signIn"])
        _ = try await connection.call("auth/signIn", ["deviceId": "d_2kq7", "challengeId": "c_a2", "signature": "x"])

        // Act
        let presence = try await connection.presenceProof(runner, presenceKey: presenceKey)
        let window = try await connection.openPairingWindow(presence: presence)

        // Assert
        #expect(transport.mismatch == nil)
        #expect(window.pairingId == "pw_3")
        guard case let .deviceKey(challengeId, encoded) = presence, let der = Data(base64Encoded: encoded) else {
            Issue.record("expected a device key proof")
            return
        }
        #expect(challengeId == "c_a3")
        let statement = "trestle-presence-v1\n\(pin.base64EncodedString())\nd_2kq7\ncHJlc2VuY2Ugbm9uY2UgZXhhbXBsZQ==\npairing/open"
        let signature = try P256.Signing.ECDSASignature(derRepresentation: der)
        #expect(presenceKey.key.publicKey.isValidSignature(signature, for: Data(statement.utf8)))
        #expect(!key.key.publicKey.isValidSignature(signature, for: Data(statement.utf8)))
        await connection.close()
    }

    @Test func connectionClosingCarriesItsReasonAndEndsNotifications() async throws {
        // Arrange
        let transport = FixtureTransport(try Fixture.load("12-versions-tokens-and-presence.json"), connection: "stale")
        let connection = try await RunnerConnection.open(transport, hello: hello)

        // Act
        _ = try await connection.call("auth/token", ["deviceId": "d_9pad", "token": "t_exampleToken0005"])
        var notifications = connection.notifications.makeAsyncIterator()
        let closing = await notifications.next()

        // Assert
        guard case .closing(let reason) = closing else {
            Issue.record("expected connection/closing, got \(String(describing: closing))")
            return
        }
        #expect(reason == .tokenExpired)
        #expect(reason.allowsReconnecting)
        #expect(!ClosingReason.revoked.allowsReconnecting)
    }
}

struct SoftwareSigner: DeviceSigner {
    let key = P256.Signing.PrivateKey()

    var publicKey: Data { key.publicKey.x963Representation }

    func sign(_ message: Data) async throws -> Data {
        try key.signature(for: message).derRepresentation
    }
}
