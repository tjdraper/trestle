import Foundation
import TrestleKit

/// Fetches a Markdown image a person chose to load, or one from a host they trust: over HTTPS only,
/// following no redirect to another host, and never by the web view (§10 of the plan).
@MainActor
final class TranscriptImages {
    static let types: Set = ["image/png", "image/jpeg", "image/gif", "image/webp"]
    /// The largest image that's drawn, well past a screenshot of a large screen.
    static let limit = 50 * 1024 * 1024
    private let session = URLSession(configuration: .ephemeral, delegate: SameHostRedirects(), delegateQueue: nil)

    /// The bridge's `imageLoaded` or `imageFailed` message for the request.
    func load(requestId: String, from text: String) async -> JSONValue {
        func failed(_ message: String) -> JSONValue {
            .object(["type": .string("imageFailed"), "requestId": .string(requestId), "message": .string(message)])
        }
        guard let url = URL(string: text), url.scheme?.lowercased() == "https", url.host() != nil else {
            return failed("Only images over HTTPS are loaded.")
        }
        do {
            let (data, response) = try await session.data(from: url)
            guard let http = response as? HTTPURLResponse, (200 ..< 300).contains(http.statusCode) else {
                return failed("The server didn't send the image.")
            }
            let mimeType = (http.mimeType ?? "").lowercased()
            guard Self.types.contains(mimeType) else { return failed("That isn't a PNG, JPEG, GIF, or WebP image.") }
            guard data.count <= Self.limit else { return failed("The image is larger than 50 MB.") }
            return .object([
                "type": .string("imageLoaded"), "requestId": .string(requestId),
                "data": .string(data.base64EncodedString()), "mimeType": .string(mimeType),
            ])
        } catch {
            return failed("The image couldn't be loaded.")
        }
    }
}

/// Follows a redirect only to the same host over HTTPS, since a redirect elsewhere could carry
/// data out to a host the person didn't choose.
private final class SameHostRedirects: NSObject, URLSessionTaskDelegate {
    // The completion handler form, since the compiler crashes on the async one's Objective-C thunk.
    func urlSession(
        _: URLSession, task: URLSessionTask, willPerformHTTPRedirection _: HTTPURLResponse,
        newRequest request: URLRequest, completionHandler: @escaping @Sendable (URLRequest?) -> Void
    ) {
        let origin = task.originalRequest?.url?.host()?.lowercased()
        let target = request.url
        let allowed = target?.scheme?.lowercased() == "https" && target?.host()?.lowercased() == origin
        completionHandler(allowed ? request : nil)
    }
}

/// The hosts a person trusts on this device, whose Markdown images load without asking. Kept on
/// the device and listed in Settings to remove.
enum TrustedImageHosts {
    private static let key = "trustedImageHosts"

    static var hosts: [String] {
        UserDefaults.standard.stringArray(forKey: key) ?? []
    }

    static func add(_ host: String) {
        let host = host.lowercased()
        guard !host.isEmpty, !hosts.contains(host) else { return }
        UserDefaults.standard.set((hosts + [host]).sorted(), forKey: key)
    }

    static func remove(_ host: String) {
        UserDefaults.standard.set(hosts.filter { $0 != host }, forKey: key)
    }
}

/// The runners a person trusts on this device, whose image files load without asking, by the app's
/// ID for each runner, with its name to list in Settings.
enum TrustedImageRunners {
    private static let key = "trustedImageRunners"

    static var runners: [String: String] {
        UserDefaults.standard.dictionary(forKey: key) as? [String: String] ?? [:]
    }

    static func contains(_ id: String) -> Bool {
        runners[id] != nil
    }

    static func add(id: String, name: String) {
        var runners = runners
        runners[id] = name
        UserDefaults.standard.set(runners, forKey: key)
    }

    static func remove(_ id: String) {
        var runners = runners
        runners[id] = nil
        UserDefaults.standard.set(runners, forKey: key)
    }
}
