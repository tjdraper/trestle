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
    /// The page doesn't show what it should yet: the session, or the place a person jumped to.
    var isWaiting: Bool { updates.isWaiting }

    @ObservationIgnored let webView: WKWebView
    private let updates: TranscriptUpdates
    @ObservationIgnored private let files: SessionFiles
    @ObservationIgnored private var isReady = false
    @ObservationIgnored private var appearance: JSONValue?
    @ObservationIgnored private let images = TranscriptImages()
    @ObservationIgnored private var linkedSessions: LinkedSessionCards?
    private static let logger = Logger(subsystem: AppLog.subsystem, category: "Transcript")

    init(follower: SessionFollower, files: SessionFiles, runners: RunnersStore, scrollTo: String?) {
        self.files = files
        let page = PreloadedTranscriptPage.take()
        webView = page.webView
        updates = TranscriptUpdates(follower: follower, target: scrollTo.map { .message($0) }) { [webView = page.webView] in
            Self.send($0, to: webView)
        }
        super.init()
        webView.navigationDelegate = self
        page.messages.bridge = self
        linkedSessions = LinkedSessionCards(runners: runners) { [weak self] message in self?.send(message) }
        if page.messages.wasReady { receive(["type": "ready"]) }
        watchForPageNeverReady()
    }

    /// Loads the page again when it hasn't said it's ready after a few seconds, such as when its web
    /// process ended before this tab could hear of it, which left the tab blank.
    private func watchForPageNeverReady() {
        Task { [weak self] in
            while true {
                try? await Task.sleep(for: Self.readyWait)
                guard let self, !self.isReady else { return }
                Self.logger.error("The transcript's page never said it was ready, so it loads again")
                if let url = TranscriptPage.url { self.webView.load(URLRequest(url: url)) }
            }
        }
    }

    /// How long a page has to load before it's loaded again. Loading takes about 200 ms.
    private static let readyWait = Duration.seconds(4)

    /// Scrolls to a message, as a search result opening a session kept from before does.
    func show(messageId: String) {
        updates.go(to: .message(messageId))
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
        if destination == "top" {
            updates.go(to: .start)
            return
        }
        if destination == "end" { updates.cancelJump() }
        send(.object(["type": .string("scroll"), "to": .string(destination)]))
    }

    private func send(_ message: JSONValue) {
        Self.send(message, to: webView)
    }

    private static func send(_ message: JSONValue, to webView: WKWebView) {
        guard let data = try? JSONEncoder().encode(message), let json = String(data: data, encoding: .utf8) else { return }
        webView.evaluateJavaScript("window.trestle.receive(\(json))", completionHandler: nil)
    }

    func receive(_ body: Any) {
        guard let message = body as? [String: Any], let type = message["type"] as? String else { return }
        switch type {
        case "ready":
            isReady = true
            if let appearance { send(appearance) }
            send(.object(["type": .string("trustedImageHosts"), "hosts": .array(TrustedImageHosts.hosts.map(JSONValue.string))]))
            send(.object([
                "type": .string("runner"), "name": .string(files.link.name),
                "imagesTrusted": .bool(TrustedImageRunners.contains(files.link.id)),
            ]))
            updates.pageLoaded()
        case "copy":
            if let text = message["text"] as? String { Self.copy(text) }
        case "painted":
            updates.painted()
        case "scrolled":
            isAtEnd = message["atEnd"] as? Bool ?? true
        case "loadingNear":
            updates.loadingRowIsNear((message["place"] as? String).flatMap(SessionWants.LoadingRow.init))
        case "imagesNear":
            updates.imagesAreNear(message["imageIds"] as? [String] ?? [])
        default:
            receiveOutsideRequest(type, message)
        }
    }

    /// What reaches outside the page: links, and images from the network.
    private func receiveOutsideRequest(_ type: String, _ message: [String: Any]) {
        switch type {
        case "openLink", "watchSessionLink":
            receiveLinkRequest(type, message)
        case "trustImageHost":
            if let host = message["host"] as? String { TrustedImageHosts.add(host) }
        case "loadImage":
            guard let requestId = message["requestId"] as? String, let url = message["url"] as? String else { return }
            Task { send(await images.load(requestId: requestId, from: url)) }
        default:
            receiveFileRequest(type, message)
        }
    }

    /// Links in the transcript: opened through the app, and session links drawn as cards.
    private func receiveLinkRequest(_ type: String, _ message: [String: Any]) {
        switch type {
        case "openLink":
            guard let text = message["url"] as? String, let url = URL(string: text) else { return }
            if SessionLink(url) != nil {
                Self.openInThisApp(url)
            } else if ["http", "https", "mailto"].contains(url.scheme?.lowercased()) {
                Self.open(url)
            }
        case "watchSessionLink":
            if let url = message["url"] as? String { linkedSessions?.watch(url) }
        default:
            break
        }
    }

    /// What reaches the session's runner for its files: images it saved, and the menu for a path.
    private func receiveFileRequest(_ type: String, _ message: [String: Any]) {
        switch type {
        case "trustRunnerImages":
            TrustedImageRunners.add(id: files.link.id, name: files.link.name)
        case "loadRunnerImage":
            guard let requestId = message["requestId"] as? String, let path = message["path"] as? String else { return }
            Task { send(await files.loadImage(requestId: requestId, path: path)) }
        case "previewImage":
            guard let text = message["data"] as? String, let data = Data(base64Encoded: text),
                  let mimeType = message["mimeType"] as? String else { return }
            files.previewImage(data, mimeType: mimeType, name: message["name"] as? String ?? "Image")
        #if os(iOS)
        case "imageMenu":
            guard let text = message["data"] as? String, let data = Data(base64Encoded: text), let image = UIImage(data: data),
                  let x = message["x"] as? Double, let y = message["y"] as? Double else { return }
            ImageMenu.show(image, in: webView, at: CGPoint(x: x, y: y))
        #endif
        case "fileMenu":
            guard let path = message["path"] as? String, let x = message["x"] as? Double, let y = message["y"] as? Double else { return }
            FileMenu.show(for: path, files: files, in: webView, at: CGPoint(x: x, y: y))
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

    /// A session link goes to this copy of the app, which opens its tab, rather than to whichever
    /// copy the system would choose.
    private static func openInThisApp(_ url: URL) {
        #if os(macOS)
        NSWorkspace.shared.open([url], withApplicationAt: Bundle.main.bundleURL, configuration: NSWorkspace.OpenConfiguration())
        #else
        UIApplication.shared.open(url)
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
        updates.pageEnded()
        if let url = TranscriptPage.url { webView.load(URLRequest(url: url)) }
        watchForPageNeverReady()
    }
}
