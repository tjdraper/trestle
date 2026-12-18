import Foundation
import os
import WebKit

/// Where the transcript's page comes from: the bundle's own files, under a scheme of its own, so
/// the page's `default-src 'self'` covers the bundle and nothing else (§10 of the plan).
enum TranscriptPage {
    static let scheme = "trestle-transcript"
    static let url = URL(string: "\(scheme)://bundle/index.html")
    static let policy = "default-src 'self'; img-src blob:"
    fileprivate static let logger = Logger(subsystem: AppLog.subsystem, category: "Transcript")

    /// Compiled once per launch, since compiling again for every tab slows opening it.
    private static var compiledRuleList: WKContentRuleList?

    /// Blocks every load but the bundle's and the images the page draws from bytes it holds, as a
    /// second guard behind the content security policy.
    static func ruleList() async -> WKContentRuleList? {
        if let compiledRuleList { return compiledRuleList }
        let rules = """
        [
          {"trigger": {"url-filter": ".*"}, "action": {"type": "block"}},
          {"trigger": {"url-filter": "^\(scheme)://bundle/"}, "action": {"type": "ignore-previous-rules"}},
          {"trigger": {"url-filter": "^blob:\(scheme)://bundle/"}, "action": {"type": "ignore-previous-rules"}}
        ]
        """
        compiledRuleList = try? await WKContentRuleListStore.default().compileContentRuleList(
            forIdentifier: "transcript", encodedContentRuleList: rules
        )
        return compiledRuleList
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

/// A transcript page loaded before the tab that needs it. Loading one takes about 200 ms of the
/// 300 ms a session has to open in (§10 of the plan), so one waits, hidden, for the next tab.
final class PreloadedTranscriptPage {
    private static var waiting: PreloadedTranscriptPage?

    let webView: WKWebView
    let messages = TranscriptMessages()

    /// Loads a page to wait for the next tab, unless one is waiting already.
    static func preload() {
        if waiting == nil { waiting = PreloadedTranscriptPage() }
    }

    /// The waiting page, or a new one when none is, and loads the next a moment later, so it
    /// doesn't compete with the tab drawing its session.
    static func take() -> PreloadedTranscriptPage {
        let page = waiting ?? PreloadedTranscriptPage()
        waiting = nil
        Task {
            try? await Task.sleep(for: .seconds(1))
            preload()
        }
        return page
    }

    private init() {
        let configuration = WKWebViewConfiguration()
        configuration.setURLSchemeHandler(TranscriptSchemeHandler(), forURLScheme: TranscriptPage.scheme)
        configuration.websiteDataStore = .nonPersistent()
        #if os(macOS)
        webView = DropThroughWebView(frame: .zero, configuration: configuration)
        #else
        webView = WKWebView(frame: .zero, configuration: configuration)
        #endif
        #if DEBUG
        // For measuring in Safari's Web Inspector. Release builds can't be inspected.
        webView.isInspectable = true
        #endif
        #if os(macOS)
        webView.setValue(false, forKey: "drawsBackground")
        #else
        webView.isOpaque = false
        // The page never scrolls, only the transcript inside it, so a swipe that reaches the page
        // does nothing rather than bounce as if the transcript were at its top.
        webView.scrollView.bounces = false
        #endif
        configuration.userContentController.add(messages, name: "trestle")
        Task { [webView] in
            guard let rules = await TranscriptPage.ruleList() else {
                TranscriptPage.logger.error("Couldn't compile the transcript's content rules")
                return
            }
            configuration.userContentController.add(rules)
            if let url = TranscriptPage.url { webView.load(URLRequest(url: url)) }
        }
    }
}

/// What the page posts, passed to the bridge once a tab takes the page. `WKUserContentController`
/// keeps its handlers, so the bridge is held weakly to be freed with its window.
final class TranscriptMessages: NSObject, WKScriptMessageHandler {
    weak var bridge: TranscriptBridge?
    /// Whether the page said it's ready before a tab took it.
    private(set) var wasReady = false

    func userContentController(_: WKUserContentController, didReceive message: WKScriptMessage) {
        MainActor.assumeIsolated {
            if let bridge {
                bridge.receive(message.body)
            } else if (message.body as? [String: Any])?["type"] as? String == "ready" {
                wasReady = true
            }
        }
    }
}

#if os(macOS)
/// A web view that takes no drags, so a file dragged over the transcript reaches the tab's drop
/// targets. WebKit registers its dragged types again whenever the view joins a window, so
/// unregistering them once isn't enough.
final class DropThroughWebView: WKWebView {
    override func registerForDraggedTypes(_: [NSPasteboard.PasteboardType]) {
        // Deliberately registers nothing.
    }
}
#endif
