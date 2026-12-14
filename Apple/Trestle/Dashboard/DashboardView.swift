import SwiftUI
import TrestleKit

/// Every runner's sessions in one window: the sidebar's places, the list, search across every
/// runner, and starting a session (§11 of the plan).
struct DashboardView: View {
    @Environment(RunnersStore.self) private var runners
    @Environment(\.openWindow) private var openWindow
    @State private var model: DashboardModel
    @State private var selection: Set<String> = []
    @State private var isStartingSession = false
    @State private var renaming: (item: SessionItem, title: String)?
    @State private var newFolder: (items: [SessionItem], name: String)?
    @FocusState private var isSearchFocused: Bool

    init(seen: SeenSessions) {
        _model = State(initialValue: DashboardModel(seen: seen))
    }

    var body: some View {
        NavigationSplitView {
            DashboardSidebar(model: model, items: items)
        } detail: {
            SessionListView(
                model: model,
                selection: $selection,
                onRename: { renaming = ($0, $0.summary.title ?? "") },
                onNewFolder: { newFolder = ($0, "") }
            )
        }
        .searchable(text: $model.query, placement: .toolbar, prompt: "Search All Runners")
        .searchFocused($isSearchFocused)
        .background {
            // A toolbar search field takes no shortcut of its own.
            Button("Find") { isSearchFocused = true }
                .keyboardShortcut("f")
                .opacity(0)
                .accessibilityHidden(true)
        }
        .toolbar {
            ToolbarItem {
                DashboardFilters(model: model)
            }
            ToolbarItem {
                Button("New Session", systemImage: "square.and.pencil") { isStartingSession = true }
                    .help("Start a session")
                    .keyboardShortcut("n", modifiers: [.command, .shift])
            }
        }
        .frame(minWidth: 760, minHeight: 480)
        .onChange(of: model.query) { search() }
        .onChange(of: model.place) { search() }
        .onChange(of: model.lineId) { search() }
        .onChange(of: model.days) { search() }
        .sheet(isPresented: $isStartingSession) {
            NewSessionSheet(runnerID: model.placeRunnerID, projectPath: placeProjectPath) { openWindow(value: $0) }
        }
        .alert("Rename Session", isPresented: isPresent($renaming)) {
            TextField("Title", text: Binding(get: { renaming?.title ?? "" }, set: { renaming?.title = $0 }))
            Button("Rename") { rename() }
            Button("Cancel", role: .cancel) { renaming = nil }
        } message: {
            Text("The title is the harness's own, so a terminal shows it too.")
        }
        .alert("New Folder", isPresented: isPresent($newFolder)) {
            TextField("Name", text: Binding(get: { newFolder?.name ?? "" }, set: { newFolder?.name = $0 }))
            Button("Create") { moveToNewFolder() }
            Button("Cancel", role: .cancel) { newFolder = nil }
        }
        .alert("Something Went Wrong", isPresented: isPresent($model.failure)) {
            Button("OK") { model.failure = nil }
        } message: {
            Text(model.failure ?? "")
        }
    }

    private var placeProjectPath: String? {
        guard case let .project(runnerID, projectId) = model.place else { return nil }
        return runners.links.first { $0.id == runnerID }?.sessions.project(projectId)?.path
    }

    private func search() {
        model.search.run(model.query, in: runners.links) { model.searchFilter(for: $0) }
    }

    /// The sessions with these IDs, from every runner's list.
    private func items(_ ids: Set<String>) -> [SessionItem] {
        runners.links.flatMap { link in
            link.sessions.byID.values
                .filter { ids.contains(SessionItem.id(runnerID: link.id, sessionId: $0.sessionId)) }
                .map { SessionItem(link: link, summary: $0) }
        }
    }

    private func rename() {
        guard let renaming else { return }
        let title = renaming.title.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !title.isEmpty, title != renaming.item.summary.title else { return }
        model.perform { try await SessionOrganizer.rename(renaming.item, to: title) }
    }

    private func moveToNewFolder() {
        guard let newFolder else { return }
        let name = newFolder.name.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !name.isEmpty else { return }
        model.perform { try await SessionOrganizer.move(newFolder.items, toFolderNamed: name) }
    }

    private func isPresent<Value>(_ value: Binding<Value?>) -> Binding<Bool> {
        Binding(get: { value.wrappedValue != nil }, set: { if !$0 { value.wrappedValue = nil } })
    }
}
