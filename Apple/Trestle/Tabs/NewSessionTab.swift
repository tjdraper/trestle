import SwiftUI

/// What the tab bar's + button opens: New Session in a tab of its own, which the session replaces
/// once it starts. E5 makes it a draft tab with the composer.
struct NewSessionTab: View {
    let tabs: SessionTabs
    @Environment(\.openWindow) private var openWindow

    var body: some View {
        NewSessionSheet(runnerID: nil, projectPath: nil) { tabs.open($0, with: openWindow) }
            .navigationTitle("New Session")
            #if os(macOS)
            .background(JoinsSessionTabs())
            #endif
    }
}

#if os(macOS)
/// Lets the tab be merged and dragged among the session tabs, as theirs are.
private struct JoinsSessionTabs: NSViewRepresentable {
    func makeNSView(context _: Context) -> NSView { JoinsSessionTabsView() }
    func updateNSView(_: NSView, context _: Context) {
        // It only marks its window, once it has one.
    }

    private final class JoinsSessionTabsView: NSView {
        override func viewDidMoveToWindow() {
            super.viewDidMoveToWindow()
            window?.tabbingIdentifier = SessionTabs.tabbingIdentifier
        }
    }
}
#endif
