import CryptoKit
import Foundation
import Testing
@testable import TrestleKit

/// The runner's notifications the client decodes as their types, rather than leaving as `.other`.
private let decodedMethods: Set = [
    "connection/closing", "line/changed", "runner/changed", "settings/changed", "line/login/prompt", "line/login/finished",
    "pairing/completed",
    "projects/changed", "sessions/changed", "session/event", "session/caughtUp", "session/state", "session/reset",
    "permission/requested", "permission/resolved", "form/requested", "form/resolved",
]

struct FixtureTests {
    private let hello = ClientHello(name: "Trestle", version: "0.1.0", platform: "macOS")

    @Test func everyRunnerMessageInEveryFixtureDecodes() throws {
        // Arrange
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
        #expect(await connection.runner == RunnerIdentity(name: "Ivy", version: "0.1.0", keyHash: nil))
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

    @Test func dashboardListsSearchesOrganizesAndOpensASession() async throws {
        // Arrange
        let transport = FixtureTransport(try Fixture.load("01-session-listed-and-opened.json"), connection: "mac")
        let connection = try await RunnerConnection.open(transport, hello: hello)
        try await connection.call("health")
        try await connection.call("runner/status")
        _ = try await connection.lines()
        let since = try Date("2026-12-10T06:00:00Z", strategy: .iso8601)

        // Act
        let projects = try await connection.projects()
        let browsed = try await connection.browse("/Users/example/Scratch")
        let added = try await connection.addProject(path: browsed.folders[1].path)
        let sessions = try await connection.sessions(subscribe: true)
        let found = try await connection.search("readme", filter: SessionFilter(projectId: "p_3", since: since))
        let folder = try await connection.saveSessionFolder(name: "Docs")
        let folders = try await connection.sessionFolders()
        try await connection.organize(sessionId: sessions[0].sessionId, folderId: .some(folder.folderId), pinned: true)
        var notifications = connection.notifications.makeAsyncIterator()
        let changed = await notifications.next()
        let opened = try await connection.openSession(sessions[0].sessionId)
        let openedInOrder = await notifications.next()
        var events: [SessionEvent] = []
        while case .sessionEvent(let event) = await notifications.next() { events.append(event) }

        // Assert
        #expect(transport.mismatch == nil)
        #expect(await connection.runner?.pin == Data(base64Encoded: "xF1Oc0e5n7xh4gCDOJPzCbeFsDqE/gs+AlCKoxDBJHc="))
        #expect(projects.map(\.name) == ["notes-app"])
        #expect(added.projectId == "p_4")
        #expect(sessions.map(\.title) == ["Add a README"])
        #expect(sessions[0].status == .closed)
        #expect(found.hits.first?.messageId == "m_1")
        #expect(found.hits.first?.snippet.filter { $0.match == true }.map(\.text) == ["README"])
        #expect(folders == [folder])
        let search = transport.sent[8]["params"]
        #expect(search == .object([
            "query": .string("readme"), "projectId": .string("p_3"), "since": .string("2026-12-10T06:00:00Z"),
        ]))
        #expect(transport.sent[11]["params"]?["folderId"] == .string("f_1"))
        guard case .sessionsChanged(let changedSessions, _) = changed else {
            Issue.record("expected sessions/changed, got \(String(describing: changed))")
            return
        }
        #expect(changedSessions.first?.folderId == "f_1")
        #expect(changedSessions.first?.pinned == true)
        #expect(opened.session.status == .idle)
        #expect(openedInOrder?.sessionId == opened.session.sessionId)
        #expect(events.map(\.kind) == ["user_message_chunk", "agent_message_chunk"])
    }

    @Test func favoritesReadStateAndArchiveComeBackFromTheRunner() async throws {
        // Arrange
        let transport = FixtureTransport(try Fixture.load("16-favorites-read-state-and-archive.json"), connection: "mac")
        let connection = try await RunnerConnection.open(transport, hello: hello)
        let sessions = try await connection.sessions(subscribe: true)
        var notifications = connection.notifications.makeAsyncIterator()

        // Act
        try await connection.organizeProject("p_3", favorite: true)
        _ = await notifications.next()
        try await connection.organizeProject("p_4", favorite: true)
        _ = await notifications.next()
        let reordered = await notifications.next()
        try await connection.organize(sessionId: sessions[0].sessionId, read: true)
        let read = await notifications.next()
        let markedElsewhere = await notifications.next()
        try await connection.organize(sessionId: sessions[1].sessionId, archived: true)
        let archived = await notifications.next()
        _ = await notifications.next()
        let unarchivedByATerminal = await notifications.next()

        // Assert
        #expect(transport.mismatch == nil)
        #expect(sessions.map(\.unread) == [true, false])
        #expect(transport.sent[4]["params"] == .object(["sessionId": .string(sessions[0].sessionId), "read": .bool(true)]))
        guard case .projectsChanged(let projects) = reordered else {
            Issue.record("expected projects/changed, got \(String(describing: reordered))")
            return
        }
        #expect(projects.map(\.projectId) == ["p_4", "p_3"])
        #expect(projects.map(\.favorite) == [true, true])
        let summaries = [read, markedElsewhere, archived, unarchivedByATerminal].map { notification -> SessionSummary? in
            guard case .sessionsChanged(let changed, _) = notification else { return nil }
            return changed.first
        }
        #expect(summaries.map { $0?.unread } == [false, true, false, false])
        #expect(summaries.map { $0?.archived } == [false, false, true, false])
    }

    @Test func aTabBehindAnotherFollowsWithoutReadingUntilItsSelected() async throws {
        // Arrange
        let transport = FixtureTransport(try Fixture.load("17-following-without-reading.json"), connection: "mac")
        let connection = try await RunnerConnection.open(transport, hello: hello)
        let id = try await connection.sessions(subscribe: true)[0].sessionId

        // Act
        let opened = try await connection.openSession(id, readOnly: true, reading: false)
        try await connection.setReading(id, true)
        try await connection.setReading(id, false)
        let refusal = await #expect(throws: ProtocolError.self) {
            try await connection.setReading("claude:8a1b3c5d-0000-4000-8000-000000000002", true)
        }

        // Assert
        #expect(transport.mismatch == nil)
        #expect(opened.session.unread == true)
        #expect(transport.sent[2]["params"] == .object(["sessionId": .string(id), "readOnly": .bool(true), "reading": .bool(false)]))
        #expect(transport.sent[3]["params"] == .object(["sessionId": .string(id), "reading": .bool(true)]))
        #expect(refusal?.code == ProtocolError.invalidParams)
    }

    @Test func takingASessionOutOfItsFolderSendsANullFolder() async throws {
        // Arrange
        let script = """
        {"exchange": [
          {"connection": "mac", "from": "client", "message": {"method": "hello"}},
          {"connection": "mac", "from": "runner",
           "message": {"jsonrpc": "2.0", "id": 1, "result": {"protocolVersion": 1, "signedIn": true}}},
          {"connection": "mac", "from": "client", "message": {"method": "session/organize"}},
          {"connection": "mac", "from": "runner", "message": {"jsonrpc": "2.0", "id": 2, "result": {}}},
          {"connection": "mac", "from": "client", "message": {"method": "session/organize"}},
          {"connection": "mac", "from": "runner", "message": {"jsonrpc": "2.0", "id": 3, "result": {}}}
        ]}
        """
        let transport = FixtureTransport(try JSONDecoder().decode(Fixture.self, from: Data(script.utf8)), connection: "mac")
        let connection = try await RunnerConnection.open(transport, hello: hello)

        // Act
        try await connection.organize(sessionId: "claude:1", folderId: .some(nil))
        try await connection.organize(sessionId: "claude:1", pinned: false)

        // Assert
        #expect(transport.sent[1]["params"] == .object(["sessionId": .string("claude:1"), "folderId": .null]))
        #expect(transport.sent[2]["params"] == .object(["sessionId": .string("claude:1"), "pinned": .bool(false)]))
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
        #expect(current.buildExpiryWarnings == true)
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
