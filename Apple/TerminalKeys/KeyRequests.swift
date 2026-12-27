import CryptoKit
import Foundation
import TrestleKit

/// Asks whether the account's owner is there.
@MainActor
protocol PersonCheck {
    /// Whether the system's own dialog would show where the person is.
    var canAskOnScreen: Bool { get }
    func askOnScreen() async -> Bool
    /// Nil when the password is right.
    func problem(withPassword password: String) async -> KeyRequests.Problem?
    /// Signs with a runner's presence key once the person answers the system's dialog, or returns nil
    /// when they don't.
    func signature(for message: Data, with credential: DeviceCredential) async -> Data?
}

/// The app's pairings, as `DeviceKeychain` keeps them.
@MainActor
protocol CredentialStore {
    func all() throws -> [DeviceCredential]
    func save(_ credential: DeviceCredential) throws
    func delete(_ credential: DeviceCredential) throws
}

extension DeviceKeychain: CredentialStore {}

/// Answers the TUI's requests for the app's pairings (`Runner/internal/appkeys/helper.go`). It signs
/// for the TUI, only to sign in to a runner or to open a pairing window, and never hands out a key. It
/// does nothing until a person proves they're there.
@MainActor
final class KeyRequests {
    enum Problem: Error, Equatable {
        case locked, wrongPassword, notConfirmed
        case other(String)

        var text: String {
            switch self {
            case .locked: "locked"
            case .wrongPassword: "wrongPassword"
            case .notConfirmed: "notConfirmed"
            case .other(let sentence): sentence
            }
        }
    }

    /// A paired runner as the TUI's side has it, with its pin in base64.
    struct Runner: Codable, Equatable {
        var name: String
        var addresses: [String]
        var keyHash: String
        var deviceId: String
    }

    struct Request: Decodable {
        var action: String
        var password: String?
        var keyHash: String?
        var message: Data?
        var runner: Runner?
        var replaces: [Runner]?
    }

    struct Answer: Encodable {
        var problem: String?
        var systemAsks: Bool?
        var runners: [Runner]?
        var signature: Data?
        var key: Data?
        var presence: Data?
    }

    private typealias NewKeys = (key: SecureEnclave.P256.Signing.PrivateKey, presenceKey: SecureEnclave.P256.Signing.PrivateKey)

    private let person: any PersonCheck
    private let store: any CredentialStore
    private let pause: (Duration) async -> Void
    private var isUnlocked = false
    private var wrongPasswords = 0
    /// Keys for a pairing under way, kept only once it's done.
    private var newKeys: NewKeys?

    init(
        person: any PersonCheck, store: any CredentialStore,
        pause: @escaping (Duration) async -> Void = { try? await Task.sleep(for: $0) }
    ) {
        self.person = person
        self.store = store
        self.pause = pause
    }

    func answer(_ line: Data) async -> Data {
        let answer: Answer
        do {
            answer = try await respond(to: JSONDecoder().decode(Request.self, from: line))
        } catch let problem as Problem {
            answer = Answer(problem: problem.text)
        } catch {
            answer = Answer(problem: "The app's keys couldn't be used.")
        }
        return ((try? JSONEncoder().encode(answer)) ?? Data("{\"problem\":\"locked\"}".utf8)) + Data("\n".utf8)
    }

    private func respond(to request: Request) async throws -> Answer {
        switch request.action {
        case "hello":
            return Answer(systemAsks: person.canAskOnScreen)
        case "unlock":
            try await unlock(password: request.password ?? "")
            return Answer()
        case "lock":
            isUnlocked = false
            newKeys = nil
            return Answer()
        default:
            guard isUnlocked else { throw Problem.locked }
            return try await respondUnlocked(to: request)
        }
    }

    private func respondUnlocked(to request: Request) async throws -> Answer {
        switch request.action {
        case "runners":
            return Answer(runners: try store.all().map(Self.runner))
        case "sign":
            return Answer(signature: try await sign(request.message ?? Data(), for: request.keyHash ?? ""))
        case "prove":
            return Answer(signature: try await prove(request.message ?? Data(), for: request.keyHash ?? ""))
        case "forget":
            try store.delete(try credential(for: request.keyHash ?? ""))
            return Answer()
        case "makeKeys":
            let keys = try DeviceCredential.makeKeys()
            newKeys = keys
            return Answer(
                key: SecureEnclaveSigner(key: keys.key).publicKey, presence: SecureEnclaveSigner(key: keys.presenceKey).publicKey
            )
        case "keep":
            try keep(request.runner, replacing: request.replaces ?? [])
            return Answer()
        default:
            throw Problem.other("The app's helper doesn't know that request.")
        }
    }

    private func unlock(password: String) async throws {
        if password.isEmpty {
            guard person.canAskOnScreen, await person.askOnScreen() else { throw Problem.notConfirmed }
        } else {
            if wrongPasswords > 0 { await pause(.seconds(1 << min(wrongPasswords - 1, 5))) }
            if let problem = await person.problem(withPassword: password) {
                if problem == .wrongPassword { wrongPasswords += 1 }
                throw problem
            }
        }
        wrongPasswords = 0
        isUnlocked = true
    }

    /// Signs only what signs in to that runner, so the TUI can't use the key for anything else.
    private func sign(_ message: Data, for keyHash: String) async throws -> Data {
        guard message.starts(with: Data("trestle-sign-in-v1\n\(keyHash)\n".utf8)) else {
            throw Problem.other("The app's key signs only to sign in.")
        }
        return try await credential(for: keyHash).signingKey.sign(message)
    }

    /// Signs only what opens a pairing window on that runner as this device (spec §5), and only once a
    /// person answers the system's dialog, however lately they unlocked the TUI.
    private func prove(_ message: Data, for keyHash: String) async throws -> Data {
        let credential = try credential(for: keyHash)
        let lines = String(bytes: message, encoding: .utf8)?.split(separator: "\n", omittingEmptySubsequences: false).map(String.init) ?? []
        guard lines.count == 5, lines[0] == "trestle-presence-v1", lines[1] == keyHash, lines[2] == credential.runner.deviceId,
              !lines[3].isEmpty, lines[4] == "pairing/open"
        else {
            throw Problem.other("The app's presence key signs only to open a pairing window.")
        }
        guard person.canAskOnScreen, let signature = await person.signature(for: message, with: credential) else {
            throw Problem.notConfirmed
        }
        return signature
    }

    private func credential(for keyHash: String) throws -> DeviceCredential {
        guard let credential = try store.all().first(where: { $0.runner.pin.base64EncodedString() == keyHash }) else {
            throw Problem.other("The app is no longer paired with that runner.")
        }
        return credential
    }

    private func keep(_ runner: Runner?, replacing old: [Runner]) throws {
        guard let runner, let pin = Data(base64Encoded: runner.keyHash), pin.count == SHA256.byteCount, let newKeys else {
            throw Problem.other("No pairing is under way.")
        }
        try store.save(DeviceCredential(
            runner: PairedRunner(name: runner.name, addresses: runner.addresses, pin: pin, deviceId: runner.deviceId),
            keyData: newKeys.key.dataRepresentation, presenceKeyData: newKeys.presenceKey.dataRepresentation
        ))
        self.newKeys = nil
        let replaced = Set(old.map(\.keyHash)).subtracting([runner.keyHash])
        for credential in try store.all() where replaced.contains(credential.runner.pin.base64EncodedString()) {
            try store.delete(credential)
        }
    }

    private static func runner(_ credential: DeviceCredential) -> Runner {
        Runner(
            name: credential.runner.name, addresses: credential.runner.addresses,
            keyHash: credential.runner.pin.base64EncodedString(), deviceId: credential.runner.deviceId
        )
    }
}
