#if os(iOS)
import SwiftUI
import TrestleKit

extension View {
    /// The window's tabs as a menu from the screen's title, as Locus Git Gui switches repositories
    /// on iPhone. At a compact width it takes the tab bar's place. In a narrow iPad window, a session
    /// or a new session also gets a button back to the dashboard, which stays open behind it.
    func quickSwitcher(isDashboard: Bool = false) -> some View {
        modifier(QuickSwitcher(isDashboard: isDashboard))
    }
}

private struct QuickSwitcher: ViewModifier {
    let isDashboard: Bool

    @Environment(SessionTabs.self) private var tabs
    @Environment(RunnersStore.self) private var runners
    @Environment(\.horizontalSizeClass) private var sizeClass
    @Environment(\.openWindow) private var openWindow
    @AppStorage(TranscriptTextSize.key) private var textSize = TranscriptTextSize.standard

    // The menu shows at every width, since an empty one still draws its arrow, and a modifier added
    // or taken away as the width changes would make the screen again, transcript and all.
    func body(content: Content) -> some View {
        content
            .toolbarTitleMenu { menu }
            .toolbar {
                // A phone pushes the session, and has the navigation stack's own back button.
                if isCompact, !isDashboard, UIDevice.current.userInterfaceIdiom != .phone {
                    ToolbarItem(placement: .topBarLeading) {
                        Button("Dashboard", systemImage: "chevron.backward") { tabs.window.front = .dashboard }
                    }
                }
            }
    }

    private var isCompact: Bool { sizeClass == .compact }

    @ViewBuilder
    private var menu: some View {
        Picker("Open Sessions", selection: Binding(get: { tabs.window.front }, set: { tabs.window.front = $0 })) {
            ForEach(tabs.window.tabs, id: \.self) { tab in
                label(of: tab).tag(tab)
            }
        }
        .pickerStyle(.inline)
        Section {
            Button("New Session", systemImage: "square.and.pencil") {
                tabs.newSession(at: newSessionPlace, with: openWindow)
            }
            if !isDashboard {
                Button("Close Session", systemImage: "xmark") { tabs.window.close(tabs.window.front) }
            }
            if tabs.window.tabs.count > 2 {
                Button("Close Other Sessions", systemImage: "xmark.square") {
                    tabs.window.closeAll(except: tabs.window.front)
                }
            }
        }
        if isCompact, !isDashboard {
            // A phone's toolbar has no room for the size control the iPad shows.
            ControlGroup("Text Size") {
                Button("Smaller", systemImage: "textformat.size.smaller") { textSize -= 1 }
                    .disabled(textSize <= TranscriptTextSize.range.lowerBound)
                Button("Bigger", systemImage: "textformat.size.larger") { textSize += 1 }
                    .disabled(textSize >= TranscriptTextSize.range.upperBound)
            }
        }
    }

    private func label(of tab: WindowTabs.Tab) -> some View {
        let status = runners.status(of: tab)
        return Label {
            Text(runners.title(of: tab))
            if let detail = detail(of: tab, status: status) { Text(detail) }
        } icon: {
            Image(systemName: tab == .dashboard ? "rectangle.stack" : status.name?.systemImage ?? "bubble.left")
        }
    }

    /// The runner, and the session's status when it has one, as the tab bar's symbol would say.
    private func detail(of tab: WindowTabs.Tab, status: SessionStatus) -> String? {
        guard let reference = tab.session else { return nil }
        let runner = runners.links.first { $0.id == reference.runnerID }?.name
        return [runner, status.name?.title].compactMap(\.self).joined(separator: " · ")
    }

    /// Where the session in front runs, as the tab bar's + starts one.
    private var newSessionPlace: DraftPlace {
        guard let reference = tabs.window.front.session else { return DraftPlace() }
        return DraftPlace(runnerID: reference.runnerID, path: runners.summary(of: reference)?.cwd)
    }
}
#endif
