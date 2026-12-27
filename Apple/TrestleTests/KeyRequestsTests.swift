import Foundation
import Testing
import TrestleKit

@MainActor
private final class FakeOwner: PersonCheck {
    var canAskOnScreen = false
    var confirms = false
    var checked = 0
    var signed: [Data] = []

    func askOnScreen() async -> Bool { confirms }

    func problem(withPassword password: String) async -> KeyRequests.Problem? {
        checked += 1
        return password == "right" ? nil : .wrongPassword
    }

    func signature(for message: Data, with _: DeviceCredential) async -> Data? {
        guard confirms else { return nil }
        signed.append(message)
        return Data("signed".utf8)
    }
}

@MainActor
private final class FakeStore: CredentialStore {
    var credentials: [DeviceCredential] = []

    func all() throws -> [DeviceCredential] { credentials }
    func save(_ credential: DeviceCredential) throws { credentials.append(credential) }
    func delete(_ credential: DeviceCredential) throws { credentials.removeAll { $0.id == credential.id } }
}

/// What the terminal interface can ask of the app's keys.
@MainActor
struct KeyRequestsTests {
    private let owner = FakeOwner()
    private let store = FakeStore()
    private let pin = Data(repeating: 7, count: 32)

    private func makeRequests(pause: @escaping (Duration) async -> Void = { _ in await Task.yield() }) -> KeyRequests {
        store.credentials = [DeviceCredential(
            runner: PairedRunner(name: "Clu", addresses: ["clu:1"], pin: pin, deviceId: "d1"), keyData: Data(), presenceKeyData: Data()
        )]
        return KeyRequests(person: owner, store: store, pause: pause)
    }

    private func ask(_ requests: KeyRequests, _ request: [String: Any]) async throws -> [String: Any] {
        let answer = await requests.answer(try JSONSerialization.data(withJSONObject: request))
        return try #require(try JSONSerialization.jsonObject(with: answer) as? [String: Any])
    }

    @Test("Nothing is answered before a person unlocks it, or once it's locked again", arguments: [
        "runners", "sign", "prove", "forget", "makeKeys", "keep",
    ])
    func refusesWhileLocked(action: String) async throws {
        // Arrange
        let requests = makeRequests()

        // Act
        let before = try await ask(requests, ["action": action])
        _ = try await ask(requests, ["action": "unlock", "password": "wrong"])
        let afterWrong = try await ask(requests, ["action": action])
        _ = try await ask(requests, ["action": "unlock", "password": "right"])
        let listed = try await ask(requests, ["action": "runners"])
        _ = try await ask(requests, ["action": "lock"])
        let afterLock = try await ask(requests, ["action": action])

        // Assert
        #expect(before["problem"] as? String == "locked")
        #expect(afterWrong["problem"] as? String == "locked")
        #expect((listed["runners"] as? [[String: Any]])?.first?["name"] as? String == "Clu")
        #expect(afterLock["problem"] as? String == "locked")
    }

    @Test("An empty password asks on the screen, and never counts as a password")
    func emptyPassword() async throws {
        // Arrange
        let requests = makeRequests()

        // Act
        let overSSH = try await ask(requests, ["action": "unlock"])
        owner.canAskOnScreen = true
        let dismissed = try await ask(requests, ["action": "unlock"])
        owner.confirms = true
        let confirmed = try await ask(requests, ["action": "unlock"])

        // Assert
        #expect(overSSH["problem"] as? String == "notConfirmed")
        #expect(dismissed["problem"] as? String == "notConfirmed")
        #expect(confirmed["problem"] == nil)
        #expect(owner.checked == 0)
    }

    @Test("Each wrong password makes the next one wait longer")
    func wrongPasswordsWait() async throws {
        // Arrange
        var waits: [Duration] = []
        let requests = makeRequests { waits.append($0) }

        // Act
        for _ in 0..<4 { _ = try await ask(requests, ["action": "unlock", "password": "wrong"]) }

        // Assert
        #expect(waits == [.seconds(1), .seconds(2), .seconds(4)])
    }

    @Test("The presence key signs what opens a pairing window, once a person answers the dialog")
    func provesOnlyOnScreen() async throws {
        // Arrange
        let requests = makeRequests()
        _ = try await ask(requests, ["action": "unlock", "password": "right"])
        let message = Data("trestle-presence-v1\n\(pin.base64EncodedString())\nd1\nnonce\npairing/open".utf8)
        let request = ["action": "prove", "keyHash": pin.base64EncodedString(), "message": message.base64EncodedString()]

        // Act
        owner.confirms = true
        let overSSH = try await ask(requests, request)
        owner.canAskOnScreen = true
        owner.confirms = false
        let dismissed = try await ask(requests, request)
        owner.confirms = true
        let confirmed = try await ask(requests, request)

        // Assert
        #expect(overSSH["problem"] as? String == "notConfirmed")
        #expect(dismissed["problem"] as? String == "notConfirmed")
        #expect(confirmed["signature"] as? String == Data("signed".utf8).base64EncodedString())
        #expect(owner.signed == [message])
    }

    @Test("The presence key signs nothing else", arguments: [
        "trestle-sign-in-v1\nPIN\nd1\nnonce",
        "trestle-presence-v1\nPIN\nd1\nnonce",
        "trestle-presence-v1\nPIN\nd1\nnonce\nsettings/update",
        "trestle-presence-v1\nPIN\nd1\nnonce\npairing/open\n",
        "trestle-presence-v1\nPIN\nd2\nnonce\npairing/open",
        "trestle-presence-v1\nother\nd1\nnonce\npairing/open",
    ])
    func provesNothingElse(text: String) async throws {
        // Arrange
        let requests = makeRequests()
        owner.canAskOnScreen = true
        owner.confirms = true
        _ = try await ask(requests, ["action": "unlock", "password": "right"])
        let message = Data(text.replacing("PIN", with: pin.base64EncodedString()).utf8).base64EncodedString()

        // Act
        let answer = try await ask(requests, ["action": "prove", "keyHash": pin.base64EncodedString(), "message": message])

        // Assert
        #expect(answer["signature"] == nil)
        #expect(answer["problem"] as? String == "The app's presence key signs only to open a pairing window.")
        #expect(owner.signed.isEmpty)
    }

    @Test("Forgetting a runner deletes only its keys")
    func forgets() async throws {
        // Arrange
        let requests = makeRequests()
        store.credentials.append(DeviceCredential(
            runner: PairedRunner(name: "Ivy", addresses: ["ivy:1"], pin: Data(repeating: 8, count: 32), deviceId: "d2"),
            keyData: Data(), presenceKeyData: Data()
        ))
        _ = try await ask(requests, ["action": "unlock", "password": "right"])

        // Act
        let forgot = try await ask(requests, ["action": "forget", "keyHash": pin.base64EncodedString()])
        let again = try await ask(requests, ["action": "forget", "keyHash": pin.base64EncodedString()])

        // Assert
        #expect(forgot["problem"] == nil)
        #expect(again["problem"] as? String == "The app is no longer paired with that runner.")
        #expect(store.credentials.map(\.runner.name) == ["Ivy"])
    }

    @Test("The key signs only what signs in to its runner")
    func signsOnlySignIns() async throws {
        // Arrange
        let requests = makeRequests()
        _ = try await ask(requests, ["action": "unlock", "password": "right"])
        let presence = Data("trestle-presence-v1\n\(pin.base64EncodedString())\nd1".utf8).base64EncodedString()

        // Act
        let answer = try await ask(requests, ["action": "sign", "keyHash": pin.base64EncodedString(), "message": presence])

        // Assert
        #expect(answer["signature"] == nil)
        #expect(answer["problem"] as? String == "The app's key signs only to sign in.")
    }
}
