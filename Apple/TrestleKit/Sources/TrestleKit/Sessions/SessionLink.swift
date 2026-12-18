import Foundation

/// A link that opens a session in the apps, naming its runner by the key hash devices pin
/// (spec §17): `trestle://session/<key hash>/<session ID>`. A link only ever opens a session, so
/// nothing else in it is read.
public struct SessionLink: Sendable, Equatable {
    public static let scheme = "trestle"

    /// SHA-256 of the runner's public key.
    public let pin: Data
    public let sessionId: String

    public init?(pin: Data, sessionId: String) {
        guard pin.count == 32, !sessionId.isEmpty else { return nil }
        self.pin = pin
        self.sessionId = sessionId
    }

    /// Reads a link, or nil for one that isn't a session link. A query and a fragment are ignored.
    public init?(_ url: URL) {
        guard let parts = URLComponents(url: url, resolvingAgainstBaseURL: false),
              parts.scheme?.lowercased() == Self.scheme, parts.host?.lowercased() == "session",
              parts.user == nil, parts.password == nil, parts.port == nil
        else { return nil }
        let segments = parts.percentEncodedPath.split(separator: "/", omittingEmptySubsequences: false)
        guard segments.count == 3, segments[0].isEmpty,
              let pin = Self.decodeKeyHash(segments[1]),
              let sessionId = segments[2].removingPercentEncoding
        else { return nil }
        self.init(pin: pin, sessionId: sessionId)
    }

    /// The link as text, as the CLI prints it.
    public var text: String {
        // As Go's url.PathEscape escapes a path segment, so the CLI and the apps make the same link.
        let allowed = CharacterSet.urlPathAllowed.subtracting(CharacterSet(charactersIn: "/;,?"))
        let session = sessionId.addingPercentEncoding(withAllowedCharacters: allowed) ?? sessionId
        let key = pin.base64EncodedString()
            .replacingOccurrences(of: "+", with: "-")
            .replacingOccurrences(of: "/", with: "_")
            .replacingOccurrences(of: "=", with: "")
        return "\(Self.scheme)://session/\(key)/\(session)"
    }

    private static func decodeKeyHash(_ text: Substring) -> Data? {
        guard text.count == 43, text.allSatisfy({ $0.isASCII && ($0.isLetter || $0.isNumber || $0 == "-" || $0 == "_") }) else {
            return nil
        }
        let base64 = text.replacingOccurrences(of: "-", with: "+").replacingOccurrences(of: "_", with: "/") + "="
        return Data(base64Encoded: base64).flatMap { $0.count == 32 ? $0 : nil }
    }
}
