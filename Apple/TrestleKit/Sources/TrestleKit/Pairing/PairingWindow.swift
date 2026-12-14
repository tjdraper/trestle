import Foundation

/// Proof that a person is there, which opening a pairing window needs (spec §5).
public enum Presence: Sendable, Encodable {
    /// On the Unix socket of a Mac: the runner asks for Touch ID or the password itself.
    case runner
    /// On the Unix socket of a Linux runner: the account password, which the runner checks.
    case password(String)
    /// From a paired device, signed by its presence key after the person approved.
    case deviceKey(challengeId: String, signature: String)

    private enum Keys: String, CodingKey { case kind, password, challengeId, signature }

    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: Keys.self)
        switch self {
        case .runner:
            try container.encode("runner", forKey: .kind)
        case .password(let password):
            try container.encode("password", forKey: .kind)
            try container.encode(password, forKey: .password)
        case let .deviceKey(challengeId, signature):
            try container.encode("deviceKey", forKey: .kind)
            try container.encode(challengeId, forKey: .challengeId)
            try container.encode(signature, forKey: .signature)
        }
    }
}

/// An open pairing window, from `pairing/open` (spec §12).
public struct PairingWindow: Codable, Sendable, Equatable {
    public let pairingId: String
    /// The code to show as a QR code and as text. It's a secret until it's used or expires.
    public let code: String
    public let expiresAt: Date
}

extension RunnerConnection {
    /// Opens a pairing window. Only a person's choice in the app's own interface calls this.
    public func openPairingWindow(presence: Presence, forRunner: Bool = false) async throws -> PairingWindow {
        struct Params: Encodable {
            let byPerson = true
            let presence: Presence
            let forRunner: Bool
        }
        return try await call("pairing/open", Params(presence: presence, forRunner: forRunner), as: PairingWindow.self)
    }

    public func closePairingWindow(_ pairingId: String) async throws {
        try await call("pairing/close", ["pairingId": pairingId])
    }

    public func devices() async throws -> [Device] {
        struct Answer: Decodable { let devices: [Device] }
        return try await call("devices/list", as: Answer.self).devices
    }

    public func revokeDevice(_ deviceId: String) async throws {
        try await call("devices/revoke", ["deviceId": deviceId])
    }
}
