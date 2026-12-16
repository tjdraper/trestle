#if os(macOS)
import AppKit
import SwiftUI

/// Makes a session's window one of the session tabs, shows its status on its tab, and says whether
/// a person is reading it: its tab is the selected one, in the active window. A window left on
/// screen behind another doesn't count, as in Messages.
struct SessionTabWindow: NSViewRepresentable {
    let tabs: SessionTabs
    let reference: SessionReference
    let status: SessionStatus
    let isSeen: (Bool) -> Void

    func makeNSView(context _: Context) -> SessionTabWindowView {
        SessionTabWindowView(tabs: tabs, reference: reference)
    }

    func updateNSView(_ view: SessionTabWindowView, context _: Context) {
        view.isSeen = isSeen
        view.status = status
    }
}

final class SessionTabWindowView: NSView {
    private let tabs: SessionTabs
    private let reference: SessionReference
    var isSeen: ((Bool) -> Void)?
    var status = SessionStatus.none {
        didSet { if status != oldValue { showStatus() } }
    }
    private var watching: [Task<Void, Never>] = []
    private var wasSeen: Bool?

    init(tabs: SessionTabs, reference: SessionReference) {
        self.tabs = tabs
        self.reference = reference
        super.init(frame: .zero)
    }

    @available(*, unavailable)
    required init?(coder _: NSCoder) { fatalError("not used") }

    override func viewDidMoveToWindow() {
        super.viewDidMoveToWindow()
        for task in watching { task.cancel() }
        watching = []
        guard let window else { return }
        window.tabbingIdentifier = SessionTabs.tabbingIdentifier
        let windowChanges: [Notification.Name] = [
            NSWindow.didChangeOcclusionStateNotification, NSWindow.didBecomeKeyNotification,
            NSWindow.didResignKeyNotification, NSWindow.didMiniaturizeNotification,
            NSWindow.didDeminiaturizeNotification, NSWindow.willCloseNotification,
        ]
        for name in windowChanges { watch(name, from: window) }
        for name in [NSApplication.didBecomeActiveNotification, NSApplication.didResignActiveNotification] {
            watch(name, from: NSApp)
        }
        showStatus()
        // Once SwiftUI has put the window on screen, since a tab joins a window that's showing.
        DispatchQueue.main.async { [weak self] in
            guard let self, let window = self.window else { return }
            tabs.register(window, for: reference)
            checkSeen()
        }
    }

    private func watch(_ name: Notification.Name, from object: some AnyObject & Sendable) {
        let changes = NotificationCenter.default.notifications(named: name, object: object).map { _ in () }
        watching.append(Task { [weak self, weak window] in
            for await _ in changes {
                if name == NSWindow.willCloseNotification, let window { self?.tabs.unregister(window) }
                self?.checkSeen()
            }
        })
    }

    private func checkSeen() {
        guard let window else { return }
        let seen = NSApp.isActive && window.isKeyWindow && window.occlusionState.contains(.visible)
            && (window.tabGroup?.selectedWindow ?? window) === window
        guard seen != wasSeen else { return }
        wasSeen = seen
        isSeen?(seen)
    }

    private func showStatus() {
        guard let tab = window?.tab else { return }
        guard let name = status.name else {
            tab.accessoryView = nil
            return
        }
        let symbol = NSImageView(image: NSImage(systemSymbolName: name.systemImage, accessibilityDescription: name.title) ?? NSImage())
        symbol.symbolConfiguration = .init(pointSize: 10, weight: .semibold)
        symbol.contentTintColor = switch status {
        case .working: .systemBlue
        case .needsYou: .systemOrange
        case .problem: .systemRed
        case .unread: .controlAccentColor
        case .inTerminal, .none: .secondaryLabelColor
        }
        symbol.toolTip = name.title
        tab.accessoryView = symbol
    }
}

/// Makes the dashboard's window one of the tabs sessions open beside.
struct DashboardTabWindow: NSViewRepresentable {
    let tabs: SessionTabs

    func makeNSView(context _: Context) -> NSView { DashboardTabWindowView(tabs: tabs) }
    func updateNSView(_: NSView, context _: Context) {
        // It only joins the tabs, once it has a window.
    }

    private final class DashboardTabWindowView: NSView {
        private let tabs: SessionTabs

        init(tabs: SessionTabs) {
            self.tabs = tabs
            super.init(frame: .zero)
        }

        @available(*, unavailable)
        required init?(coder _: NSCoder) { fatalError("not used") }

        override func viewDidMoveToWindow() {
            super.viewDidMoveToWindow()
            guard let window else { return }
            window.tabbingIdentifier = SessionTabs.tabbingIdentifier
            // SwiftUI keeps a single window scene out of tabs, which Merge All Windows and
            // dragging a tab onto it then respect.
            window.tabbingMode = .automatic
            DispatchQueue.main.async { [weak self, weak window] in
                guard let self, let window else { return }
                tabs.registerDashboard(window)
            }
        }
    }
}
#endif
