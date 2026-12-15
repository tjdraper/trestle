import Foundation
import WebKit

/// Where the transcript's page comes from: the bundle's own files, under a scheme of its own, so
/// the page's `default-src 'self'` covers the bundle and nothing else (§10 of the plan).
enum TranscriptPage {
    static let scheme = "trestle-transcript"
    static let url = URL(string: "\(scheme)://bundle/index.html")
    static let policy = "default-src 'self'; img-src blob:"

    /// Blocks every load but the bundle's and the images the page draws from bytes it holds, as a
    /// second guard behind the content security policy.
    static func ruleList() async -> WKContentRuleList? {
        let rules = """
        [
          {"trigger": {"url-filter": ".*"}, "action": {"type": "block"}},
          {"trigger": {"url-filter": "^\(scheme)://bundle/"}, "action": {"type": "ignore-previous-rules"}},
          {"trigger": {"url-filter": "^blob:\(scheme)://bundle/"}, "action": {"type": "ignore-previous-rules"}}
        ]
        """
        return try? await WKContentRuleListStore.default().compileContentRuleList(
            forIdentifier: "transcript", encodedContentRuleList: rules
        )
    }
}

/// Serves the transcript bundle's three files, and nothing else.
final class TranscriptSchemeHandler: NSObject, WKURLSchemeHandler {
    private static let files = ["index.html": "text/html", "transcript.js": "text/javascript", "transcript.css": "text/css"]

    func webView(_: WKWebView, start task: any WKURLSchemeTask) {
        guard let url = task.request.url, url.host() == "bundle",
              case let name = url.lastPathComponent, let mimeType = Self.files[name], url.path() == "/\(name)",
              let file = Bundle.main.url(forResource: name, withExtension: nil, subdirectory: "Transcript"),
              let data = try? Data(contentsOf: file),
              let response = HTTPURLResponse(url: url, statusCode: 200, httpVersion: "HTTP/1.1", headerFields: [
                  "Content-Type": "\(mimeType); charset=utf-8",
                  "Content-Security-Policy": TranscriptPage.policy,
              ])
        else {
            task.didFailWithError(URLError(.fileDoesNotExist))
            return
        }
        task.didReceive(response)
        task.didReceive(data)
        task.didFinish()
    }

    func webView(_: WKWebView, stop _: any WKURLSchemeTask) {
        // Each file is answered at once, so nothing is left to stop.
    }
}
