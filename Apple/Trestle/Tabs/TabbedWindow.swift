#if os(iOS)
import SwiftUI

/// An iPad window: the dashboard and the sessions opened from it as tabs, as the Mac's window tabs
/// are, in a bar the app draws, since iPadOS has no window tabs. Each screen puts the bar under its
/// own toolbar, as the Mac's tab bar sits under the window's toolbar.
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
    /// The tabs most recently in front first, so a phone keeps only the last few screens it showed.
    @State private var recent: [WindowTabs.Tab] = []
    @Environment(\.horizontalSizeClass) private var sizeClass
    /// A phone keeps tabs open behind the quick switcher without a bar to see them in, so they pile
    /// up, and each kept screen holds a web view following its session.
    private static let screensKeptAtCompactWidth = 4

    init(value: Binding<WindowTabs?>) {
        _value = value
        // A window's value is nil when it's new, and when the one iPadOS saved can't be read, such
        // as one saved by an earlier build.
        _tabs = State(initialValue: SessionTabs(window: value.wrappedValue ?? WindowTabs()))
    }

    var body: some View {
        screens
        .environment(tabs)
        .focusedSceneValue(\.windowTabs, tabs)
        .sheet(isPresented: $tabs.isShowingSettings) {
            RunnersWindow()
        }
        .onChange(of: tabs.window, initial: true) { value = tabs.window }
        .onChange(of: tabs.window.front, initial: true) { cameForward(tabs.window.front) }
        .onChange(of: tabs.window.tabs) {
            made.formIntersection(tabs.window.tabs)
            recent.removeAll { !tabs.window.tabs.contains($0) }
        }
    }

    private func cameForward(_ tab: WindowTabs.Tab) {
        made.insert(tab)
        recent.removeAll { $0 == tab }
        recent.insert(tab, at: 0)
        guard sizeClass == .compact else { return }
        let kept = Set(recent.prefix(Self.screensKeptAtCompactWidth))
        made = made.filter { $0 == .dashboard || kept.contains($0) }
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
                SessionWindow(reference: reference).showsTabBar()
            }
        case .draft(let id):
            NavigationStack {
                DraftWindow(reference: Binding(get: { nil }, set: { started in
                    if let started { tabs.window.started(id, as: started) }
                }))
                .showsTabBar()
            }
        }
    }
}

extension FocusedValues {
    /// The iPad window's tabs, for the menu bar's commands.
    @Entry var windowTabs: SessionTabs?
}
#endif
