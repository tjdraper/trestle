import CryptoKit
import Foundation
import LocalAuthentication
import Security
import TrestleKit

enum DeviceKeyError: Error {
    case secureEnclaveUnavailable
    case couldNotSetAccessControl
}

/// What this device keeps to sign in to one runner it paired with: the runner's addresses, its key
/// pin, the ID it gave this device, and the saved forms of this device's Secure Enclave keys. The
/// pin is kept with the keys, rather than in a list any program running as the user could change to
/// point the app at its own key.
struct DeviceCredential: Codable, Identifiable {
    var runner: PairedRunner
    /// Signs in, without asking, since the app connects in the background.
    let keyData: Data
    /// Proves a person is there, after Touch ID, Face ID, or the password (spec §5).
    let presenceKeyData: Data

    var id: Data { runner.pin }

    var signingKey: SecureEnclaveSigner {
        get throws { SecureEnclaveSigner(key: try .init(dataRepresentation: keyData)) }
    }

    var presenceKey: SecureEnclaveSigner {
        get throws { SecureEnclaveSigner(key: try .init(dataRepresentation: presenceKeyData)) }
    }

    /// New keys for one runner. Each runner gets its own, so two runners can't tell they share a
    /// device.
    static func makeKeys() throws -> (key: SecureEnclave.P256.Signing.PrivateKey, presenceKey: SecureEnclave.P256.Signing.PrivateKey) {
        guard SecureEnclave.isAvailable else { throw DeviceKeyError.secureEnclaveUnavailable }
        return (try makeKey(flags: .privateKeyUsage), try makeKey(flags: [.privateKeyUsage, .userPresence]))
    }

    private static func makeKey(flags: SecAccessControlCreateFlags) throws -> SecureEnclave.P256.Signing.PrivateKey {
        guard let accessControl = SecAccessControlCreateWithFlags(nil, kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly, flags, nil) else {
            throw DeviceKeyError.couldNotSetAccessControl
        }
        return try SecureEnclave.P256.Signing.PrivateKey(accessControl: accessControl, authenticationContext: LAContext())
    }
}

/// A Secure Enclave key as TrestleKit signs with it.
struct SecureEnclaveSigner: DeviceSigner {
    let key: SecureEnclave.P256.Signing.PrivateKey

    var publicKey: Data { key.publicKey.x963Representation }

    func sign(_ message: Data) async throws -> Data {
        // A key that needs a person asks here, with the system's own Touch ID or password sheet.
        try key.signature(for: message).derRepresentation
    }
}
