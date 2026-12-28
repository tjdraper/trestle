import SwiftUI
import TrestleKit

/// Favorite projects, what needs you, pins, the archive, and each runner with its projects.
struct DashboardSidebar: View {
    @Environment(RunnersStore.self) private var runners
    #if os(iOS)
    @Environment(SessionTabs.self) private var tabs
    #endif
    @Bindable var model: DashboardModel
    /// Where the sidebar points, when the window decides it, as a phone's does.
    var selection: Binding<SidebarPlace?>?

    var body: some View {
        List(selection: selection ?? Binding(get: { model.place }, set: { model.place = $0 ?? .all })) {
            if !withFavorites.isEmpty {
                Section("Favorites") {
                    ForEach(withFavorites) { link in
                        if runners.links.count > 1 {
                            Text(link.name)
                                .font(.caption)
                                .foregroundStyle(.secondary)
                        }
                        // Each runner keeps its favorites' order, so a drag moves them within one runner.
                        // Project IDs repeat between runners, and the list tells its rows apart by ID alone.
                        ForEach(link.sessions.favorites, id: \.[favoriteOn: link.id]) { project in
                            ProjectSidebarRow(model: model, link: link, project: project)
                                .tag(SidebarPlace.favorite(runnerID: link.id, projectId: project.projectId))
                        }
                        .onMove { source, destination in
                            model.perform { try await SessionOrganizer.moveFavorites(on: link, from: source, to: destination) }
                        }
                    }
                }
            }
            Section {
                Label("All Sessions", systemImage: "tray.full").tag(SidebarPlace.all)
                Label("Needs You", systemImage: "bell")
                    .badge(needsYouCount)
                    .tag(SidebarPlace.needsYou)
                Label("Pinned", systemImage: "pin").tag(SidebarPlace.pinned)
                Label("Archived", systemImage: "archivebox").tag(SidebarPlace.archived)
            }
            Section("Runners") {
                ForEach(runners.links) { link in
                    RunnerSidebarItem(model: model, link: link)
                }
            }
        }
        .navigationSplitViewColumnWidth(min: 200, ideal: 240)
        #if os(iOS)
        .toolbar {
            ToolbarItem {
                Button("Settings", systemImage: "gearshape") { tabs.isShowingSettings = true }
            }
        }
        #endif
    }

    private var withFavorites: [RunnerLink] {
        runners.links.filter { !$0.sessions.favorites.isEmpty }
    }

    private var needsYouCount: Int {
        runners.links.reduce(0) { count, link in
            count + link.sessions.byID.values.count { model.needsYou(SessionItem(link: link, summary: $0)) }
        }
    }
}

/// A runner, its connection's state, and its projects, most recently used first.
private struct RunnerSidebarItem: View {
    @Environment(RunnersStore.self) private var runners
    let model: DashboardModel
    let link: RunnerLink
    @State private var isExpanded = true
    #if os(macOS)
    @Environment(\.openWindow) private var openWindow
    #else
    @Environment(SessionTabs.self) private var tabs
    #endif

    var body: some View {
        DisclosureGroup(isExpanded: $isExpanded) {
            ForEach(projects) { project in
                ProjectSidebarRow(model: model, link: link, project: project)
                    .tag(SidebarPlace.project(runnerID: link.id, projectId: project.projectId))
            }
        } label: {
            HStack {
                Label(link.name, systemImage: link.isLocal ? "desktopcomputer" : "server.rack")
                Spacer()
                if link.status != .connected {
                    RunnerStatusDot(status: link.status)
                        .help(link.statusSummary)
                }
            }
            .tag(SidebarPlace.runner(link.id))
            .contextMenu {
                #if os(macOS)
                Button("Runner Settings…") {
                    runners.settingsRunnerID = link.id
                    openWindow(id: RunnersWindow.id)
                }
                #else
                Button("Runner Settings", systemImage: "gearshape") {
                    runners.settingsRunnerID = link.id
                    tabs.isShowingSettings = true
                }
                #endif
            }
        }
    }

    /// A project whose sessions are all archived stays out of the way, as the archive keeps them, and
    /// comes back with its next session. A favorite or the selected project always shows.
    private var projects: [Project] {
        link.sessions.projects
            .filter { project in project.favorite == true || isSelected(project) || hasUnarchivedSessions(project) }
            .sorted { ($0.updatedAt ?? .distantPast) > ($1.updatedAt ?? .distantPast) }
    }

    private func hasUnarchivedSessions(_ project: Project) -> Bool {
        link.sessions.byID.values.contains { $0.projectId == project.projectId && $0.archived != true }
    }

    private func isSelected(_ project: Project) -> Bool {
        guard let selected = model.place.project else { return false }
        return selected.runnerID == link.id && selected.projectId == project.projectId
    }
}

/// A project, with how many of its sessions aren't archived.
private struct ProjectSidebarRow: View {
    let model: DashboardModel
    let link: RunnerLink
    let project: Project

    var body: some View {
        Label(project.name, systemImage: "folder")
            .badge(link.sessions.byID.values.count { $0.projectId == project.projectId && $0.archived != true })
            .help(project.path)
            .contextMenu {
                let favorite = project.favorite != true
                Button(favorite ? "Add to Favorites" : "Remove from Favorites") {
                    model.perform { try await SessionOrganizer.favorite(project, on: link, favorite) }
                }
            }
    }
}

extension Project {
    subscript(favoriteOn runnerID: String) -> SidebarPlace { .favorite(runnerID: runnerID, projectId: projectId) }
}
