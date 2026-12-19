import os
import TrestleKit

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
