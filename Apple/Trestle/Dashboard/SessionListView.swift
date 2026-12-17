import SwiftUI
import TrestleKit

/// The sessions where the sidebar points, through the filters: what needs you and what's pinned
/// first, then by day. While searching, the matches from every runner, best first.
struct SessionListView: View {
    @Environment(RunnersStore.self) private var runners
    @Environment(SessionTabs.self) private var tabs
    @Environment(\.openWindow) private var openWindow
    @Bindable var model: DashboardModel
    @State private var isAddingRunner = false
    #if os(iOS)
    @State private var answering: SessionItem?
    #endif

    var body: some View {
        List(selection: $model.selection) {
            if model.isSearching {
                searchResults
            } else {
                sections
            }
        }
        .contextMenu(forSelectionType: String.self) { ids in
            if !ids.isEmpty {
                SessionMenuButtons(commands: commands(ids))
            }
        } primaryAction: { ids in
            commands(ids).open()
        }
        .overlay { emptyState }
        .navigationTitle(title)
        #if os(iOS)
        .sheet(item: $answering) { QuickAnswerSheet(item: $0) }
        #endif
    }

    private func answerAction(_ item: SessionItem) -> (() -> Void)? {
        #if os(iOS)
        { answering = item }
        #else
        nil
        #endif
    }

    private func commands(_ ids: Set<String>) -> SessionCommands {
        SessionCommands(model: model, links: runners.links, ids: ids, tabs: tabs, openWindow: openWindow)
    }

    @ViewBuilder
    private var sections: some View {
        let all = model.items(in: runners.links)
        let pinned = model.place == .pinned ? [] : all.filter(\.summary.pinned)
        let needsYou = model.place == .all ? all.filter { model.needsYou($0) && !$0.summary.pinned } : []
        if !needsYou.isEmpty {
            Section("Needs You") { rows(needsYou) }
        }
        if !pinned.isEmpty {
            Section("Pinned") { rows(pinned) }
        }
        let shown = Set((pinned + needsYou).map(\.id))
        ForEach(DaySections.group(all.filter { !shown.contains($0.id) }), id: \.title) { day in
            Section(day.title) { rows(day.items) }
        }
    }

    @ViewBuilder
    private var searchResults: some View {
        let interval = model.days.interval()
        let results = model.search.results.filter { model.isInPlace($0.item) && model.passesFilters($0.item, interval: interval) }
        Section {
            ForEach(results) { result in
                SessionRow(
                    item: result.item, snippet: result.hit.snippet, onRename: renameAction(result.item), onAnswer: answerAction(result.item)
                )
                    .tag(result.id)
            }
        } header: {
            searchHeader(count: results.count)
        }
    }

    private func searchHeader(count: Int) -> some View {
        var notes: [String] = []
        if model.search.isSearching { notes.append("Searching…") }
        if model.search.isIndexing { notes.append("Still indexing, so recent changes may be missing.") }
        if !model.search.failedRunners.isEmpty {
            notes.append("\(model.search.failedRunners.formatted(.list(type: .and))) didn't answer.")
        }
        let found = count == 1 ? "1 session" : "\(count) sessions"
        return Text(([found] + notes).joined(separator: " "))
    }

    private func rows(_ items: [SessionItem]) -> some View {
        ForEach(items) { item in
            SessionRow(item: item, onRename: renameAction(item), onAnswer: answerAction(item))
                .tag(item.id)
        }
    }

    /// Ends editing the session's title in its row, setting the harness's title when it changed.
    private func renameAction(_ item: SessionItem) -> ((String?) -> Void)? {
        guard model.renamingSessionID == item.id else { return nil }
        return { title in
            model.renamingSessionID = nil
            if let title { model.perform { try await SessionOrganizer.rename(item, to: title) } }
        }
    }

    private var title: String {
        switch model.place {
        case .all: "All Sessions"
        case .needsYou: "Needs You"
        case .pinned: "Pinned"
        case .archived: "Archived"
        case .runner(let runnerID): runners.links.first { $0.id == runnerID }?.name ?? "Runner"
        case let .favorite(runnerID, projectId), let .project(runnerID, projectId):
            runners.links.first { $0.id == runnerID }?.sessions.project(projectId)?.name ?? "Project"
        }
    }

    @ViewBuilder
    private var emptyState: some View {
        if model.isSearching {
            if !model.search.isSearching, model.search.results.isEmpty {
                ContentUnavailableView.search(text: model.query)
            }
        } else if model.items(in: runners.links).isEmpty {
            if runners.links.isEmpty {
                ContentUnavailableView {
                    Label("No Runners", systemImage: "server.rack")
                } description: {
                    Text("Pair with the runner on one of your computers to see its sessions.")
                } actions: {
                    Button("Add a Runner…") { isAddingRunner = true }
                }
                .sheet(isPresented: $isAddingRunner) {
                    AddRunnerSheet { model.place = .runner($0.id) }
                }
            } else if model.isFiltered {
                ContentUnavailableView {
                    Label("No Matching Sessions", systemImage: "line.3.horizontal.decrease.circle")
                } actions: {
                    Button("Clear Filters") { model.clearFilters() }
                }
            } else if runners.links.allSatisfy(\.sessions.byID.isEmpty) && runners.links.contains(where: { $0.status != .connected }) {
                ContentUnavailableView("Connecting to Runners…", systemImage: "server.rack")
            } else {
                ContentUnavailableView(emptyTitle, systemImage: "bubble.left.and.bubble.right")
            }
        }
    }

    private var emptyTitle: String {
        switch model.place {
        case .needsYou: "Nothing Needs You"
        case .pinned: "No Pinned Sessions"
        case .archived: "No Archived Sessions"
        default: "No Sessions"
        }
    }
}

extension SessionItem {
    /// How to continue the session in a terminal, as `trestle sessions` prints it, for the Claude
    /// line, whose picker never lists sessions Trestle starts (§6 of the plan).
    var resumeCommand: String? {
        guard summary.lineId == "claude", summary.sessionId.hasPrefix("claude:"), !summary.cwd.isEmpty else { return nil }
        return "cd \(Self.quoted(summary.cwd)) && claude --resume \(summary.sessionId.dropFirst("claude:".count))"
    }

    private static func quoted(_ path: String) -> String {
        "'" + path.replacing("'", with: "'\\''") + "'"
    }
}
