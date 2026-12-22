#if os(iOS)
import SwiftUI
import UIKit

/// An iPad window: the dashboard and the sessions opened from it as tabs, as the Mac's window tabs
/// are, in a bar the app draws, since iPadOS has no window tabs. Each screen puts the bar under its
/// own toolbar, as the Mac's tab bar sits under the window's toolbar.
///
/// A tab's screen is made the first time it comes forward and kept while another is in front, so a
/// session keeps its transcript and where it was scrolled to. A tab behind another is disabled,
/// which keeps its buttons' shortcuts, such as Return in the bar, from reaching it.
///
/// An iPhone has the dashboard alone, which pushes the session in front onto its navigation stack,
/// as a phone's lists do. Its tabs are the sessions the quick switcher moves between.
struct TabbedWindow: View {
    @Binding var value: WindowTabs?
    @State private var tabs: SessionTabs
    /// Tabs restored after quitting are made only once they come forward, rather than each
    /// following its session at launch.
    @State private var made: Set<WindowTabs.Tab> = []
    private let isPhone = UIDevice.current.userInterfaceIdiom == .phone

    init(value: Binding<WindowTabs?>) {
        _value = value
        // A window's value is nil when it's new, and when the one iPadOS saved can't be read, such
        // as one saved by an earlier build.
        _tabs = State(initialValue: SessionTabs(window: value.wrappedValue ?? WindowTabs()))
    }

    var body: some View {
        Group {
            if isPhone {
                DashboardView()
            } else {
                screens
            }
        }
        .environment(tabs)
        .modifier(OpensTappedNotifications(tabs: tabs))
        .modifier(OpensSessionLinks(tabs: tabs))
        .focusedSceneValue(\.windowTabs, tabs)
        .sheet(isPresented: $tabs.isShowingSettings) {
            RunnersWindow()
        }
        .onChange(of: tabs.window, initial: true) { value = tabs.window }
        .onChange(of: tabs.window.front, initial: true) { made.insert(tabs.window.front) }
        .onChange(of: tabs.window.tabs) {
            made.formIntersection(tabs.window.tabs)
            tabs.kept.keep(only: tabs.window.tabs)
        }
        .onDisappear { tabs.kept.keep(only: []) }
        .graysDarkWindow()
    }

    private var screens: some View {
        ZStack {
            ForEach(tabs.window.tabs.filter(made.contains), id: \.self) { tab in
                let isFront = tab == tabs.window.front
                Group {
                    if tab == .dashboard {
                        DashboardView()
                    } else {
                        NavigationStack {
                            TabScreen(tab: tab).showsTabBar()
                        }
                    }
                }
                .environment(\.isFrontTab, isFront)
                .disabled(!isFront)
                .opacity(isFront ? 1 : 0)
                .accessibilityHidden(!isFront)
                .zIndex(isFront ? 1 : 0)
            }
        }
    }
}

/// A session's or a new session's screen, in an iPad tab or pushed onto an iPhone's dashboard.
struct TabScreen: View {
    let tab: WindowTabs.Tab
    @Environment(SessionTabs.self) private var tabs

    var body: some View {
        switch tab {
        case .dashboard:
            EmptyView()
        case .session(let reference):
            SessionWindow(reference: reference)
        case .draft(let id):
            DraftWindow(
                reference: Binding(get: { nil }, set: { started in
                    if let started { tabs.window.started(id, as: started) }
                }),
                keptPrompt: tab.keptKey.map(tabs.kept.draft(for:))
            )
        }
    }
}

extension FocusedValues {
    /// The iPad window's tabs, for the menu bar's commands.
    @Entry var windowTabs: SessionTabs?
}
#endif
