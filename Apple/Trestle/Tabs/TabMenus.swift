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

#if os(iOS)
import SwiftUI
import UIKit

/// The commands for an iPad window's tabs, with Safari's shortcuts, for a hardware keyboard.
/// ⌃Tab isn't one of them, since iPadOS takes it to move the focus first.
struct TabMenus: Commands {
    @FocusedValue(\.windowTabs) private var tabs

    var body: some Commands {
        // In place of the system's Close, which takes ⌘W for the whole window.
        CommandGroup(replacing: .saveItem) {
            Button("Close Tab") {
                guard let tabs else { return }
                tabs.window.close(tabs.window.front)
            }
            .keyboardShortcut("w")
            .disabled(tabs == nil || tabs?.window.front == .dashboard)
            Button("Close Window", action: closeWindow)
                .keyboardShortcut("w", modifiers: [.command, .shift])
        }
        CommandGroup(before: .windowArrangement) {
            Button("Show Dashboard") { tabs?.window.front = .dashboard }
                .keyboardShortcut("0")
            Button("Show Next Tab") { tabs?.window.selectNeighbor(1) }
                .keyboardShortcut("]", modifiers: [.command, .shift])
            Button("Show Previous Tab") { tabs?.window.selectNeighbor(-1) }
                .keyboardShortcut("[", modifiers: [.command, .shift])
            Divider()
            ForEach(1 ..< 9) { number in
                Button("Select Tab \(number)") { tabs?.window.select(at: number - 1) }
                    .keyboardShortcut(KeyEquivalent(Character(String(number))))
            }
            Button("Select Last Tab") {
                guard let tabs else { return }
                tabs.window.select(at: tabs.window.tabs.count - 1)
            }
            .keyboardShortcut("9")
            Divider()
        }
    }

    /// The window in front, which iPadOS keeps from its own Close once it's replaced.
    private func closeWindow() {
        let scene = UIApplication.shared.connectedScenes
            .compactMap { $0 as? UIWindowScene }
            .first { $0.activationState == .foregroundActive && $0.keyWindow != nil }
        guard let scene else { return }
        UIApplication.shared.requestSceneSessionDestruction(scene.session, options: nil)
    }
}
#endif
