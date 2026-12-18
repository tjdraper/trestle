import os
import SwiftUI
import TrestleKit

/// Opens session links (spec §17) from the transcript, a terminal, or a note, once the runner each
/// names is known. A link only ever opens or brings forward a session's tab, since agent output can
/// carry any link.
enum SessionLinks {
    static let logger = Logger(subsystem: AppLog.subsystem, category: "Links")
    static let refusalTitle = "Can't Open This Session"
    static let refusal = "The link is for a runner this device hasn't paired with, or one that hasn't connected."
}

#if os(macOS)
import AppKit

/// Takes the links macOS hands the app. SwiftUI answers a link by showing the dashboard, its first
/// window, even with `application(_:open:)` implemented, and moves it into the front window's
/// tabs, so the Apple event is taken before SwiftUI sees it.
final class AppDelegate: NSObject, NSApplicationDelegate {
    let links = MacSessionLinks()

    func applicationWillFinishLaunching(_: Notification) {
        NSAppleEventManager.shared().setEventHandler(
            self, andSelector: #selector(openLink(_:reply:)),
            forEventClass: AEEventClass(kInternetEventClass), andEventID: AEEventID(kAEGetURL)
        )
    }

    @objc private func openLink(_ event: NSAppleEventDescriptor, reply _: NSAppleEventDescriptor) {
        guard let text = event.paramDescriptor(forKeyword: AEKeyword(keyDirectObject))?.stringValue,
              let url = URL(string: text) else { return }
        links.receive(url)
    }
}

/// The Mac's links, opened with the latest window's way of opening a session, so one arriving while
/// every window is closed still opens.
@MainActor
final class MacSessionLinks {
    private var pending: SessionLink?
    private var runners: RunnersStore?
    private var tabs: SessionTabs?
    private var openWindow: OpenWindowAction?
    private var watching: Task<Void, Never>?

    func receive(_ url: URL) {
        guard let link = SessionLink(url) else {
            SessionLinks.logger.info("Ignored a link that isn't a session link")
            return
        }
        pending = link
        openPending()
    }

    func start(runners: RunnersStore, tabs: SessionTabs, openWindow: OpenWindowAction) {
        self.runners = runners
        self.tabs = tabs
        self.openWindow = openWindow
        if watching == nil {
            let changes = Observations { runners.links.map(LinkRunner.init) }
            watching = Task { [weak self] in
                for await _ in changes { self?.openPending() }
            }
        }
        openPending()
    }

    private func openPending() {
        guard let link = pending, let runners, let tabs, let openWindow else { return }
        switch SessionLinkTarget(link, among: runners.links.map(LinkRunner.init)) {
        case .waiting:
            return
        case .open(let reference):
            pending = nil
            NSApp.activate()
            tabs.open(reference, with: openWindow)
            SessionLinks.logger.info("Opened a session from a link")
        case .unknownRunner:
            pending = nil
            SessionLinks.logger.info("Refused a link for a runner this device doesn't know")
            let alert = NSAlert()
            alert.messageText = SessionLinks.refusalTitle
            alert.informativeText = SessionLinks.refusal
            NSApp.activate()
            alert.runModal()
        }
    }
}

struct StartsSessionLinks: ViewModifier {
    let links: MacSessionLinks
    @Environment(RunnersStore.self) private var runners
    @Environment(SessionTabs.self) private var tabs
    @Environment(\.openWindow) private var openWindow

    func body(content: Content) -> some View {
        content.task { links.start(runners: runners, tabs: tabs, openWindow: openWindow) }
    }
}
#else
/// Opens the links iPadOS hands this window, in its own tabs.
struct OpensSessionLinks: ViewModifier {
    let tabs: SessionTabs
    @Environment(RunnersStore.self) private var runners
    @Environment(\.openWindow) private var openWindow
    @State private var pending: SessionLink?
    @State private var isRefused = false

    func body(content: Content) -> some View {
        content
            .onOpenURL { url in
                pending = SessionLink(url)
                if pending == nil { SessionLinks.logger.info("Ignored a link that isn't a session link") }
                open()
            }
            .onChange(of: runners.links.map(LinkRunner.init)) { open() }
            .alert(SessionLinks.refusalTitle, isPresented: $isRefused) {
                Button("OK") { isRefused = false }
            } message: {
                Text(SessionLinks.refusal)
            }
    }

    private func open() {
        guard let link = pending else { return }
        // A link that launches the app can arrive before the runners are read from the keychain.
        runners.start()
        switch SessionLinkTarget(link, among: runners.links.map(LinkRunner.init)) {
        case .waiting:
            return
        case .open(let reference):
            pending = nil
            tabs.isShowingSettings = false
            tabs.open(reference, with: openWindow)
            SessionLinks.logger.info("Opened a session from a link")
        case .unknownRunner:
            pending = nil
            isRefused = true
            SessionLinks.logger.info("Refused a link for a runner this device doesn't know")
        }
    }
}
#endif
