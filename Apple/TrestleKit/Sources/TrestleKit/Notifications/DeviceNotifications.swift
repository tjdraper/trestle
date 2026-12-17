import Foundation

/// Which notifications a device gets from a runner, which keeps the choice (spec §12).
public struct NotificationChoices: Codable, Sendable, Equatable {
    /// A permission request or a form.
    public var needsYou: Bool
    /// A turn that ended or failed.
    public var finished: Bool

    public init(needsYou: Bool = true, finished: Bool = true) {
        self.needsYou = needsYou
        self.finished = finished
    }
}

/// This device's notifications from a runner, from `notifications/get` (spec §12).
public struct DeviceNotifications: Codable, Sendable, Equatable {
    public struct Push: Codable, Sendable, Equatable {
        /// The ID of the runner's key for Apple's push service, or nil without one.
        public let keyId: String?
        /// Whether this device has registered a push token.
        public let registered: Bool
    }

    public let notifications: NotificationChoices
    public let push: Push
}

/// Where Apple's push service reaches this app on this device.
public struct PushRegistration: Codable, Sendable, Equatable {
    public enum Environment: String, Codable, Sendable {
        case production, sandbox
    }

    /// The device token, in hexadecimal.
    public let token: String
    public let environment: Environment
    /// The app's bundle ID.
    public let topic: String

    public init(deviceToken: Data, environment: Environment, topic: String) {
        token = deviceToken.map { String(format: "%02x", $0) }.joined()
        self.environment = environment
        self.topic = topic
    }
}

/// A session's push, from its `trestle` fields (spec §12).
public struct PushedNotification: Sendable, Equatable {
    /// The ID the runner that sent it gave this device, which tells the runners apart.
    public let deviceId: String
    public let sessionId: String

    /// Nil for a push about no session, such as a test.
    public init?(userInfo: [AnyHashable: Any]) {
        guard let about = userInfo["trestle"] as? [String: Any],
              let deviceId = about["deviceId"] as? String,
              let sessionId = about["sessionId"] as? String
        else { return nil }
        self.deviceId = deviceId
        self.sessionId = sessionId
    }
}

extension RunnerConnection {
    public func notifications() async throws -> DeviceNotifications {
        try await call("notifications/get", as: DeviceNotifications.self)
    }

    /// Changes which notifications this device gets, sending only what differs from `current`.
    public func chooseNotifications(_ choices: NotificationChoices, from current: NotificationChoices) async throws -> DeviceNotifications {
        var changed: [String: Bool] = [:]
        if choices.needsYou != current.needsYou { changed["needsYou"] = choices.needsYou }
        if choices.finished != current.finished { changed["finished"] = choices.finished }
        guard !changed.isEmpty else { return try await notifications() }
        return try await call("notifications/update", changed, as: DeviceNotifications.self)
    }

    /// Has the runner push to this device.
    public func registerForPush(_ registration: PushRegistration) async throws {
        try await call("notifications/register", registration)
    }

    /// Gives the runner its key for Apple's push service. `key` is the text of Apple's `.p8` file.
    public func setPushKey(_ key: String, keyId: String, teamId: String) async throws -> DeviceNotifications {
        try await call("notifications/setKey", ["keyId": keyId, "teamId": teamId, "key": key], as: DeviceNotifications.self)
    }

    public func removePushKey() async throws -> DeviceNotifications {
        try await call("notifications/removeKey", as: DeviceNotifications.self)
    }

    /// Pushes a test notification to this device, and returns once Apple has accepted it.
    public func testNotification() async throws {
        try await call("notifications/test")
    }
}
