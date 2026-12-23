import SwiftUI

extension View {
    /// Makes new sessions opened from this tab start like it, from the menu bar and, on the Mac, from
    /// the tab bar's +.
    func newSessionsStart(like source: NewSessionSource?, in tabs: SessionTabs) -> some View {
        focusedSceneValueInFront(\.newSessionSource, source)
        #if os(macOS)
            .background {
                // Not for a draft still working out its place from the tab before it.
                if let source { TabBarSourceWindow(tabs: tabs, source: source) }
            }
        #endif
    }
}

#if os(macOS)
/// Tells the tabs what the tab bar's + starts a session like, each time this window gets the
/// keyboard. A focused value can't, since the new tab's window has taken the focus by the time its
/// draft appears. The dashboard has no source, so a session from its + starts with the defaults.
struct TabBarSourceWindow: NSViewRepresentable {
    let tabs: SessionTabs
    let source: NewSessionSource?

    func makeNSView(context _: Context) -> TabBarSourceView { TabBarSourceView(tabs: tabs) }

    func updateNSView(_ view: TabBarSourceView, context _: Context) {
        view.source = source
    }

    final class TabBarSourceView: NSView {
        private let tabs: SessionTabs
        var source: NewSessionSource?

        init(tabs: SessionTabs) {
            self.tabs = tabs
            super.init(frame: .zero)
        }

        @available(*, unavailable)
        required init?(coder _: NSCoder) { fatalError("not used") }

        override func viewDidMoveToWindow() {
            super.viewDidMoveToWindow()
            NotificationCenter.default.removeObserver(self, name: NSWindow.didBecomeKeyNotification, object: nil)
            guard let window else { return }
            NotificationCenter.default.addObserver(
                self, selector: #selector(becameKey), name: NSWindow.didBecomeKeyNotification, object: window
            )
            // A draft's tab becomes the session's without its window becoming key again.
            if window.isKeyWindow { becameKey() }
        }

        @objc private func becameKey() {
            tabs.tabBarSource = { [weak self] in self?.source }
        }
    }
}
#endif
