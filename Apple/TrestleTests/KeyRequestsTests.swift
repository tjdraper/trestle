import Foundation
import Testing
import TrestleKit

@MainActor
private final class FakeOwner: PersonCheck {
    var canAskOnScreen = false
    var confirms = false
    var checked = 0

    func askOnScreen() async -> Bool { confirms }

    func problem(withPassword password: String) async -> KeyRequests.Problem? {
        checked += 1
        return password == "right" ? nil : .wrongPassword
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

    @Test("Nothing is answered before a person unlocks it, or once it's locked again", arguments: ["runners", "sign", "makeKeys", "keep"])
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
