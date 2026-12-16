#if os(macOS)
import AppKit
import SwiftUI

/// The Window menu's commands for moving between the dashboard and the session tabs. macOS adds
/// its own for the tab bar, such as Show Next Tab, Move Tab to New Window, and Merge All Windows.
struct TabMenus: Commands {
    let tabs: SessionTabs
    @Environment(\.openWindow) private var openWindow

    var body: some Commands {
        CommandGroup(before: .windowList) {
            Button("Show Dashboard") { tabs.showDashboard(with: openWindow) }
                .keyboardShortcut("0")
            // Brings back the first run, to finish a step that was skipped or to pair a runner.
            Button("Welcome to Trestle") { openWindow(id: FirstRunGate.windowID) }
            Divider()
            ForEach(1 ..< 9) { number in
                Button("Select Tab \(number)") { select { $0.indices.contains(number - 1) ? $0[number - 1] : nil } }
                    .keyboardShortcut(KeyEquivalent(Character(String(number))))
            }
            Button("Select Last Tab") { select(\.last) }
                .keyboardShortcut("9")
            Divider()
        }
    }

    private func select(_ tab: ([NSWindow]) -> NSWindow?) {
        tab(tabs.frontTabs)?.makeKeyAndOrderFront(nil)
    }
}
#endif
