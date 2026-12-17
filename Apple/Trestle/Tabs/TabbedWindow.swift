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
    /// How far a swipe from the leading edge has moved the session in front aside, uncovering the
    /// dashboard, as a navigation stack's back swipe does.
    @State private var backSwipe: CGFloat = 0
    @State private var width: CGFloat = 0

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
                let isUncovered = tab == .dashboard && backSwipe > 0
                screen(tab)
                    .environment(\.isFrontTab, isFront)
                    .disabled(!isFront)
                    .opacity(isFront || isUncovered ? 1 : 0)
                    .accessibilityHidden(!isFront)
                    .offset(x: isFront ? backSwipe : 0)
                    .shadow(color: .black.opacity(isFront && backSwipe > 0 ? 0.2 : 0), radius: 8)
                    .zIndex(isFront ? 1 : 0)
            }
        }
        .overlay(alignment: .leading) {
            if sizeClass == .compact, tabs.window.front != .dashboard {
                backSwipeEdge
            }
        }
        .onGeometryChange(for: CGFloat.self, of: \.size.width) { width = $0 }
    }

    /// A session at a compact width isn't pushed on a navigation stack, since several stay open
    /// behind the quick switcher, so the system's back swipe has nothing to go back to. This strip
    /// along the leading edge does it instead.
    private var backSwipeEdge: some View {
        Color.clear
            .frame(width: 16)
            .contentShape(.rect)
            .gesture(
                DragGesture(minimumDistance: 8, coordinateSpace: .global)
                    .onChanged { drag in
                        made.insert(.dashboard)
                        backSwipe = max(0, drag.translation.width)
                    }
                    .onEnded { drag in
                        let goesBack = drag.translation.width > width / 3 || drag.predictedEndTranslation.width > width / 2
                        guard goesBack else {
                            withAnimation(.snappy(duration: 0.25)) { backSwipe = 0 }
                            return
                        }
                        withAnimation(.snappy(duration: 0.25)) {
                            backSwipe = width
                        } completion: {
                            tabs.window.front = .dashboard
                            backSwipe = 0
                        }
                    }
            )
            .accessibilityHidden(true)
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
