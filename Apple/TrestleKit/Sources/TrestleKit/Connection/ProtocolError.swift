import Foundation

/// An error a runner answered with (spec §14). Clients act on `code`, never on `message`, and treat a
/// code they don't know as a general failure.
public struct ProtocolError: Error, Codable, Sendable, Equatable {
    public let code: Int
    /// A short sentence for a person, from the runner.
    public let message: String
    public let data: JSONValue?

    public init(code: Int, message: String, data: JSONValue? = nil) {
        self.code = code
        self.message = message
        self.data = data
    }

    public static let invalidRequest = -32600
    public static let methodNotFound = -32601
    public static let invalidParams = -32602
    public static let unsupportedVersion = 1000
    public static let unauthenticated = 1001
    public static let signInFailed = 1002
    public static let rateLimited = 1003
    public static let needsPerson = 1004
    public static let pairingRefused = 1005
    public static let restarting = 1006
    public static let notFound = 1010
    public static let sessionBusy = 1011
    public static let heldByTerminal = 1012
    public static let alreadyAnswered = 1013
    public static let lineUnavailable = 1020
    public static let harnessMissing = 1021
    public static let harnessTooOld = 1022
    public static let loginRequired = 1023
    public static let loginFailed = 1024
    public static let harnessUpdateFailed = 1025
    public static let attachmentRejected = 1030
    public static let fileUnreadable = 1031
    public static let runnerUnreachable = 1050
    public static let pushFailed = 1060
}

/// Why a connection to a runner failed or ended on the client's side.
public enum ConnectionError: Error, Equatable, Sendable {
    /// The connection closed, or was never made.
    case closed
    /// None of the runner's addresses answered.
    case unreachable
    /// The runner showed a key other than the one paired with, so nothing was sent (spec §4).
    case wrongKey
    /// The runner answered `hello` with a protocol version this client doesn't speak.
    case unsupportedVersion(Int)
    /// The runner sent something that isn't the protocol.
    case malformed
}
