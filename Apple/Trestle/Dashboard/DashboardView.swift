import SwiftUI
import TrestleKit

/// Every runner's sessions in one window: the sidebar's places, the list, search across every
/// runner, and starting a session (§11 of the plan).
struct DashboardView: View {
    @Environment(RunnersStore.self) private var runners
    @Environment(SessionTabs.self) private var tabs
    @Environment(\.openWindow) private var openWindow
    @State private var model = DashboardModel()
    @FocusState private var isSearchFocused: Bool
    #if os(iOS)
    /// At a compact width, such as on iPhone, the list comes first, with what needs you at its top,
    /// and the sidebar's places are back from it.
    @State private var compactColumn = NavigationSplitViewColumn.detail
    @State private var isShowingPhoneList = true
    @Environment(\.horizontalSizeClass) private var sizeClass
    #endif

    var body: some View {
        panes
        #if os(macOS)
        .searchable(text: $model.query, placement: .toolbar, prompt: "Search All Runners")
        .searchFocused($isSearchFocused)
        .toolbar { toolbar }
        #endif
        .focusedSceneValueInFront(
            \.sessionCommands, SessionCommands(model: model, links: runners.links, ids: model.selection, tabs: tabs, openWindow: openWindow)
        )
        .focusedSceneValueInFront(\.isEditingDashboardText, isSearchFocused || model.renamingSessionID != nil)
        #if os(macOS)
        .frame(minWidth: 760, minHeight: 480)
        .background(DashboardTabWindow(tabs: tabs))
        .background(TabBarSourceWindow(tabs: tabs, source: nil))
        #endif
        .onChange(of: model.query) { search() }
        .onChange(of: model.place) { search() }
        .onChange(of: model.lineId) { search() }
        .onChange(of: model.days) { search() }
        .onChange(of: model.isSearchFocused) { _, focused in
            if focused { isSearchFocused = true }
        }
        .onChange(of: isSearchFocused) { _, focused in
            model.isSearchFocused = focused
        }
        .onChange(of: model.isStartingSession) { _, starting in
            guard starting else { return }
            model.isStartingSession = false
            newSession()
        }
        .confirmationDialog(deleteTitle, isPresented: isPresent($model.deleting), titleVisibility: .visible) {
            Button("Delete", role: .destructive) {
                let items = model.deleting
                model.perform { try await SessionOrganizer.delete(items) }
            }
        } message: {
            Text(deleteWarning)
        }
        .alert("Something Went Wrong", isPresented: isPresent($model.failure)) {
            Button("OK") { model.failure = nil }
        } message: {
            Text(model.failure ?? "")
        }
    }

    @ViewBuilder private var panes: some View {
        #if os(macOS)
        DashboardPanes(model: model)
        #else
        if UIDevice.current.userInterfaceIdiom == .phone {
            // One stack a phone moves through a screen at a time, with the system's slide and back
            // swipe: the places, the sessions there, and the session in front. A split view folded
            // into a stack with a stack of its own inside went back two screens at once.
            NavigationStack(path: phonePath) {
                DashboardSidebar(model: model, selection: phoneSidebarSelection)
                    .navigationTitle("Trestle")
                    .navigationDestination(for: PhoneScreen.self) { screen in
                        switch screen {
                        case .sessions: list
                        case .tab(let tab): TabScreen(tab: tab)
                        }
                    }
            }
        } else {
            // The toolbar goes on a column, since iPadOS shows none put on the split view as a whole.
            NavigationSplitView(preferredCompactColumn: $compactColumn) {
                DashboardSidebar(model: model, selection: sidebarSelection)
            } detail: {
                list
            }
        }
        #endif
    }

    #if os(iOS)
    private var list: some View {
        SessionListView(model: model)
            // On the list's column, since at a compact width one on the split view goes with the
            // sidebar, a screen back from the list.
            .searchable(text: $model.query, placement: .toolbar, prompt: "Search All Runners")
            .searchFocused($isSearchFocused)
            .toolbar { toolbar }
            // A large title would sit under the tab bar.
            .navigationBarTitleDisplayMode(.inline)
            .showsTabBar()
            .quickSwitcher(isDashboard: true)
    }

    private enum PhoneScreen: Hashable {
        case sessions
        case tab(WindowTabs.Tab)
    }

    /// The sessions where the places point, which a phone opens on, and the tab in front above them.
    private var phonePath: Binding<[PhoneScreen]> {
        Binding {
            (isShowingPhoneList ? [.sessions] : []) + (tabs.window.front == .dashboard ? [] : [.tab(tabs.window.front)])
        } set: { path in
            isShowingPhoneList = path.contains(.sessions)
            if case .tab(let tab) = path.last { tabs.window.front = tab } else { tabs.window.front = .dashboard }
        }
    }

    /// Nothing shows as chosen among the places, which are in front only when the sessions aren't,
    /// so choosing the one shown already opens it again.
    private var phoneSidebarSelection: Binding<SidebarPlace?> {
        Binding {
            nil
        } set: { place in
            guard let place else { return }
            model.place = place
            isShowingPhoneList = true
        }
    }

    /// At a compact width, the sidebar's places are a list leading to the sessions, so none shows as
    /// chosen while the list is in front, and choosing the one shown already opens it again. Going
    /// back to the places leaves the sessions where they were.
    private var sidebarSelection: Binding<SidebarPlace?> {
        Binding {
            sizeClass == .compact && compactColumn == .sidebar ? nil : model.place
        } set: { place in
            if let place {
                model.place = place
                compactColumn = .detail
            } else if sizeClass != .compact {
                model.place = .all
            }
        }
    }
    #endif

    @ToolbarContentBuilder private var toolbar: some ToolbarContent {
        ToolbarItem {
            NoticesButton()
        }
        ToolbarSpacer(.fixed)
        ToolbarItem {
            DashboardFilters(model: model)
        }
        ToolbarItem {
            Button("New Session", systemImage: "square.and.pencil") { newSession() }
                .help("Start a session (⌘N)")
        }
    }

    /// A draft tab on the runner and project the sidebar points at.
    private func newSession() {
        tabs.newSession(at: DraftPlace(runnerID: model.placeRunnerID, path: placeProjectPath), with: openWindow)
    }

    private var placeProjectPath: String? {
        guard let (runnerID, projectId) = model.place.project else { return nil }
        return runners.links.first { $0.id == runnerID }?.sessions.project(projectId)?.path
    }

    private var deleteTitle: String {
        model.deleting.count == 1 ? "Delete “\(model.deleting[0].title)”?" : "Delete \(model.deleting.count) Sessions?"
    }

    private var deleteWarning: String {
        let imported = model.deleting.filter { $0.summary.importedFrom != nil }.count
        return if imported == 0 {
            "This deletes it in its harness too, and can't be undone."
        } else if imported == model.deleting.count {
            "This deletes the copy Trestle imported, and nothing where it came from."
        } else {
            "This deletes each one in its harness too, and the copies Trestle imported, and can't be undone."
        }
    }

    private func search() {
        model.search.run(model.query, in: runners.links) { model.searchFilter(for: $0) }
    }

    private func isPresent<Value>(_ value: Binding<Value?>) -> Binding<Bool> {
        Binding(get: { value.wrappedValue != nil }, set: { if !$0 { value.wrappedValue = nil } })
    }

    private func isPresent(_ items: Binding<[SessionItem]>) -> Binding<Bool> {
        Binding(get: { !items.wrappedValue.isEmpty }, set: { if !$0 { items.wrappedValue = [] } })
    }
}
