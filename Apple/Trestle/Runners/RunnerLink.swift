import Foundation
import Observation
import os
import TrestleKit

/// The app's connection to one runner: it keeps the connection open, reconnecting when the runner
/// comes back, and holds what the runner last said about itself.
@MainActor
@Observable
final class RunnerLink: Identifiable {
    enum Kind {
        /// The runner on this Mac, through its Unix socket, with no pairing.
        case local
        case paired(DeviceCredential)
    }

    enum Status: Equatable {
        case connecting
        case connected
        /// Not answering, and tried again after a while.
        case unreachable
        /// The runner won't take this device back, such as after revoking it. Not tried again.
        case refused(String)
        /// The runner and this app speak versions of the protocol that don't work together. Tried
        /// again after a while, since updating either one fixes it.
        case incompatible(runnerIsNewer: Bool)
    }

    let kind: Kind
    private(set) var name: String
    /// SHA-256 of the runner's public key, which session links name it by: the pairing's, or for
    /// the runner on this Mac, what it reported the last time it connected.
    private(set) var pin: Data?
    private(set) var status = Status.connecting
    private(set) var version: String?
    /// What the runner last said about itself in `runner/status` or `runner/changed`.
    private(set) var runnerStatus: RunnerStatus?
    private(set) var lines: [Line] = []
    private(set) var settings: RunnerSettings?
    private(set) var devices: [Device] = []
    private(set) var connection: RunnerConnection?
    /// The login this device started for one of the runner's lines, while it runs.
    private(set) var login: LineLogin?
    /// The device that paired through a window this device opened, most recent first.
    private(set) var pairedDevice: (pairingId: String, device: Device)?
    let sessions = RunnerSessions()
    let harnessUpdates = HarnessUpdates()
    let notifications = RunnerNotifications()
    /// The sessions this device's windows follow, which follow again after reconnecting.
    private var followers: [String: SessionFollower] = [:]
    private var viewers = SessionViewers()

    nonisolated let id: String
    private var task: Task<Void, Never>?
    private static let logger = Logger(subsystem: AppLog.subsystem, category: "Runners")

    init(local name: String) {
        kind = .local
        self.name = name
        id = "local"
    }

    init(paired credential: DeviceCredential) {
        kind = .paired(credential)
        name = credential.runner.name
        pin = credential.runner.pin
        id = credential.id.base64EncodedString()
    }

    var isLocal: Bool { if case .local = kind { true } else { false } }

    /// The ID the runner gave this device when they paired.
    var deviceId: String? { if case .paired(let credential) = kind { credential.runner.deviceId } else { nil } }

    /// Starts connecting, and keeps reconnecting until `stop`.
    func start(adopting connection: RunnerConnection? = nil) {
        task?.cancel()
        task = Task { await keepConnected(adopting: connection) }
    }

    func stop() {
        task?.cancel()
        task = nil
        Task { await connection?.close() }
    }

    /// Connects again now, such as after the runner was registered or a person asked.
    func reconnect() {
        stop()
        status = .connecting
        start()
    }

    private func keepConnected(adopting adopted: RunnerConnection?) async {
        var delay = Duration.seconds(1)
        var next = adopted
        while !Task.isCancelled {
            // A runner that keeps failing the same way keeps its status between attempts, so what
            // the app shows about it doesn't flicker.
            if !status.lastsBetweenAttempts { status = .connecting }
            do {
                let connection = if let next { next } else { try await connect() }
                next = nil
                delay = .seconds(1)
                try await follow(connection)
                if let reason = await connection.closingReason, !reason.allowsReconnecting {
                    status = .refused(
                        reason == .revoked ? "This runner revoked this device." : "This runner no longer lets runners connect."
                    )
                    Self.logger.info("Runner refused this device: \(String(describing: reason), privacy: .public)")
                    return
                }
                status = .unreachable
            } catch {
                status = Status.after(error)
                if case .refused = status { return }
            }
            connection = nil
            guard !Task.isCancelled else { return }
            try? await Task.sleep(for: delay)
            delay = min(delay * 2, .seconds(30))
        }
    }

    private func connect() async throws -> RunnerConnection {
        switch kind {
        case .local:
            #if os(macOS)
            let transport = try await NetworkTransport.local(socketPath: LocalRunnerPaths.socket)
            return try await RunnerConnection.open(transport, hello: ThisDevice.hello)
            #else
            throw ConnectionError.unreachable
            #endif
        case .paired(let credential):
            return try await RunnerConnection.connect(to: credential.runner, key: try credential.signingKey, hello: ThisDevice.hello)
        }
    }

    /// Loads what the app shows, then applies the runner's notifications until the connection ends.
    private func follow(_ connection: RunnerConnection) async throws {
        self.connection = connection
        if let runner = await connection.runner {
            name = runner.name
            version = runner.version
            if isLocal, let reported = runner.pin { pin = reported }
        }
        lines = try await connection.lines()
        settings = try await connection.settings()
        devices = try await connection.devices()
        runnerStatus = try? await connection.status()
        await notifications.load(from: connection)
        try await sessions.load(from: connection)
        status = .connected
        Self.logger.info("Connected to a runner")
        for follower in followers.values {
            Task { await open(follower, on: connection) }
        }

        for await batch in connection.notificationBatches {
            for notification in batch { await receive(notification, on: connection) }
        }
        self.connection = nil
    }

    private func receive(_ notification: RunnerNotification, on connection: RunnerConnection) async {
        switch notification {
        case .lineChanged(let line):
            if let index = lines.firstIndex(where: { $0.lineId == line.lineId }) { lines[index] = line } else { lines.append(line) }
        case .settingsChanged(let changed):
            settings = changed
        case .runnerChanged(let changed):
            runnerStatus = changed
        case .loginPrompt(let prompt):
            login?.receive(prompt)
        case .loginFinished(let finished):
            login?.finish(finished)
        case let .pairingCompleted(pairingId, device):
            pairedDevice = (pairingId, device)
            devices = (try? await connection.devices()) ?? devices
        default:
            await receiveSessionNotification(notification, on: connection)
        }
    }

    /// Keeps the session list current, and passes each session's content to the window following it.
    private func receiveSessionNotification(_ notification: RunnerNotification, on connection: RunnerConnection) async {
        switch notification {
        case .projectsChanged(let projects):
            sessions.replaceProjects(projects)
            return
        case let .sessionsChanged(changed, removed):
            if sessions.apply(changed: changed, removed: removed) {
                try? await sessions.reloadProjects(from: connection)
            }
            for follower in followers.values { follower.receive(notification) }
        default:
            if let sessionId = notification.sessionId { followers[sessionId]?.receive(notification) }
        }
    }

    func refreshDevices() async throws {
        guard let connection else { throw ConnectionError.closed }
        devices = try await connection.devices()
    }

    func revoke(_ device: Device) async throws {
        guard let connection else { throw ConnectionError.closed }
        try await connection.revokeDevice(device.deviceId)
        devices.removeAll { $0.deviceId == device.deviceId }
    }

    func update(_ changed: RunnerSettings) async throws {
        guard let connection, let settings else { throw ConnectionError.closed }
        self.settings = try await connection.updateSettings(changed, from: settings)
    }

    /// Lists the lines again, which has the runner check again for a harness that was missing or
    /// too old.
    func recheckLines() async {
        guard let connection, let listed = try? await connection.lines() else { return }
        lines = listed
    }

    func startLogin(_ line: Line) async throws {
        guard let connection else { throw ConnectionError.closed }
        let login = LineLogin(lineName: line.name, runnerName: name)
        self.login = login
        login.loginId = try await connection.startLogin(lineId: line.lineId)
    }

    func sendLoginInput(_ text: String) async throws {
        guard let connection, let loginId = login?.loginId else { throw ConnectionError.closed }
        try await connection.sendLoginInput(loginId: loginId, text: text)
    }

    func endLogin() {
        if let connection, let loginId = login?.loginId, login?.outcome == nil {
            Task { try? await connection.cancelLogin(loginId: loginId) }
        }
        login = nil
    }

    /// Follows a session for a window, reading it without opening it in its line, so a terminal can
    /// still resume it.
    func follow(_ sessionId: String, for viewer: UUID) -> SessionFollower {
        viewers.add(viewer, to: sessionId)
        if let follower = followers[sessionId] { return follower }
        let follower = SessionFollower(sessionId: sessionId)
        followers[sessionId] = follower
        if let connection { Task { await open(follower, on: connection) } }
        return follower
    }

    /// Stops following a session once no window follows it.
    func unfollow(_ sessionId: String, for viewer: UUID) {
        guard viewers.remove(viewer, from: sessionId) else {
            setReading(sessionId, false, in: viewer)
            return
        }
        guard followers.removeValue(forKey: sessionId) != nil, let connection else { return }
        Task { try? await connection.unfollow(sessionId) }
    }

    /// Answers the error opening failed with, which the window shows too.
    @discardableResult
    func open(_ follower: SessionFollower, on connection: RunnerConnection) async -> (any Error)? {
        do {
            follower.failure = nil
            // Following again after reconnecting sends only what it missed, and leaves a mark as
            // unread, which only opening the session clears.
            follower.runnerReads = nil
            let reading = follower.reads
            follower.begin(try await connection.openSession(
                follower.sessionId, readOnly: !follower.isOpenInLine, after: follower.lastPosition, reading: reading
            ))
            follower.runnerReads = reading
            await sendReading(follower)
            return nil
        } catch let error as ProtocolError where error.code == ProtocolError.notFound {
            follower.isGone = true
            return error
        } catch {
            follower.failure = FailureText.describe(error)
            return error
        }
    }

    /// Starts a session, for a draft to send its first prompt to. The runner follows a new session
    /// for the connection that started it, so its window follows it from here.
    func startSession(lineId: String, cwd: String) async throws -> SessionFollower {
        guard let connection else { throw ConnectionError.closed }
        let opened = try await connection.newSession(lineId: lineId, cwd: cwd)
        let follower = SessionFollower(sessionId: opened.session.sessionId)
        follower.begin(opened)
        // The runner follows a new session reading it, for the connection that started it.
        follower.reads = true
        follower.runnerReads = true
        follower.isOpenInLine = true
        // A new session has nothing to replay, and its `session/caughtUp` can arrive before this.
        follower.receive(.sessionCaughtUp(sessionId: follower.sessionId))
        followers[follower.sessionId] = follower
        if sessions.project(opened.session.projectId) == nil {
            try? await sessions.reloadProjects(from: connection)
        }
        return follower
    }
}

extension RunnerLink {
    /// Back in the foreground, where iOS may have closed the connection while the app was suspended
    /// without either end noticing, so it's checked at once rather than at the next attempt.
    func checkAfterBackground() {
        guard status == .connected, let connection else {
            if case .refused = status { return }
            reconnect()
            return
        }
        let check = AnswerCheck()
        Task {
            check.answered = (try? await connection.status()) != nil
            if !check.answered, self.connection === connection { reconnect() }
        }
        Task {
            try? await Task.sleep(for: .seconds(5))
            if !check.answered, self.connection === connection { reconnect() }
        }
    }

    private final class AnswerCheck {
        var answered = false
    }
}

/// Which sessions a person reads, which the runner counts as read only while they do.
extension RunnerLink {
    /// Whether a person looks at a session in a window following it, such as its tab being the
    /// selected one on screen. The runner counts it read while one window says so.
    func setReading(_ sessionId: String, _ reading: Bool, in viewer: UUID) {
        guard let follower = followers[sessionId] else { return }
        follower.reads = viewers.set(viewer, reading: reading, sessionId)
        Task { await sendReading(follower) }
    }

    /// Only once the runner follows the session for this connection, which refuses it otherwise.
    private func sendReading(_ follower: SessionFollower) async {
        guard let connection, let sent = follower.runnerReads, sent != follower.reads else { return }
        let reading = follower.reads
        follower.runnerReads = reading
        do {
            try await connection.setReading(follower.sessionId, reading)
        } catch {
            follower.runnerReads = sent
        }
    }

    /// Whether a window on this device is the one a person is looking at for the session.
    func isRead(_ sessionId: String) -> Bool {
        followers[sessionId]?.reads == true
    }
}

extension RunnerLink.Status {
    private static let logger = Logger(subsystem: AppLog.subsystem, category: "Runners")

    var lastsBetweenAttempts: Bool {
        switch self {
        case .unreachable, .incompatible: true
        case .connecting, .connected, .refused: false
        }
    }

    /// What connecting to or following a runner failing with `error` means. A refusal isn't tried again.
    static func after(_ error: any Error) -> Self {
        switch error {
        case let error as ProtocolError where error.code == ProtocolError.signInFailed:
            return .refused("This runner doesn't know this device anymore. Pair with it again.")
        case ConnectionError.wrongKey:
            logger.error("Refused a runner whose key changed")
            return .refused("This runner's key changed, so it isn't the runner you paired with. Pair with it again.")
        case ConnectionError.unsupportedVersion(let runnerVersion):
            logger.error("A runner speaks another protocol version: \(runnerVersion, privacy: .public)")
            return .incompatible(runnerIsNewer: runnerVersion > RunnerConnection.protocolVersion)
        case let error as ProtocolError where error.code == ProtocolError.unsupportedVersion:
            // Only a runner newer than every version this app speaks refuses it.
            logger.error("A runner refused this app's protocol version")
            return .incompatible(runnerIsNewer: true)
        default:
            logger.info("Couldn't reach a runner: \(String(describing: type(of: error)), privacy: .public)")
            return .unreachable
        }
    }
}
