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
    @ObservationIgnored private let files: SessionFiles
    @ObservationIgnored private var scrollTo: String?
    @ObservationIgnored private var isReady = false
    @ObservationIgnored private var sentGeneration = -1
    @ObservationIgnored private var sentCount = 0
    @ObservationIgnored private var flushScheduled = false
    @ObservationIgnored private var appearance: JSONValue?
    @ObservationIgnored private let images = TranscriptImages()
    @ObservationIgnored private var linkedSessions: LinkedSessionCards?
    private static let logger = Logger(subsystem: AppLog.subsystem, category: "Transcript")
    private static let signposter = OSSignposter(subsystem: AppLog.subsystem, category: "Transcript")
    /// From the tab appearing to the page drawing the whole replay, measured once (§10's 300 ms).
    @ObservationIgnored private var opening: (state: OSSignpostIntervalState, start: ContinuousClock.Instant)?
    @ObservationIgnored private var askedForPaint = false
    /// How many events to draw in place of the last turn, once it's on screen.
    @ObservationIgnored private var swapIn: Int?
    private static let endFirstLimit = 300
    /// Events per call into the page, so a long replay never builds one enormous script.
    private static let batch = 1000

    init(follower: SessionFollower, files: SessionFiles, runners: RunnersStore, scrollTo: String?) {
        self.follower = follower
        self.files = files
        self.scrollTo = scrollTo
        opening = (Self.signposter.beginInterval("Open"), .now)
        let page = PreloadedTranscriptPage.take()
        webView = page.webView
        super.init()
        webView.navigationDelegate = self
        page.messages.bridge = self
        follower.onTranscriptChange = { [weak self] in self?.scheduleFlush() }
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

    /// How long a page has to load before it's loaded again, and to say it painted before the tab
    /// stops waiting for it. Loading takes about 200 ms.
    private static let readyWait = Duration.seconds(4)
    private static let paintWait = Duration.seconds(2)

    /// Finishes opening when the page hasn't said it painted, so what arrives after isn't held back
    /// for good. The page says so from its next frame, which a hidden window may not draw.
    private func stopWaitingForPaint() {
        Task { [weak self] in
            try? await Task.sleep(for: Self.paintWait)
            guard let self, self.opening != nil, self.askedForPaint else { return }
            Self.logger.notice("The transcript's page didn't say it painted, so the tab stops waiting")
            self.receive(["type": "painted"])
        }
    }

    /// Scrolls to a message, as a search result opening a session kept from before does.
    func show(messageId: String) {
        scrollTo = messageId
        scheduleFlush()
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
        // Opening a session draws its last turn first, and the whole of it once that's on screen,
        // since drawing thousands of events would take most of the 300 ms it has to open in (§10 of
        // the plan). A search result opens at its message instead, which needs all of it.
        if opening != nil, scrollTo == nil {
            if follower.isCaughtUp, !askedForPaint { drawEndFirst() }
            return
        }
        if follower.transcriptGeneration != sentGeneration {
            send(.object(["type": .string("clear")]))
            sentGeneration = follower.transcriptGeneration
            sentCount = 0
        }
        let transcript = follower.transcript
        sendEvents(transcript[sentCount...])
        sentCount = transcript.count
        if let messageId = scrollTo, follower.isCaughtUp {
            scrollTo = nil
            send(.object(["type": .string("scrollTo"), "messageId": .string(messageId)]))
        }
        if opening != nil, !askedForPaint, follower.isCaughtUp {
            askedForPaint = true
            send(.object(["type": .string("caughtUp")]))
            stopWaitingForPaint()
        }
    }

    private func drawEndFirst() {
        askedForPaint = true
        let transcript = follower.transcript
        let start = Self.lastTurnStart(in: transcript)
        // Room above for what comes before, so the end can scroll up before the rest arrives.
        send(.object(["type": .string("clear"), "reserve": .number(Double(start))]))
        sendEvents(transcript[start...])
        sentGeneration = follower.transcriptGeneration
        sentCount = transcript.count
        swapIn = start > 0 ? transcript.count : nil
        send(.object(["type": .string("caughtUp")]))
        stopWaitingForPaint()
    }

    /// Once the end is on screen: the whole session in its place, in the same frame, then whatever
    /// arrived meanwhile.
    private func finishOpening() {
        if let count = swapIn {
            swapIn = nil
            send(.object(["type": .string("clear"), "deferred": .bool(true)]))
            sendEvents(follower.transcript[..<count])
        }
        flush()
    }

    /// Where the last turn starts, at its prompt, or a few hundred events from the end when the
    /// turn is longer than that.
    private static func lastTurnStart(in transcript: [JSONValue]) -> Int {
        let earliest = max(0, transcript.count - endFirstLimit)
        func isPrompt(_ index: Int) -> Bool {
            transcript[index]["params"]?["update"]?["sessionUpdate"] == .string("user_message_chunk")
        }
        guard var start = (earliest ..< transcript.count).last(where: isPrompt) else { return earliest }
        while start > earliest, isPrompt(start - 1) { start -= 1 }
        return start
    }

    /// In calls of at most `batch` events, drawn only after the last, so the page never shows part
    /// of them.
    private func sendEvents(_ events: ArraySlice<JSONValue>) {
        var start = events.startIndex
        while start < events.endIndex {
            let end = min(start + Self.batch, events.endIndex)
            var message: [String: JSONValue] = ["type": .string("events"), "messages": .array(Array(events[start ..< end]))]
            if end < events.endIndex { message["hold"] = .bool(true) }
            send(.object(message))
            start = end
        }
    }

    private func send(_ message: JSONValue) {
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
            sentGeneration = -1
            flush()
        case "copy":
            if let text = message["text"] as? String { Self.copy(text) }
        case "painted":
            guard let opening else { return }
            self.opening = nil
            Self.signposter.endInterval("Open", opening.state)
            let elapsed = ContinuousClock.now - opening.start
            let milliseconds = Int(elapsed / .milliseconds(1))
            Self.logger.notice("Opened a transcript of \(self.sentCount) events in \(milliseconds) ms")
            finishOpening()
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
        // The page loaded again draws the whole session at once, since it won't say it painted.
        if let opening { Self.signposter.endInterval("Open", opening.state) }
        opening = nil
        swapIn = nil
        if let url = TranscriptPage.url { webView.load(URLRequest(url: url)) }
        watchForPageNeverReady()
    }
}
