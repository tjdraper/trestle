import SwiftUI
import TrestleKit

/// The sessions where the sidebar points, through the filters: what needs you and what's pinned
/// first, then by day. While searching, the matches from every runner, best first.
struct SessionListView: View {
    @Environment(RunnersStore.self) private var runners
    @Environment(\.openWindow) private var openWindow
    @Bindable var model: DashboardModel
    @Binding var selection: Set<String>
    let onRename: (SessionItem) -> Void
    let onNewFolder: ([SessionItem]) -> Void

    var body: some View {
        List(selection: $selection) {
            if isSearching {
                searchResults
            } else {
                sections
            }
        }
        .contextMenu(forSelectionType: String.self) { ids in
            menu(for: items(ids))
        } primaryAction: { ids in
            open(items(ids))
        }
        .overlay { emptyState }
        .navigationTitle(title)
    }

    private var isSearching: Bool {
        !model.query.trimmingCharacters(in: .whitespaces).isEmpty
    }

    @ViewBuilder
    private var sections: some View {
        let all = model.items(in: runners.links)
        let pinned = model.place == .pinned ? [] : all.filter(\.summary.pinned)
        let needsYou = model.place == .all ? all.filter { model.needsYou($0) && !$0.summary.pinned } : []
        let lineProblems = model.place == .all && !model.isFiltered ? self.lineProblems : []
        if !needsYou.isEmpty || !lineProblems.isEmpty {
            Section("Needs You") {
                ForEach(lineProblems, id: \.line.lineId) { problem in
                    LoginProblemRow(link: problem.link, line: problem.line) { model.failure = $0 }
                }
                rows(needsYou)
            }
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
                SessionRow(item: result.item, isUnseenFinish: model.isUnseenFinish(result.item), snippet: result.hit.snippet)
                    .tag(result.id)
                    .draggable(result.id)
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
            SessionRow(item: item, isUnseenFinish: model.isUnseenFinish(item))
                .tag(item.id)
                .draggable(item.id)
        }
    }

    /// Lines on connected runners that can't start sessions as they are.
    private var lineProblems: [(link: RunnerLink, line: Line)] {
        runners.links.filter { $0.status == .connected }.flatMap { link in
            link.lines.filter(\.needsAttention).map { (link, $0) }
        }
    }

    @ViewBuilder
    private func menu(for items: [SessionItem]) -> some View {
        if !items.isEmpty {
            Button(items.count == 1 ? "Open" : "Open \(items.count) Sessions") { open(items) }
            Divider()
            let pin = items.contains { !$0.summary.pinned }
            Button(pin ? "Pin" : "Unpin") { model.perform { try await SessionOrganizer.pin(items, pin) } }
            if items.count == 1, let item = items.first {
                Button("Rename…") { onRename(item) }
            }
            Menu("Move to Folder") {
                ForEach(folderNames, id: \.self) { name in
                    Button(name) { model.perform { try await SessionOrganizer.move(items, toFolderNamed: name) } }
                }
                if !folderNames.isEmpty { Divider() }
                Button("New Folder…") { onNewFolder(items) }
            }
            if items.contains(where: { $0.summary.folderId != nil }) {
                Button("Remove from Folder") { model.perform { try await SessionOrganizer.move(items, toFolderNamed: nil) } }
            }
            if items.contains(where: { model.isUnseenFinish($0) }) {
                Button("Mark as Seen") {
                    for item in items { model.seen.markSeen(item.summary, on: item.link.id) }
                }
            }
            Divider()
            if items.count == 1, let command = items.first?.resumeCommand {
                Button("Copy Resume Command") { Clipboard.copy(command) }
            }
        }
    }

    private var folderNames: [String] {
        var names: [String] = []
        for folder in runners.links.flatMap(\.sessions.folders)
        where !names.contains(where: { $0.localizedCaseInsensitiveCompare(folder.name) == .orderedSame }) {
            names.append(folder.name)
        }
        return names.sorted { $0.localizedStandardCompare($1) == .orderedAscending }
    }

    private func items(_ ids: Set<String>) -> [SessionItem] {
        let results = isSearching ? model.search.results.map(\.item) : []
        return ids.compactMap { id in
            results.first { $0.id == id } ?? runners.links.lazy.compactMap { link in
                link.sessions.byID.values.first { SessionItem.id(runnerID: link.id, sessionId: $0.sessionId) == id }
                    .map { SessionItem(link: link, summary: $0) }
            }.first
        }
    }

    /// Opens each session in its own window, at the matching message when it came from a search.
    private func open(_ items: [SessionItem]) {
        for item in items {
            var reference = item.reference
            if isSearching { reference.messageId = model.search.results.first { $0.id == item.id }?.hit.messageId }
            openWindow(value: reference)
        }
    }

    private var title: String {
        switch model.place {
        case .all: "All Sessions"
        case .needsYou: "Needs You"
        case .pinned: "Pinned"
        case .folder(let name): name
        case .runner(let runnerID): runners.links.first { $0.id == runnerID }?.name ?? "Runner"
        case let .project(runnerID, projectId):
            runners.links.first { $0.id == runnerID }?.sessions.project(projectId)?.name ?? "Project"
        }
    }

    @ViewBuilder
    private var emptyState: some View {
        if isSearching {
            if !model.search.isSearching, model.search.results.isEmpty {
                ContentUnavailableView.search(text: model.query)
            }
        } else if model.items(in: runners.links).isEmpty, lineProblems.isEmpty || model.place != .all {
            if model.isFiltered {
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
        case .folder: "No Sessions in This Folder"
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
