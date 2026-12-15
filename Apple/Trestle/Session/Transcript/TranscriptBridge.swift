import Foundation
import Observation
import os
import TrestleKit
import WebKit
#if os(macOS)
import AppKit
#else
import UIKit
#endif

/// The app's side of the transcript's bridge (`Transcript/README.md`): it owns the web view, sends
/// the session's notifications in as they arrive, and acts on what the page posts back. Nothing
/// that answers a permission request or a form crosses it (§10 of the plan).
@MainActor
@Observable
final class TranscriptBridge: NSObject {
    /// Whether the end of the session is in view, for the button that jumps to it.
    private(set) var isAtEnd = true

    @ObservationIgnored let webView: WKWebView
    @ObservationIgnored private let follower: SessionFollower
    @ObservationIgnored private var scrollTo: String?
    @ObservationIgnored private var isReady = false
    @ObservationIgnored private var sentGeneration = -1
    @ObservationIgnored private var sentCount = 0
    @ObservationIgnored private var flushScheduled = false
    @ObservationIgnored private var appearance: JSONValue?
    @ObservationIgnored private let images = TranscriptImages()
    private static let logger = Logger(subsystem: AppLog.subsystem, category: "Transcript")
    /// Events per call into the page, so a long replay never builds one enormous script.
    private static let batch = 1000

    init(follower: SessionFollower, scrollTo: String?) {
        self.follower = follower
        self.scrollTo = scrollTo
        let configuration = WKWebViewConfiguration()
        configuration.setURLSchemeHandler(TranscriptSchemeHandler(), forURLScheme: TranscriptPage.scheme)
        configuration.websiteDataStore = .nonPersistent()
        webView = WKWebView(frame: .zero, configuration: configuration)
        super.init()
        #if DEBUG
        // For measuring in Safari's Web Inspector. Release builds can't be inspected.
        webView.isInspectable = true
        #endif
        #if os(macOS)
        webView.setValue(false, forKey: "drawsBackground")
        #else
        webView.isOpaque = false
        #endif
        webView.navigationDelegate = self
        configuration.userContentController.add(WeakMessageHandler(self), name: "trestle")
        follower.onTranscriptChange = { [weak self] in self?.scheduleFlush() }
        Task {
            if let rules = await TranscriptPage.ruleList() {
                configuration.userContentController.add(rules)
            } else {
                Self.logger.error("Couldn't compile the transcript's content rules")
            }
            if let url = TranscriptPage.url { webView.load(URLRequest(url: url)) }
        }
    }

    /// The platform's fonts and colors, sent again whenever they change.
    func setAppearance(_ appearance: TranscriptAppearance) {
        let message = appearance.message
        guard message != self.appearance else { return }
        self.appearance = message
        if isReady { send(message) }
    }

    /// `end`, `top`, `pageUp`, or `pageDown`.
    func scroll(_ destination: String) {
        send(.object(["type": .string("scroll"), "to": .string(destination)]))
    }

    private func scheduleFlush() {
        guard !flushScheduled else { return }
        flushScheduled = true
        // About a frame, so a burst of events crosses the bridge in one call.
        DispatchQueue.main.asyncAfter(deadline: .now() + .milliseconds(8)) { [weak self] in
            self?.flushScheduled = false
            self?.flush()
        }
    }

    private func flush() {
        guard isReady else { return }
        if follower.transcriptGeneration != sentGeneration {
            send(.object(["type": .string("clear")]))
            sentGeneration = follower.transcriptGeneration
            sentCount = 0
        }
        let transcript = follower.transcript
        while sentCount < transcript.count {
            let end = min(sentCount + Self.batch, transcript.count)
            send(.object(["type": .string("events"), "messages": .array(Array(transcript[sentCount ..< end]))]))
            sentCount = end
        }
        if let messageId = scrollTo, follower.isCaughtUp {
            scrollTo = nil
            send(.object(["type": .string("scrollTo"), "messageId": .string(messageId)]))
        }
    }

    private func send(_ message: JSONValue) {
        guard let data = try? JSONEncoder().encode(message), let json = String(data: data, encoding: .utf8) else { return }
        webView.evaluateJavaScript("window.trestle.receive(\(json))", completionHandler: nil)
    }

    fileprivate func receive(_ body: Any) {
        guard let message = body as? [String: Any], let type = message["type"] as? String else { return }
        switch type {
        case "ready":
            isReady = true
            if let appearance { send(appearance) }
            send(.object(["type": .string("trustedImageHosts"), "hosts": .array(TrustedImageHosts.hosts.map(JSONValue.string))]))
            sentGeneration = -1
            flush()
        case "copy":
            if let text = message["text"] as? String { Self.copy(text) }
        case "scrolled":
            isAtEnd = message["atEnd"] as? Bool ?? true
            // Scrolling away before a search result showed keeps the person's place.
            if !isAtEnd, follower.isCaughtUp { scrollTo = nil }
        default:
            receiveOutsideRequest(type, message)
        }
    }

    /// What reaches outside the page: links, and images from the network.
    private func receiveOutsideRequest(_ type: String, _ message: [String: Any]) {
        switch type {
        case "openLink":
            guard let text = message["url"] as? String, let url = URL(string: text),
                  ["http", "https", "mailto"].contains(url.scheme?.lowercased()) else { return }
            Self.open(url)
        case "trustImageHost":
            if let host = message["host"] as? String { TrustedImageHosts.add(host) }
        case "loadImage":
            guard let requestId = message["requestId"] as? String, let url = message["url"] as? String else { return }
            Task { send(await images.load(requestId: requestId, from: url)) }
        default:
            break
        }
    }

    private static func copy(_ text: String) {
        #if os(macOS)
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(text, forType: .string)
        #else
        UIPasteboard.general.string = text
        #endif
    }

    private static func open(_ url: URL) {
        #if os(macOS)
        NSWorkspace.shared.open(url)
        #else
        UIApplication.shared.open(url)
        #endif
    }
}

extension TranscriptBridge: WKNavigationDelegate {
    /// The page never leaves the bundle: links reach the app through `openLink` instead.
    func webView(_: WKWebView, decidePolicyFor action: WKNavigationAction) async -> WKNavigationActionPolicy {
        action.request.url?.scheme == TranscriptPage.scheme && action.navigationType == .other ? .allow : .cancel
    }

    func webViewWebContentProcessDidTerminate(_ webView: WKWebView) {
        Self.logger.error("The transcript's web content process ended, so it loads again")
        isReady = false
        if let url = TranscriptPage.url { webView.load(URLRequest(url: url)) }
    }
}

/// `WKUserContentController` keeps its handlers, so the bridge is held weakly to be freed with its
/// window.
private final class WeakMessageHandler: NSObject, WKScriptMessageHandler {
    weak var bridge: TranscriptBridge?

    init(_ bridge: TranscriptBridge) {
        self.bridge = bridge
    }

    func userContentController(_: WKUserContentController, didReceive message: WKScriptMessage) {
        MainActor.assumeIsolated { bridge?.receive(message.body) }
    }
}
