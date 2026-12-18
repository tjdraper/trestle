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
final class PreloadedTranscriptPage: NSObject, WKNavigationDelegate {
    private static var waiting: PreloadedTranscriptPage?

    let webView: WKWebView
    let messages = TranscriptMessages()
    /// The system can end a waiting page's web process, as iOS does to an app in the background, and
    /// a tab given that page would stay blank, since its bridge never hears the page end.
    private var hasEnded = false

    /// Loads a page to wait for the next tab, unless one is waiting already.
    static func preload() {
        if waiting == nil { waiting = PreloadedTranscriptPage() }
    }

    /// The waiting page, or a new one when none is, and loads the next a moment later, so it
    /// doesn't compete with the tab drawing its session.
    static func take() -> PreloadedTranscriptPage {
        let waitingPage = waiting.flatMap { $0.hasEnded ? nil : $0 }
        if waiting != nil, waitingPage == nil { TranscriptPage.logger.notice("A waiting transcript page had ended, so a new one loads") }
        let page = waitingPage ?? PreloadedTranscriptPage()
        waiting = nil
        Task {
            try? await Task.sleep(for: .seconds(1))
            preload()
        }
        return page
    }

    func webViewWebContentProcessDidTerminate(_: WKWebView) {
        hasEnded = true
    }

    private override init() {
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
        super.init()
        // The tab that takes the page becomes its delegate instead.
        webView.navigationDelegate = self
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
/// The transcript's web view, which passes a file dragged over it to the tab's drop targets instead
/// of taking it itself. SwiftUI's drop target is a view beside the web view, not behind it, and
/// AppKit only looks for a drop target in the view under the pointer and the views holding it, so
/// without this a file dragged over the transcript reached nothing.
final class DropThroughWebView: WKWebView {
    private weak var dropTarget: NSView?

    override init(frame: CGRect, configuration: WKWebViewConfiguration) {
        super.init(frame: frame, configuration: configuration)
        registerForDraggedTypes([.fileURL])
    }

    @available(*, unavailable)
    required init?(coder _: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    /// WebKit clears and registers its own types whenever the view joins a window, which would let
    /// the page take a dropped file, so file URLs stand in for whatever it asks for.
    override func registerForDraggedTypes(_: [NSPasteboard.PasteboardType]) {
        super.registerForDraggedTypes([.fileURL])
    }

    override func draggingEntered(_ sender: NSDraggingInfo) -> NSDragOperation {
        dropTarget = Self.dropTarget(in: window, at: sender.draggingLocation, besides: self)
        return dropTarget?.draggingEntered(sender) ?? []
    }

    override func draggingUpdated(_ sender: NSDraggingInfo) -> NSDragOperation {
        dropTarget?.draggingUpdated(sender) ?? []
    }

    override func draggingExited(_ sender: NSDraggingInfo?) {
        dropTarget?.draggingExited(sender)
        dropTarget = nil
    }

    override func prepareForDragOperation(_ sender: NSDraggingInfo) -> Bool {
        dropTarget?.prepareForDragOperation(sender) ?? false
    }

    override func performDragOperation(_ sender: NSDraggingInfo) -> Bool {
        dropTarget?.performDragOperation(sender) ?? false
    }

    override func concludeDragOperation(_ sender: NSDraggingInfo?) {
        dropTarget?.concludeDragOperation(sender)
        dropTarget = nil
    }

    /// What a view taking dropped files registers: the file URL type, or for SwiftUI's drop target,
    /// the general types a file URL conforms to.
    private static let fileTypes: Set<NSPasteboard.PasteboardType> = [.fileURL, .init("public.item"), .init("public.data")]

    /// The other view in the window that takes dropped files under the point, in window
    /// coordinates, the frontmost when several do.
    private static func dropTarget(in window: NSWindow?, at point: NSPoint, besides webView: NSView) -> NSView? {
        guard let root = window?.contentView?.superview ?? window?.contentView else { return nil }
        var found: NSView?
        func search(_ view: NSView) {
            guard view !== webView, !view.isHidden else { return }
            if !Set(view.registeredDraggedTypes).isDisjoint(with: Self.fileTypes), view.convert(view.bounds, to: nil).contains(point) {
                found = view
            }
            view.subviews.forEach(search)
        }
        search(root)
        return found
    }
}
#endif
