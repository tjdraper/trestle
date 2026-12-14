import Foundation

/// A P-256 key a device signs with. The app keeps its keys in the Secure Enclave, and tests use
/// software keys.
public protocol DeviceSigner: Sendable {
    /// The public key in X9.63 uncompressed form.
    var publicKey: Data { get }
    /// An ECDSA signature over SHA-256 of `message`, in DER form.
    func sign(_ message: Data) async throws -> Data
}

/// The bytes a device signs to sign in or prove a person is there (spec §4 and §5): lines joined
/// with a newline, and no newline at the end.
enum SignedStatement {
    static func signIn(keyHash: Data, deviceId: String, nonce: String) -> Data {
        Data(["trestle-sign-in-v1", keyHash.base64EncodedString(), deviceId, nonce].joined(separator: "\n").utf8)
    }

    static func presence(keyHash: Data, deviceId: String, nonce: String, method: String) -> Data {
        Data(["trestle-presence-v1", keyHash.base64EncodedString(), deviceId, nonce, method].joined(separator: "\n").utf8)
    }
}
