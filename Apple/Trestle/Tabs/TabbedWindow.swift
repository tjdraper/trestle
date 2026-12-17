#if os(iOS)
import SwiftUI

/// An iPad window: the dashboard and the sessions opened from it as tabs, as the Mac's window tabs
/// are, under a bar the app draws, since iPadOS has no window tabs.
///
/// A tab's screen is made the first time it comes forward and kept while another is in front, so a
/// session keeps its transcript and where it was scrolled to. A tab behind another is disabled,
/// which keeps its buttons' shortcuts, such as Return in the bar, from reaching it.
struct TabbedWindow: View {
    @Binding var value: WindowTabs?
    @State private var tabs: SessionTabs
    /// Tabs restored after quitting are made only once they come forward, rather than each
    /// following its session at launch.
    @State private var made: Set<WindowTabs.Tab> = []

    init(value: Binding<WindowTabs?>) {
        _value = value
        // A window's value is nil when it's new, and when the one iPadOS saved can't be read, such
        // as one saved by an earlier build.
        _tabs = State(initialValue: SessionTabs(window: value.wrappedValue ?? WindowTabs()))
    }

    var body: some View {
        // Above the screens rather than in their safe area, which their navigation bars ignore.
        VStack(spacing: 0) {
            // A window holding only the dashboard needs no bar, as Safari shows none for one tab.
            if tabs.window.tabs.count > 1 {
                TabBar(tabs: tabs)
            }
            screens
        }
        .environment(tabs)
        .focusedSceneValue(\.windowTabs, tabs)
        .sheet(isPresented: $tabs.isShowingSettings) {
            RunnersWindow()
        }
        .onChange(of: tabs.window, initial: true) { value = tabs.window }
        .onChange(of: tabs.window.front, initial: true) { made.insert(tabs.window.front) }
        .onChange(of: tabs.window.tabs) { made.formIntersection(tabs.window.tabs) }
    }

    private var screens: some View {
        ZStack {
            ForEach(tabs.window.tabs.filter(made.contains), id: \.self) { tab in
                let isFront = tab == tabs.window.front
                screen(tab)
                    .environment(\.isFrontTab, isFront)
                    .disabled(!isFront)
                    .opacity(isFront ? 1 : 0)
                    .accessibilityHidden(!isFront)
                    .zIndex(isFront ? 1 : 0)
            }
        }
    }

    @ViewBuilder
    private func screen(_ tab: WindowTabs.Tab) -> some View {
        switch tab {
        case .dashboard:
            DashboardView()
        case .session(let reference):
            NavigationStack {
                SessionWindow(reference: reference)
            }
        case .draft(let id):
            NavigationStack {
                DraftWindow(reference: Binding(get: { nil }, set: { started in
                    if let started { tabs.window.started(id, as: started) }
                }))
            }
        }
    }
}

extension FocusedValues {
    /// The iPad window's tabs, for the menu bar's commands.
    @Entry var windowTabs: SessionTabs?
}
#endif
