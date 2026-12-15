#if os(macOS)
import AppKit
import SwiftUI

/// The sidebar and the list as two panes inside the window, under the toolbar and the tab bar. A
/// split view's sidebar runs the window's full height and pushes the tab bar to its right, so the
/// tabs would move whenever the dashboard's tab is selected. The sidebar draws the system's
/// sidebar material to look like one.
struct DashboardPanes: View {
    @Bindable var model: DashboardModel
    @SceneStorage("isSidebarShown") private var isSidebarShown = true
    @SceneStorage("sidebarWidth") private var sidebarWidth = 240.0
    /// The width when the drag started, while one's under way.
    @State private var dragStartWidth: Double?

    var body: some View {
        HStack(spacing: 0) {
            if isSidebarShown {
                DashboardSidebar(model: model)
                    .listStyle(.sidebar)
                    .labelStyle(SidebarLabelStyle())
                    .scrollContentBackground(.hidden)
                    // The list's pinned headers give it a hard edge under the toolbar, which lightens the
                    // toolbar over it. The same edge here keeps the toolbar one shade across.
                    .scrollEdgeEffectStyle(.hard, for: .top)
                    .background {
                        SidebarMaterial()
                            // The bare material lets more of the desktop through than a split view's sidebar does.
                            .overlay(Color(nsColor: .windowBackgroundColor).opacity(0.35))
                    }
                    .frame(width: sidebarWidth)
                    .transition(.move(edge: .leading))
                // No width of its own: nothing would paint a column under the toolbar and the tab bar,
                // and it would show there as a dark line.
                Color.clear
                    .frame(width: 0)
                    .overlay {
                        Rectangle()
                            .fill(.separator)
                            .frame(width: 1)
                            .overlay { resizeHandle }
                    }
                    // Above both lists, which would otherwise take the mouse before the handle.
                    .zIndex(1)
            }
            SessionListView(model: model)
                .frame(minWidth: 420, maxWidth: .infinity)
        }
        .toolbar {
            ToolbarItem(placement: .navigation) {
                Button(isSidebarShown ? "Hide Sidebar" : "Show Sidebar", systemImage: "sidebar.left") {
                    toggleSidebar()
                }
                .help(isSidebarShown ? "Hide the sidebar (⌃⌘S)" : "Show the sidebar (⌃⌘S)")
            }
        }
        .focusedSceneValue(\.toggleDashboardSidebar, DashboardSidebarToggle(isShown: isSidebarShown, toggle: toggleSidebar))
    }

    /// Wider than the divider, so it's easy to grab, as a split view's is. An AppKit view, since the
    /// sidebar's list is a table that takes the mouse before a SwiftUI gesture over it would.
    private var resizeHandle: some View {
        ResizeHandle { delta in
            let start = dragStartWidth ?? sidebarWidth
            dragStartWidth = start
            sidebarWidth = min(max(start + delta, 180), 400)
        } onEnd: {
            dragStartWidth = nil
        }
        .frame(width: 8)
    }

    private func toggleSidebar() {
        withAnimation { isSidebarShown.toggle() }
    }
}

/// View › Show or Hide Sidebar, while the dashboard's tab is in front.
struct DashboardSidebarToggle {
    let isShown: Bool
    let toggle: () -> Void
}

extension FocusedValues {
    @Entry var toggleDashboardSidebar: DashboardSidebarToggle?
}

/// Tints each row's icon with the accent color, as a split view's sidebar does, except on the
/// selected row, whose accent background would hide it.
private struct SidebarLabelStyle: LabelStyle {
    func makeBody(configuration: Configuration) -> some View {
        Label {
            configuration.title
        } icon: {
            TintedIcon(icon: configuration.icon)
        }
    }

    private struct TintedIcon: View {
        let icon: LabelStyleConfiguration.Icon
        @Environment(\.backgroundProminence) private var prominence

        var body: some View {
            icon.foregroundStyle(prominence == .increased ? AnyShapeStyle(.primary) : AnyShapeStyle(.tint))
        }
    }
}

/// Reports how far the mouse has moved sideways since the drag began.
private struct ResizeHandle: NSViewRepresentable {
    let onDrag: (Double) -> Void
    let onEnd: () -> Void

    func makeNSView(context _: Context) -> HandleView {
        HandleView()
    }

    func updateNSView(_ view: HandleView, context _: Context) {
        view.onDrag = onDrag
        view.onEnd = onEnd
    }

    final class HandleView: NSView {
        var onDrag: ((Double) -> Void)?
        var onEnd: (() -> Void)?
        private var startX: Double?

        override func resetCursorRects() {
            addCursorRect(bounds, cursor: .columnResize)
        }

        override func mouseDown(with event: NSEvent) {
            startX = event.locationInWindow.x
        }

        override func mouseDragged(with event: NSEvent) {
            guard let startX else { return }
            onDrag?(event.locationInWindow.x - startX)
        }

        override func mouseUp(with _: NSEvent) {
            startX = nil
            onEnd?()
        }
    }
}

/// The material a split view's sidebar draws behind its list.
private struct SidebarMaterial: NSViewRepresentable {
    func makeNSView(context _: Context) -> NSVisualEffectView {
        let view = NSVisualEffectView()
        view.material = .sidebar
        view.blendingMode = .behindWindow
        view.state = .followsWindowActiveState
        return view
    }

    func updateNSView(_: NSVisualEffectView, context _: Context) {
        // The material never changes.
    }
}
#endif
