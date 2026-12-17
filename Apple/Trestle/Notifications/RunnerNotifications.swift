import Foundation
import Observation
import TrestleKit

/// This device's notifications from one runner, which keeps the choice, and the runner's key for
/// Apple's push service (spec §12).
@MainActor
@Observable
final class RunnerNotifications {
    /// What the runner last said, or nil before it has.
    private(set) var current: DeviceNotifications?
    /// The runner is older than notifications.
    private(set) var isTooOld = false

    /// The choices to follow, which are everything until the runner says otherwise.
    var choices: NotificationChoices { current?.notifications ?? NotificationChoices() }

    func load(from connection: RunnerConnection) async {
        do {
            current = try await connection.notifications()
            isTooOld = false
        } catch let error as ProtocolError where error.code == ProtocolError.methodNotFound {
            current = nil
            isTooOld = true
        } catch {
            // The connection dropped, and the next one asks again.
        }
    }

    func choose(_ choices: NotificationChoices, on connection: RunnerConnection?) async throws {
        guard let connection else { throw ConnectionError.closed }
        current = try await connection.chooseNotifications(choices, from: self.choices)
    }

    func setKey(_ key: String, keyId: String, on connection: RunnerConnection?) async throws {
        guard let connection else { throw ConnectionError.closed }
        current = try await connection.setPushKey(key, keyId: keyId, teamId: ThisDevice.teamID)
    }

    func removeKey(on connection: RunnerConnection?) async throws {
        guard let connection else { throw ConnectionError.closed }
        current = try await connection.removePushKey()
    }
}
