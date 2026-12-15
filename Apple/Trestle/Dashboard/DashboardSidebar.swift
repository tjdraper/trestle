import SwiftUI
import TrestleKit

/// What needs you, pins, and each runner with its projects.
struct DashboardSidebar: View {
    @Environment(RunnersStore.self) private var runners
    @Bindable var model: DashboardModel

    var body: some View {
        List(selection: Binding<SidebarPlace?>(get: { model.place }, set: { model.place = $0 ?? .all })) {
            Section {
                Label("All Sessions", systemImage: "tray.full").tag(SidebarPlace.all)
                Label("Needs You", systemImage: "bell")
                    .badge(needsYouCount)
                    .tag(SidebarPlace.needsYou)
                Label("Pinned", systemImage: "pin").tag(SidebarPlace.pinned)
            }
            Section("Runners") {
                ForEach(runners.links) { link in
                    RunnerSidebarItem(link: link)
                }
            }
        }
        .navigationSplitViewColumnWidth(min: 200, ideal: 240)
    }

    private var needsYouCount: Int {
        runners.links.reduce(0) { count, link in
            count + link.sessions.byID.values.count { model.needsYou(SessionItem(link: link, summary: $0)) }
        }
    }
}

/// A runner, its connection's state, and its projects, most recently used first.
private struct RunnerSidebarItem: View {
    let link: RunnerLink
    @State private var isExpanded = true
    #if os(macOS)
    @Environment(\.openSettings) private var openSettings
    #endif

    var body: some View {
        DisclosureGroup(isExpanded: $isExpanded) {
            ForEach(projects) { project in
                Label(project.name, systemImage: "folder")
                    .badge(count(in: project))
                    .help(project.path)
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
            #if os(macOS)
            .contextMenu {
                Button("Runner Settings…") { openSettings() }
            }
            #endif
        }
    }

    private var projects: [Project] {
        link.sessions.projects.sorted { ($0.updatedAt ?? .distantPast) > ($1.updatedAt ?? .distantPast) }
    }

    private func count(in project: Project) -> Int {
        link.sessions.byID.values.count { $0.projectId == project.projectId }
    }
}
