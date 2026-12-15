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
    @FocusState private var isSearchFocused: Bool

    init(seen: SeenSessions) {
        _model = State(initialValue: DashboardModel(seen: seen))
    }

    var body: some View {
        NavigationSplitView {
            DashboardSidebar(model: model)
        } detail: {
            SessionListView(model: model, selection: $selection)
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

    private func isPresent<Value>(_ value: Binding<Value?>) -> Binding<Bool> {
        Binding(get: { value.wrappedValue != nil }, set: { if !$0 { value.wrappedValue = nil } })
    }
}
