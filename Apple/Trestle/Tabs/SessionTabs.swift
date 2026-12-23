import SwiftUI

/// The dashboard and the session windows, which macOS shows as the tabs of one or more windows. The
/// dashboard is the main window's first tab, and a session opened from the app joins the tabs of
/// the window in front when "Prefer tabs when opening documents" in Desktop & Dock says to, and
/// gets a window of its own otherwise. macOS restores the tab groups it saved itself.
///
/// On iPad each window has its own, holding the window's tabs, which the app draws itself.
@MainActor
@Observable
final class SessionTabs {
    static let tabbingIdentifier = "SessionWindow"
    /// The dashboard window's scene.
    static let dashboard = "dashboard"
    /// The session windows' scene, whose window without a session is a draft.
    static let session = "session"

    /// Each open session's window, as its tab registers it.
    private(set) var windows: [String: WindowBox] = [:]
    #if os(macOS)
    /// Sessions opened from the app whose windows haven't appeared yet, with the window they join
    /// the tabs of.
    private var joining: [String: WindowBox] = [:]
    /// The window the next draft opened from the app joins the tabs of.
    private var draftHost: WindowBox?
    #endif
    /// The message to show in each session a search opened, by its tab, until the tab shows it. Apart
    /// from the tab, so one that's open already goes to it too, and coming back to a tab later
    /// doesn't go there again.
    private(set) var jumps: [String: String] = [:]
    /// Where the next draft opened from the app starts, for its window to take as it appears. A
    /// draft from the tab bar's + has none, and joins its tabs already.
    private var draftPlace: DraftPlace?
    #if os(macOS)
    /// What a draft from the tab bar's + starts like: the tab that last had the keyboard, which is
    /// the one the + was clicked beside. AppKit opens that draft itself, without saying from where.
    @ObservationIgnored var tabBarSource: () -> NewSessionSource? = { nil }
    private weak var dashboardWindow: NSWindow?
    #endif
    /// Whether the dashboard, opened again after it was closed, joins the front window's tabs.
    private var dashboardJoins = false
    /// A session whose tabs the dashboard was among at the last quit, to join again once it's back.
    /// SwiftUI restores the dashboard's window apart from the tab group macOS restores.
    private var dashboardRejoins = UserDefaults.standard.string(forKey: dashboardGroupKey)
    private static let dashboardGroupKey = "DashboardTabGroup"

    #if os(macOS)
    init() {
        // Delivered at once on the main thread, since the app exits right after.
        let quitting = NSApplication.willTerminateNotification
        _ = NotificationCenter.default.addObserver(forName: quitting, object: nil, queue: nil) { [weak self] _ in
            MainActor.assumeIsolated { self?.rememberDashboardGroup() }
        }
    }
    #else
    /// This window's tabs.
    var window: WindowTabs
    /// Whether the window shows the runners and this device's settings, which have a window of
    /// their own on the Mac.
    var isShowingSettings = false
    /// The open sessions' transcripts and unsent prompts, apart from their screens.
    let kept = KeptSessions()

    init(window: WindowTabs) {
        self.window = window
    }
    #endif

    final class WindowBox {
        #if os(macOS)
        weak var window: NSWindow?
        init(_ window: NSWindow?) { self.window = window }
        #endif
    }

    /// Opens a session's tab, or brings its tab forward when it's open already.
    func open(_ reference: SessionReference, with openWindow: OpenWindowAction) {
        let reference = keepJump(of: reference)
        #if os(macOS)
        if let window = windows[reference.tabKey]?.window {
            window.makeKeyAndOrderFront(nil)
            return
        }
        joining[reference.tabKey] = WindowBox(frontWindow())
        openWindow(value: reference)
        #else
        window.open(reference)
        #endif
    }

    /// Keeps the reference's message for its tab to take, and answers the reference without it.
    func keepJump(of reference: SessionReference) -> SessionReference {
        if let messageId = reference.messageId { jumps[reference.tabKey] = messageId }
        return SessionReference(runnerID: reference.runnerID, sessionId: reference.sessionId)
    }

    /// The tab shows the message. Not before, since a tab whose view appears twice while it opens, as
    /// one joining the tabs of another window can, makes its transcript again.
    func finishJump(for reference: SessionReference) {
        jumps[reference.tabKey] = nil
    }

    /// Opens a draft tab, which starts a session on its first send.
    func newSession(at place: DraftPlace, with openWindow: OpenWindowAction) {
        draftPlace = place
        #if os(macOS)
        draftHost = WindowBox(frontWindow())
        openWindow(id: Self.session)
        #else
        window.openDraft()
        #endif
    }

    func takeDraftPlace() -> DraftPlace? {
        defer { draftPlace = nil }
        return draftPlace
    }

    /// Brings the dashboard's tab forward, or opens it again as the first tab of the window in front.
    func showDashboard(with openWindow: OpenWindowAction) {
        #if os(macOS)
        // SwiftUI keeps the dashboard's window once it's closed, and shows the same window again.
        if let dashboardWindow {
            if !dashboardWindow.isVisible, !dashboardWindow.isMiniaturized, dashboardWindow.tabbedWindows == nil {
                joinFront(dashboardWindow)
            }
            dashboardWindow.makeKeyAndOrderFront(nil)
            return
        }
        dashboardJoins = true
        openWindow(id: Self.dashboard)
        #else
        window.front = .dashboard
        #endif
    }

    #if os(macOS)
    func register(_ window: NSWindow, for reference: SessionReference) {
        windows[reference.tabKey] = WindowBox(window)
        rejoinDashboard()
        guard let host = joining.removeValue(forKey: reference.tabKey) else { return }
        addToTabs(of: host.window, window)
    }

    /// Puts a draft opened from the app after the tabs of the window it was opened from. A draft
    /// opened from the tab bar's + is among them already.
    func addDraftToTabs(_ window: NSWindow) {
        let host = draftHost?.window
        draftHost = nil
        addToTabs(of: host, window)
    }

    /// Puts a session's or a draft's window after the tabs of the window it was opened from, as the
    /// tabbing preference says.
    private func addToTabs(of host: NSWindow?, _ window: NSWindow) {
        // The host is the window in front when the session was opened, found before its window
        // appeared: macOS can put the new window among the dashboard's tabs on its own, hiding the
        // dashboard, so the window in front by now can be another one entirely.
        guard let host = host ?? frontWindow(besides: window), host !== window, prefersTabs(beside: host) else { return }
        if host.tabGroup?.windows.contains(window) == true {
            window.makeKeyAndOrderFront(nil)
            return
        }
        // After the last tab rather than the one in front, so several opened at once keep the
        // order they were chosen in.
        (host.tabGroup?.windows.last ?? host).addTabbedWindow(window, ordered: .above)
        window.makeKeyAndOrderFront(nil)
    }

    func registerDashboard(_ window: NSWindow) {
        dashboardWindow = window
        rejoinDashboard()
        guard dashboardJoins else { return }
        dashboardJoins = false
        joinFront(window)
        window.makeKeyAndOrderFront(nil)
    }

    /// Puts the dashboard first among the tabs of the window in front.
    private func joinFront(_ dashboard: NSWindow) {
        guard let host = frontWindow(besides: dashboard), prefersTabs(beside: host) else { return }
        // macOS may have put a newly opened dashboard at the end of the tabs already, and won't
        // move a window within its own tab group.
        if let group = host.tabGroup, group.windows.contains(dashboard) { group.removeWindow(dashboard) }
        (host.tabGroup?.windows.first ?? host).addTabbedWindow(dashboard, ordered: .below)
    }

    private func prefersTabs(beside host: NSWindow) -> Bool {
        switch NSWindow.userTabbingPreference {
        case .always: true
        case .inFullScreen: host.styleMask.contains(.fullScreen)
        case .manual: false
        @unknown default: false
        }
    }

    private func rememberDashboardGroup() {
        let group = dashboardWindow?.tabbedWindows ?? []
        let session = windows.first { entry in group.contains { $0 === entry.value.window } }?.key
        UserDefaults.standard.set(session, forKey: Self.dashboardGroupKey)
    }

    private func rejoinDashboard() {
        guard let key = dashboardRejoins, let dashboard = dashboardWindow, let host = windows[key]?.window else { return }
        dashboardRejoins = nil
        guard dashboard.tabbedWindows?.contains(host) != true else { return }
        let selected = host.tabGroup?.selectedWindow ?? host
        (host.tabGroup?.windows.first ?? host).addTabbedWindow(dashboard, ordered: .below)
        selected.makeKeyAndOrderFront(nil)
    }

    private func frontWindow(besides window: NSWindow? = nil) -> NSWindow? {
        NSApp.orderedWindows.first { $0 !== window && $0.tabbingIdentifier == Self.tabbingIdentifier && $0.isVisible }
    }

    func unregister(_ window: NSWindow) {
        windows = windows.filter { $0.value.window !== window && $0.value.window != nil }
    }

    /// The tabs of the window in front, in their order.
    var frontTabs: [NSWindow] {
        guard let key = NSApp.keyWindow, key.tabbingIdentifier == Self.tabbingIdentifier else { return [] }
        return key.tabGroup?.windows ?? [key]
    }
    #endif
}

extension SessionReference {
    /// One tab per session, whichever message a search opened it at.
    var tabKey: String { runnerID + " " + sessionId }
}
