import Foundation

/// What a pairing code carries to a new device: where the runner is, the key to pin, and a one-time
/// token (spec §12). It's `trestle-pair-1.` and then base64url, without padding, of a JSON object.
public struct PairingCode: Codable, Sendable, Equatable {
    public let name: String
    /// Each `host:port`.
    public let addresses: [String]
    /// SHA-256 of the runner's public key, in base64.
    public let keyHash: String
    public let token: String
    public let expiresAt: Date

    static let prefix = "trestle-pair-1."

    /// Reads a code as it was pasted or scanned, or nil for text that isn't one.
    public init?(_ text: String) {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard trimmed.hasPrefix(Self.prefix) else { return nil }
        var base64 = String(trimmed.dropFirst(Self.prefix.count))
            .replacingOccurrences(of: "-", with: "+")
            .replacingOccurrences(of: "_", with: "/")
        base64 += String(repeating: "=", count: (4 - base64.count % 4) % 4)
        guard let body = Data(base64Encoded: base64),
              let code = try? ProtocolCoding.decoder.decode(Self.self, from: body),
              !code.token.isEmpty, !code.addresses.isEmpty, code.pin != nil
        else { return nil }
        self = code
    }

    /// The key hash's bytes, which the TLS connection is pinned to.
    public var pin: Data? {
        Data(base64Encoded: keyHash).flatMap { $0.count == 32 ? $0 : nil }
    }
}
