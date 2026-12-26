import Foundation

/// Which notifications a device gets from a runner, which keeps the choice (spec §12).
public struct NotificationChoices: Codable, Sendable, Equatable {
    /// A permission request or a form.
    public var needsYou: Bool
    /// A turn that ended or failed.
    public var finished: Bool
    /// A build of the app about to expire. A runner older than the warnings doesn't say, and
    /// sends none.
    public var buildExpiry: Bool

    public init(needsYou: Bool = true, finished: Bool = true, buildExpiry: Bool = true) {
        self.needsYou = needsYou
        self.finished = finished
        self.buildExpiry = buildExpiry
    }

    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        needsYou = try container.decode(Bool.self, forKey: .needsYou)
        finished = try container.decode(Bool.self, forKey: .finished)
        buildExpiry = try container.decodeIfPresent(Bool.self, forKey: .buildExpiry) ?? true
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

/// A warning that a build of the app is about to expire, from a push's `trestle` fields (spec §12).
public struct BuildExpiryWarning: Sendable, Equatable {
    /// The build it warns about, when it's the one this device ran as the warning was sent.
    public let build: String?

    /// Nil for a push that isn't such a warning.
    public init?(userInfo: [AnyHashable: Any]) {
        guard let about = userInfo["trestle"] as? [String: Any], about["kind"] as? String == "buildExpiry" else { return nil }
        build = about["build"] as? String
    }
}

/// A push about a session, or about a form outside any session, from its `trestle` fields (spec §12).
public struct PushedNotification: Sendable, Equatable {
    public enum Subject: Sendable, Equatable {
        case session(String)
        case form(lineId: String, formId: String)
    }

    /// The ID the runner that sent it gave this device, which tells the runners apart.
    public let deviceId: String
    public let subject: Subject

    /// Nil for a push about neither, such as a test.
    public init?(userInfo: [AnyHashable: Any]) {
        guard let about = userInfo["trestle"] as? [String: Any], let deviceId = about["deviceId"] as? String else { return nil }
        if let sessionId = about["sessionId"] as? String {
            subject = .session(sessionId)
        } else if let lineId = about["lineId"] as? String, let formId = about["formId"] as? String {
            subject = .form(lineId: lineId, formId: formId)
        } else {
            return nil
        }
        self.deviceId = deviceId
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
        if choices.buildExpiry != current.buildExpiry { changed["buildExpiry"] = choices.buildExpiry }
        guard !changed.isEmpty else { return try await notifications() }
        return try await call("notifications/update", changed, as: DeviceNotifications.self)
    }

    /// Has the runner push to this device.
    public func registerForPush(_ registration: PushRegistration) async throws {
        try await call("notifications/register", registration)
    }

    /// Says whether a person is at the computer this app runs on, which has the runner hold back pushes.
    public func setAtComputer(_ isAtComputer: Bool) async throws {
        try await call("notifications/setAtComputer", ["atComputer": isAtComputer])
    }

    /// Whether to show an alert of this app's own, or leave it to a terminal a person used later.
    /// `sessionId` is nil for a form outside any session.
    public func shouldShowAlert(needsYou: Bool, sessionId: String?) async throws -> Bool {
        struct Params: Encodable {
            let kind: String
            let sessionId: String?
        }
        struct Answer: Decodable { let show: Bool }
        let params = Params(kind: needsYou ? "needsYou" : "finished", sessionId: sessionId)
        return try await call("notifications/shouldShow", params, as: Answer.self).show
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
