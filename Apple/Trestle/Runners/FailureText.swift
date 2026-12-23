import Foundation
import TrestleKit

/// What to tell a person when a request to a runner fails.
enum FailureText {
    static func describe(_ error: any Error) -> String {
        switch error {
        case let error as ProtocolError:
            // The runner writes its messages for a person.
            error.message
        case ConnectionError.wrongKey:
            "The runner answered with a key other than the one in the code, so Trestle didn't connect."
        case ConnectionError.unreachable:
            "None of the runner's addresses answered."
        case ConnectionError.unsupportedVersion:
            "This runner speaks a version of Trestle this app doesn't. Update both to the same version."
        case ConnectionError.closed, ConnectionError.malformed:
            "The connection to the runner closed."
        case DeviceKeyError.secureEnclaveUnavailable:
            "This device has no Secure Enclave to keep its key in."
        default:
            error.localizedDescription
        }
    }

    /// The same for reading the file at `path`, which a missing file's message names, since an
    /// agent's relative path may not lead where the agent meant.
    static func describe(_ error: any Error, readingFileAt path: String) -> String {
        if let error = error as? ProtocolError, error.code == ProtocolError.fileUnreadable, error.data?["reason"] == .string("missing") {
            return missingFile(at: path)
        }
        return describe(error)
    }

    static func missingFile(at path: String) -> String {
        "There's no file at this path: \(path)"
    }
}
