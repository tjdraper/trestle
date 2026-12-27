import CryptoKit
import Foundation
import LocalAuthentication
import OpenDirectory
import TrestleKit

/// The person whose account this runs in, asked with Touch ID or for the account password.
struct AccountOwner: PersonCheck {
    /// How long the dialog waits, since nobody may be at the screen. It's less than the minute a
    /// runner's challenge lasts, so an answer is never too late.
    private static let askFor: Duration = .seconds(50)

    /// Over SSH, the dialog would show on this Mac's screen, where the person isn't.
    var canAskOnScreen: Bool {
        ProcessInfo.processInfo.environment["SSH_CONNECTION"] == nil
            && LAContext().canEvaluatePolicy(.deviceOwnerAuthentication, error: nil)
    }

    func askOnScreen() async -> Bool {
        let context = LAContext()
        let giveUp = Self.givingUp(on: context)
        defer { giveUp.cancel() }
        return (try? await context.evaluatePolicy(.deviceOwnerAuthentication, localizedReason: "open Trestle in the terminal")) ?? false
    }

    func signature(for message: Data, with credential: DeviceCredential) async -> Data? {
        let context = LAContext()
        context.localizedReason = "open a pairing window on \(credential.runner.name), so another device can use its sessions"
        let giveUp = Self.givingUp(on: context)
        defer { giveUp.cancel() }
        guard let key = try? SecureEnclave.P256.Signing.PrivateKey(
            dataRepresentation: credential.presenceKeyData, authenticationContext: context
        ) else { return nil }
        // The key shows the dialog itself, and blocks until it's answered, which would hold up giving up.
        return await Task.detached { try? key.signature(for: message).derRepresentation }.value
    }

    private static func givingUp(on context: LAContext) -> Task<Void, any Error> {
        Task {
            try await Task.sleep(for: askFor)
            context.invalidate()
        }
    }

    func problem(withPassword password: String) async -> KeyRequests.Problem? {
        do {
            let node = try ODNode(session: ODSession.default(), type: ODNodeType(kODNodeTypeAuthentication))
            try node.record(withRecordType: kODRecordTypeUsers, name: NSUserName(), attributes: nil).verifyPassword(password)
            return nil
        } catch let error as NSError {
            if error.code == Int(kODErrorCredentialsInvalid.rawValue) { return .wrongPassword }
            return .other("macOS couldn't check the password (\(error.code)).")
        }
    }
}
