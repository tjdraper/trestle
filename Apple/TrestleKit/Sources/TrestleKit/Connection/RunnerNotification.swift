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

/// A message the runner sent without being asked. The ones the app acts on in E1 are decoded; the
/// rest stay as their method and parameters for later slices.
public enum RunnerNotification: Sendable {
    case closing(ClosingReason)
    case lineChanged(Line)
    case settingsChanged(RunnerSettings)
    case loginPrompt(LoginPrompt)
    case loginFinished(LoginFinished)
    case pairingCompleted(pairingId: String, device: Device)
    case other(method: String, params: JSONValue)

    init(method: String, params: JSONValue) {
        struct Closing: Decodable { let reason: String? }
        struct LineParams: Decodable { let line: Line }
        struct SettingsParams: Decodable { let settings: RunnerSettings }
        struct Paired: Decodable { let pairingId: String; let device: Device }

        let decoded: Self? = switch method {
        case "connection/closing": (try? params.decode(as: Closing.self)).map { .closing(ClosingReason($0.reason ?? "")) }
        case "line/changed": (try? params.decode(as: LineParams.self)).map { .lineChanged($0.line) }
        case "settings/changed": (try? params.decode(as: SettingsParams.self)).map { .settingsChanged($0.settings) }
        case "line/login/prompt": (try? params.decode(as: LoginPrompt.self)).map { .loginPrompt($0) }
        case "line/login/finished": (try? params.decode(as: LoginFinished.self)).map { .loginFinished($0) }
        case "pairing/completed":
            (try? params.decode(as: Paired.self)).map { .pairingCompleted(pairingId: $0.pairingId, device: $0.device) }
        default: nil
        }
        self = decoded ?? .other(method: method, params: params)
    }
}
