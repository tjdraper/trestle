import Foundation
import LocalAuthentication
import OpenDirectory

/// The person whose account this runs in, asked with Touch ID or for the account password.
struct AccountOwner: PersonCheck {
    /// How long the dialog waits, since nobody may be at the screen.
    private static let askFor: Duration = .seconds(60)

    /// Over SSH, the dialog would show on this Mac's screen, where the person isn't.
    var canAskOnScreen: Bool {
        ProcessInfo.processInfo.environment["SSH_CONNECTION"] == nil
            && LAContext().canEvaluatePolicy(.deviceOwnerAuthentication, error: nil)
    }

    func askOnScreen() async -> Bool {
        let context = LAContext()
        let giveUp = Task {
            try await Task.sleep(for: Self.askFor)
            context.invalidate()
        }
        defer { giveUp.cancel() }
        return (try? await context.evaluatePolicy(.deviceOwnerAuthentication, localizedReason: "open Trestle in the terminal")) ?? false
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
