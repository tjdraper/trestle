#if os(iOS)
import SwiftUI
import TrestleKit
import UniformTypeIdentifiers

/// An iPad window's tabs, as Safari's tab bar shows them: tap to bring one forward, drag to
/// reorder, and close with its button or from its menu. The dashboard stays first, as a narrow tab
/// of its own, and the plus starts a session.
struct TabBar: View {
    let tabs: SessionTabs

    @Environment(RunnersStore.self) private var runners
    @Environment(\.openWindow) private var openWindow
    @State private var width: CGFloat = 0
    @State private var dragged: WindowTabs.Tab?
    @State private var isBesideWindowControls = false

    private static let narrowest: CGFloat = 150
    private static let height: CGFloat = 36

    var body: some View {
        HStack(spacing: 6) {
            dashboardTab
            ScrollView(.horizontal) {
                HStack(spacing: 4) {
                    ForEach(sessionTabs, id: \.self) { tab in
                        self.tab(tab)
                    }
                }
            }
            .scrollIndicators(.hidden)
            .onGeometryChange(for: CGFloat.self, of: \.size.width) { width = $0 }
            Button("New Session", systemImage: "plus") {
                withAnimation(.snappy) { tabs.newSession(at: newSessionPlace, with: openWindow) }
            }
            .labelStyle(.iconOnly)
            .font(.title3)
            .frame(width: Self.height, height: Self.height)
            .contentShape(.rect)
            .foregroundStyle(.secondary)
        }
        // A window that isn't full screen has its close, minimize, and arrange controls at the top
        // leading corner, which the bar's own views have to clear, as a navigation bar's do.
        .padding(.leading, isBesideWindowControls ? 8 : 0)
        .containerCornerOffset(.horizontal, sizeToFit: true)
        .padding(.horizontal, 10)
        .padding(.vertical, 4)
        .background(.bar)
        .onGeometryChange(
            for: Bool.self,
            of: { $0.containerCornerInsets.topLeading.width > 0 },
            action: { isBesideWindowControls = $0 }
        )
    }

    private var sessionTabs: [WindowTabs.Tab] { tabs.window.tabs.filter { $0 != .dashboard } }

    /// A new session from the bar starts where the session in front runs.
    private var newSessionPlace: DraftPlace {
        guard let reference = tabs.window.front.session else { return DraftPlace() }
        return DraftPlace(runnerID: reference.runnerID, path: summary(of: reference)?.cwd)
    }

    /// The tabs share the bar's width, scrolling once each would be too narrow to read.
    private var tabWidth: CGFloat {
        let count = CGFloat(sessionTabs.count)
        return max(Self.narrowest, (width - 4 * (count - 1)) / count)
    }

    private var dashboardTab: some View {
        let isFront = tabs.window.front == .dashboard
        return Button("Dashboard", systemImage: "rectangle.stack") { tabs.window.front = .dashboard }
            .labelStyle(.iconOnly)
            .font(.body.weight(isFront ? .semibold : .regular))
            .foregroundStyle(isFront ? .primary : .secondary)
            .frame(width: Self.height + 8, height: Self.height)
            .background { if isFront { frontBackground } }
            .contentShape(.rect)
            .accessibilityAddTraits(isFront ? .isSelected : [])
    }

    private func tab(_ tab: WindowTabs.Tab) -> some View {
        let isFront = tab == tabs.window.front
        let name = title(of: tab)
        return ZStack(alignment: .leading) {
            HStack(spacing: 5) {
                status(of: tab)
                Text(name)
                    .font(.subheadline.weight(isFront ? .semibold : .regular))
                    .foregroundStyle(isFront ? .primary : .secondary)
                    .lineLimit(1)
            }
            .padding(.horizontal, Self.height)
            .frame(maxWidth: .infinity)
            if isFront {
                Button("Close \(name)", systemImage: "xmark") { close(tab) }
                    .labelStyle(.iconOnly)
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(.secondary)
                    .frame(width: Self.height, height: Self.height)
                    .contentShape(.rect)
            }
        }
        .frame(width: tabWidth, height: Self.height)
        .background { if isFront { frontBackground } }
        .contentShape(.rect)
        .onTapGesture { tabs.window.front = tab }
        .accessibilityElement(children: .contain)
        .accessibilityAddTraits(isFront ? [.isButton, .isSelected] : .isButton)
        .contextMenu {
            Button("Close Tab", systemImage: "xmark") { close(tab) }
            Button("Close Other Tabs", systemImage: "xmark.square") {
                withAnimation(.snappy) { tabs.window.closeAll(except: tab) }
            }
            .disabled(sessionTabs.count < 2)
        }
        .onDrag {
            dragged = tab
            return NSItemProvider(object: name as NSString)
        }
        .onDrop(of: [.text], delegate: TabDrop(over: tab, tabs: tabs, dragged: $dragged))
    }

    private var frontBackground: some View {
        RoundedRectangle(cornerRadius: 10)
            .fill(Color(uiColor: .secondarySystemGroupedBackground))
            .shadow(color: .black.opacity(0.12), radius: 2, y: 1)
    }

    @ViewBuilder
    private func status(of tab: WindowTabs.Tab) -> some View {
        if let reference = tab.session, let summary = summary(of: reference), let name = SessionStatus(summary).name {
            Image(systemName: name.systemImage)
                .font(.caption2.weight(.semibold))
                .foregroundStyle(SessionStatus(summary).color)
                .accessibilityLabel(name.title)
        }
    }

    private func title(of tab: WindowTabs.Tab) -> String {
        switch tab {
        case .dashboard: "Dashboard"
        case .draft: "New Session"
        case .session(let reference):
            summary(of: reference).flatMap { $0.title?.trimmingCharacters(in: .whitespacesAndNewlines) }
                .flatMap { $0.isEmpty ? nil : $0 } ?? "Untitled Session"
        }
    }

    private func summary(of reference: SessionReference) -> SessionSummary? {
        runners.links.first { $0.id == reference.runnerID }?.sessions.byID[reference.sessionId]
    }

    private func close(_ tab: WindowTabs.Tab) {
        withAnimation(.snappy) { tabs.window.close(tab) }
    }
}

extension View {
    /// Puts the window's tab bar under the screen's toolbar, as Safari's sits under its own, with
    /// the screen below both.
    func showsTabBar() -> some View {
        modifier(TabBarBelowToolbar())
    }
}

private struct TabBarBelowToolbar: ViewModifier {
    @Environment(SessionTabs.self) private var tabs

    func body(content: Content) -> some View {
        content.safeAreaInset(edge: .top, spacing: 0) {
            // A window holding only the dashboard needs no bar, as Safari shows none for one tab.
            if tabs.window.tabs.count > 1 {
                TabBar(tabs: tabs)
            }
        }
    }
}

/// Moves the dragged tab along as it passes over the others, as Safari's do.
private struct TabDrop: DropDelegate {
    let over: WindowTabs.Tab
    let tabs: SessionTabs
    @Binding var dragged: WindowTabs.Tab?

    /// Only this window's own tabs, not text dragged in from elsewhere.
    func validateDrop(info _: DropInfo) -> Bool {
        dragged != nil
    }

    func dropEntered(info _: DropInfo) {
        guard let dragged else { return }
        withAnimation(.snappy) { tabs.window.move(dragged, to: over) }
    }

    func dropUpdated(info _: DropInfo) -> DropProposal? {
        DropProposal(operation: .move)
    }

    func performDrop(info _: DropInfo) -> Bool {
        dragged = nil
        return true
    }
}
#endif
