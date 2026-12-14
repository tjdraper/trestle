import Foundation
import Security

enum DeviceKeychainError: Error, Equatable {
    case couldNotSave(OSStatus)
    case couldNotRead(OSStatus)
}

/// Each runner's `DeviceCredential`, in the data protection keychain under the app's own access
/// group. A Secure Enclave key's saved form works for any program on the device, so on the Mac it
/// can't be in a file the user's other programs could read. The access group is a restricted
/// entitlement: only a program signed by the app's team, with a provisioning profile Apple issued
/// for it, gets in.
struct DeviceKeychain {
    private static let service = "Trestle device key"

    func save(_ credential: DeviceCredential) throws {
        let data = try JSONEncoder().encode(credential)
        try delete(credential)
        var attributes = Self.query(account: credential.id.base64EncodedString())
        attributes[kSecValueData as String] = data
        attributes[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
        let status = SecItemAdd(attributes as CFDictionary, nil)
        guard status == errSecSuccess else { throw DeviceKeychainError.couldNotSave(status) }
    }

    /// Every runner this device paired with. One that can't be read is left out.
    func all() throws -> [DeviceCredential] {
        var query = Self.query(account: nil)
        query[kSecReturnData as String] = true
        query[kSecMatchLimit as String] = kSecMatchLimitAll
        var result: CFTypeRef?
        let status = SecItemCopyMatching(query as CFDictionary, &result)
        if status == errSecItemNotFound { return [] }
        guard status == errSecSuccess, let items = result as? [Data] else { throw DeviceKeychainError.couldNotRead(status) }
        return items.compactMap { try? JSONDecoder().decode(DeviceCredential.self, from: $0) }
    }

    func delete(_ credential: DeviceCredential) throws {
        let status = SecItemDelete(Self.query(account: credential.id.base64EncodedString()) as CFDictionary)
        guard status == errSecSuccess || status == errSecItemNotFound else { throw DeviceKeychainError.couldNotSave(status) }
    }

    /// Without an access group, items go in the first one the entitlement lists, the app's own.
    /// Never synced: each device pairs on its own.
    private static func query(account: String?) -> [String: Any] {
        var query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecUseDataProtectionKeychain as String: true,
            kSecAttrSynchronizable as String: false,
            kSecAttrService as String: service,
        ]
        query[kSecAttrAccount as String] = account
        return query
    }
}
