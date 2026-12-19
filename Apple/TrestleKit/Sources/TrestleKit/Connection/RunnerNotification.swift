import Foundation

/// Why the runner closed a connection itself, from `connection/closing` (spec §13).
public enum ClosingReason: Sendable, Equatable {
    case revoked
    case tokenExpired
    case runnerStopping
    case tooSlow
    case runnersNotAllowed
    case other(String)

    init(_ text: String) {
        self = switch text {
        case "revoked": .revoked
        case "tokenExpired": .tokenExpired
        case "runnerStopping": .runnerStopping
        case "tooSlow": .tooSlow
        case "runnersNotAllowed": .runnersNotAllowed
        default: .other(text)
        }
    }

    /// The client reconnects after every reason but these, which mean the runner won't take it back.
    public var allowsReconnecting: Bool {
        self != .revoked && self != .runnersNotAllowed
    }
}

/// A message the runner sent without being asked. The ones the app acts on are decoded; the rest
/// stay as their method and parameters for later slices.
public enum RunnerNotification: Sendable {
    case closing(ClosingReason)
    case lineChanged(Line)
    case runnerChanged(RunnerStatus)
    case settingsChanged(RunnerSettings)
    case loginPrompt(LoginPrompt)
    case loginFinished(LoginFinished)
    case pairingCompleted(pairingId: String, device: Device)
    /// The runner's whole project list, favorites first, after a project or the favorites changed.
    case projectsChanged([Project])
    case sessionsChanged(changed: [SessionSummary], removed: [String])
    /// The answer to this connection's `session/new`, in its place before the session's content.
    case sessionStarted(OpenedSession)
    /// The answer to this connection's `session/open`, in its place before the session's content.
    case sessionOpened(OpenedSession)
    case sessionEvent(SessionEvent)
    case sessionCaughtUp(sessionId: String)
    case sessionState(SessionStateChange)
    /// The runner is sending the session's content again from the start, so a follower throws away
    /// what it had.
    case sessionReset(OpenedSession)
    case permissionRequested(PermissionRequest)
    case permissionResolved(PermissionResolution)
    case formRequested(FormRequest)
    case formResolved(FormResolution)
    case other(method: String, params: JSONValue)

    init(method: String, params: JSONValue) {
        struct Closing: Decodable { let reason: String? }
        struct LineParams: Decodable { let line: Line }
        struct SettingsParams: Decodable { let settings: RunnerSettings }
        struct Paired: Decodable { let pairingId: String; let device: Device }
        struct RunnerParams: Decodable { let runner: RunnerStatus }

        let decoded: Self? = switch method {
        case "connection/closing": (try? params.decode(as: Closing.self)).map { .closing(ClosingReason($0.reason ?? "")) }
        case "line/changed": (try? params.decode(as: LineParams.self)).map { .lineChanged($0.line) }
        case "runner/changed": (try? params.decode(as: RunnerParams.self)).map { .runnerChanged($0.runner) }
        case "settings/changed": (try? params.decode(as: SettingsParams.self)).map { .settingsChanged($0.settings) }
        case "line/login/prompt": (try? params.decode(as: LoginPrompt.self)).map { .loginPrompt($0) }
        case "line/login/finished": (try? params.decode(as: LoginFinished.self)).map { .loginFinished($0) }
        case "pairing/completed":
            (try? params.decode(as: Paired.self)).map { .pairingCompleted(pairingId: $0.pairingId, device: $0.device) }
        default: Self.session(method: method, params: params)
        }
        self = decoded ?? .other(method: method, params: params)
    }

    private static func session(method: String, params: JSONValue) -> Self? {
        struct Changed: Decodable { let changed: [SessionSummary]; let removed: [String] }
        struct Projects: Decodable { let projects: [Project] }
        struct CaughtUp: Decodable { let sessionId: String }
        struct Reset: Decodable {
            let session: SessionSummary
            let acp: JSONValue?
            let earlier: String?
            let standing: [StandingNotification]?
        }

        return switch method {
        case "projects/changed": (try? params.decode(as: Projects.self)).map { .projectsChanged($0.projects) }
        case "sessions/changed": (try? params.decode(as: Changed.self)).map { .sessionsChanged(changed: $0.changed, removed: $0.removed) }
        case "session/event": SessionEvent(params).map { .sessionEvent($0) }
        case "session/caughtUp": (try? params.decode(as: CaughtUp.self)).map { .sessionCaughtUp(sessionId: $0.sessionId) }
        case "session/state": (try? params.decode(as: SessionStateChange.self)).map { .sessionState($0) }
        case "session/reset":
            (try? params.decode(as: Reset.self)).map {
                .sessionReset(OpenedSession(
                    session: $0.session, replay: "full", acp: $0.acp, earlier: $0.earlier, standing: $0.standing
                ))
            }
        default: personRequest(method: method, params: params)
        }
    }

    private static func personRequest(method: String, params: JSONValue) -> Self? {
        switch method {
        case "permission/requested": (try? params.decode(as: PermissionRequest.self)).map { .permissionRequested($0) }
        case "permission/resolved": (try? params.decode(as: PermissionResolution.self)).map { .permissionResolved($0) }
        case "form/requested": (try? params.decode(as: FormRequest.self)).map { .formRequested($0) }
        case "form/resolved": (try? params.decode(as: FormResolution.self)).map { .formResolved($0) }
        default: nil
        }
    }

    /// The session a notification about one session's content belongs to. A form outside any
    /// session, such as an MCP server's login, belongs to none.
    public var sessionId: String? {
        switch self {
        case .sessionEvent(let event): event.sessionId
        case .sessionCaughtUp(let sessionId): sessionId
        case .sessionState(let change): change.sessionId
        case .sessionStarted(let opened), .sessionOpened(let opened), .sessionReset(let opened): opened.session.sessionId
        case .permissionRequested(let request): request.sessionId
        case .permissionResolved(let resolution): resolution.sessionId
        case .formRequested(let request): request.sessionId
        case .formResolved(let resolution): resolution.sessionId
        default: nil
        }
    }
}
